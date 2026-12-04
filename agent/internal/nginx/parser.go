package nginx

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Range 是待处理的行范围（0 基）。
type Range struct {
	Start int
	End   int
	Kind  string
}

// LocationInfo 是扫描结果中的一个 location 块。
type LocationInfo struct {
	Start       int      `json:"start"`
	End         int      `json:"end"`
	Addresses   []string `json:"addresses"`
	ProxyPasses []string `json:"proxyPasses"`
	File        string   `json:"file"`
}

// ServerInfo 是扫描结果中的一条 upstream server 行。
type ServerInfo struct {
	Line          int    `json:"line"`
	Address       string `json:"address"`
	Upstream      string `json:"upstream"`
	UpstreamStart int    `json:"upstreamStart"`
	ServerCount   int    `json:"serverCount"`
	File          string `json:"file"`
}

// MarkerInfo 是当前文件中的注释标记。
type MarkerInfo struct {
	Address   string `json:"address"`
	Kind      string `json:"kind"`
	LineStart int    `json:"lineStart"`
	LineEnd   int    `json:"lineEnd"`
	File      string `json:"file"`
}

// ScanResult 是配置解析结果。
type ScanResult struct {
	Locations []LocationInfo `json:"locations"`
	Servers   []ServerInfo   `json:"servers"`
	Markers   []MarkerInfo   `json:"markers"`
}

var (
	addressPattern   = regexp.MustCompile(`(?:\d{1,3}\.){3}\d{1,3}:\d{1,5}`)
	proxyPassPattern = regexp.MustCompile(`proxy_pass\s+https?://([^;\s]+)`)
)

// stripStructure 去掉注释与引号内容，仅保留可用于结构判断的字符。
func stripStructure(text string) string {
	var builder strings.Builder
	quoted := false
	for index := 0; index < len(text); index++ {
		character := text[index]
		if quoted {
			if character == '\\' && index+1 < len(text) {
				index++
				continue
			}
			if character == '"' {
				quoted = false
			}
			continue
		}
		if character == '"' {
			quoted = true
			continue
		}
		if character == '#' {
			break
		}
		builder.WriteByte(character)
	}
	return builder.String()
}

func startsDirective(text, directive string) bool {
	trimmed := strings.TrimSpace(stripStructure(text))
	if !strings.HasPrefix(trimmed, directive) {
		return false
	}
	if len(trimmed) == len(directive) {
		return true
	}
	next := trimmed[len(directive)]
	return next == ' ' || next == '\t' || next == '{'
}

func scanLocations(doc *Document, matcher func(string) bool) []Range {
	result := make([]Range, 0)
	for start := 0; start < len(doc.Lines); start++ {
		if !startsDirective(doc.Lines[start].Text, "location") {
			continue
		}
		depth := 0
		started := false
		end := -1
		for index := start; index < len(doc.Lines); index++ {
			stripped := stripStructure(doc.Lines[index].Text)
			opens := strings.Count(stripped, "{")
			closes := strings.Count(stripped, "}")
			depth += opens - closes
			if opens > 0 {
				started = true
			}
			if started && depth <= 0 {
				end = index
				break
			}
		}
		if end < 0 {
			continue
		}
		hit := false
		for index := start; index <= end; index++ {
			if matcher(stripStructure(doc.Lines[index].Text)) {
				hit = true
				break
			}
		}
		if hit {
			result = append(result, Range{Start: start, End: end, Kind: "location"})
		}
	}
	return result
}

func scanServerLines(doc *Document, matcher func(string) bool) []int {
	result := make([]int, 0)
	for index := 0; index < len(doc.Lines); index++ {
		if !startsDirective(doc.Lines[index].Text, "server") {
			continue
		}
		if matcher(stripStructure(doc.Lines[index].Text)) {
			result = append(result, index)
		}
	}
	return result
}

func upstreamMeta(doc *Document, line int) (name string, count int, start int, end int, ok bool) {
	for index := line; index >= 0; index-- {
		if startsDirective(doc.Lines[index].Text, "upstream") {
			start = index
			break
		}
	}
	if start == 0 && !startsDirective(doc.Lines[0].Text, "upstream") {
		return "", 0, 0, 0, false
	}
	fields := strings.Fields(stripStructure(doc.Lines[start].Text))
	if len(fields) < 2 {
		return "", 0, 0, 0, false
	}
	name = strings.TrimSuffix(fields[1], "{")
	if name == "" {
		return "", 0, 0, 0, false
	}
	depth := 0
	started := false
	end = -1
	for index := start; index < len(doc.Lines); index++ {
		stripped := stripStructure(doc.Lines[index].Text)
		opens := strings.Count(stripped, "{")
		closes := strings.Count(stripped, "}")
		depth += opens - closes
		if opens > 0 {
			started = true
		}
		if started && depth <= 0 {
			end = index
			break
		}
	}
	if end < 0 {
		return "", 0, 0, 0, false
	}
	for index := start; index <= end; index++ {
		if startsDirective(doc.Lines[index].Text, "server") {
			count++
		}
	}
	return name, count, start, end, true
}

func addressRegex(ip string, port int) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(ip) + `:` + strconv.Itoa(port) + `([^0-9]|$)`)
}

func matcherFor(pattern *regexp.Regexp) func(string) bool {
	return func(line string) bool { return pattern.MatchString(line) }
}

// collectTargets 先精确匹配地址，未命中再用 127.0.0.1:端口 兜底。
func collectTargets(doc *Document, ip string, port int) ([]Range, bool) {
	collect := func(pattern *regexp.Regexp) []Range {
		matcher := matcherFor(pattern)
		result := scanLocations(doc, matcher)
		for _, line := range scanServerLines(doc, matcher) {
			result = append(result, Range{Start: line, End: line, Kind: "upstream-line"})
		}
		return result
	}
	ranges := collect(addressRegex(ip, port))
	if len(ranges) > 0 {
		return ranges, true
	}
	ranges = collect(addressRegex("127.0.0.1", port))
	return ranges, len(ranges) > 0
}

func extractAddresses(text string) []string {
	matches := addressPattern.FindAllString(text, -1)
	result := make([]string, 0, len(matches))
	seen := make(map[string]bool)
	for _, match := range matches {
		if seen[match] {
			continue
		}
		seen[match] = true
		result = append(result, match)
	}
	return result
}

func extractProxyPasses(text string) []string {
	matches := proxyPassPattern.FindAllStringSubmatch(stripStructure(text), -1)
	result := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		target := strings.TrimSpace(match[1])
		target = strings.TrimSuffix(target, "/")
		if target != "" {
			result = append(result, target)
		}
	}
	return result
}

// ScanDocument 返回全部 location、upstream server 与当前标记。
func ScanDocument(doc *Document) ScanResult {
	result := ScanResult{
		Locations: make([]LocationInfo, 0),
		Servers:   make([]ServerInfo, 0),
		Markers:   listMarkers(doc),
	}
	if result.Markers == nil {
		result.Markers = make([]MarkerInfo, 0)
	}
	for index := range result.Markers {
		result.Markers[index].File = doc.Path
	}
	for _, location := range scanLocations(doc, func(string) bool { return true }) {
		info := LocationInfo{
			Start:       location.Start + 1,
			End:         location.End + 1,
			Addresses:   make([]string, 0),
			ProxyPasses: make([]string, 0),
			File:        doc.Path,
		}
		addresses := make(map[string]bool)
		proxies := make(map[string]bool)
		for index := location.Start; index <= location.End; index++ {
			for _, address := range extractAddresses(stripStructure(doc.Lines[index].Text)) {
				if !addresses[address] {
					addresses[address] = true
					info.Addresses = append(info.Addresses, address)
				}
			}
			for _, proxy := range extractProxyPasses(doc.Lines[index].Text) {
				if !proxies[proxy] {
					proxies[proxy] = true
					info.ProxyPasses = append(info.ProxyPasses, proxy)
				}
			}
		}
		result.Locations = append(result.Locations, info)
	}
	for _, line := range scanServerLines(doc, func(string) bool { return true }) {
		name, count, start, end, ok := upstreamMeta(doc, line)
		if !ok || line > end {
			continue
		}
		stripped := stripStructure(doc.Lines[line].Text)
		addresses := extractAddresses(stripped)
		info := ServerInfo{Line: line + 1, Upstream: name, UpstreamStart: start + 1, ServerCount: count, File: doc.Path}
		if len(addresses) > 0 {
			info.Address = addresses[0]
		}
		result.Servers = append(result.Servers, info)
	}
	return result
}

func parseStartMarker(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{"# >>> nacos-switch disable ", "# >>> nacos-batch-toggle disable "} {
		if strings.HasPrefix(trimmed, prefix) && strings.HasSuffix(trimmed, " >>>") {
			address := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, prefix), " >>>"))
			if address != "" {
				return address, true
			}
		}
	}
	return "", false
}

func isEndMarker(text string) bool {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{"# <<< nacos-switch disable", "# <<< nacos-batch-toggle disable"} {
		if strings.HasPrefix(trimmed, prefix) && strings.HasSuffix(trimmed, "<<<") {
			return true
		}
	}
	return false
}

func startMarker(address string) string {
	return fmt.Sprintf("# >>> nacos-switch disable %s >>>", address)
}

func endMarker() string {
	return "# <<< nacos-switch disable <<<"
}

func hasMarker(doc *Document, address string) bool {
	for _, line := range doc.Lines {
		if found, ok := parseStartMarker(line.Text); ok && found == address {
			return true
		}
	}
	return false
}

func listMarkers(doc *Document) []MarkerInfo {
	result := make([]MarkerInfo, 0)
	for index := 0; index < len(doc.Lines); index++ {
		address, ok := parseStartMarker(doc.Lines[index].Text)
		if !ok {
			continue
		}
		end := len(doc.Lines)
		for next := index + 1; next < len(doc.Lines); next++ {
			if isEndMarker(doc.Lines[next].Text) {
				end = next + 1
				break
			}
		}
		result = append(result, MarkerInfo{
			Address:   address,
			Kind:      "marked-range",
			LineStart: index + 1,
			LineEnd:   end,
		})
	}
	return result
}

// commentRanges 按起始行倒序处理，避免插入标记导致行号漂移。
func commentRanges(doc *Document, ranges []Range, address string) []MarkerInfo {
	unique := make(map[[2]int]bool)
	plan := make([]Range, 0, len(ranges))
	for _, item := range ranges {
		key := [2]int{item.Start, item.End}
		if unique[key] {
			continue
		}
		unique[key] = true
		plan = append(plan, item)
	}
	sort.Slice(plan, func(i, j int) bool { return plan[i].Start > plan[j].Start })

	matched := make([]MarkerInfo, 0, len(plan))
	for _, item := range plan {
		commentRange(doc, item.Start, item.End, address)
		matched = append(matched, MarkerInfo{
			Address:   address,
			Kind:      item.Kind,
			LineStart: item.Start + 1,
			LineEnd:   item.End + 1,
		})
	}
	return matched
}

func commentRange(doc *Document, start, end int, address string) {
	if start < 0 || end >= len(doc.Lines) || start > end {
		return
	}
	lines := make([]Line, 0, len(doc.Lines)+2)
	for index, line := range doc.Lines {
		if index == start {
			lines = append(lines, Line{Text: startMarker(address), EOL: chooseEOL(line.EOL)})
		}
		if index >= start && index <= end {
			text := line.Text
			if strings.TrimSpace(text) != "" {
				text = "# " + text
			}
			lines = append(lines, Line{Text: text, EOL: line.EOL})
			if index == end {
				if line.EOL == "" && len(lines) > 0 {
					lines[len(lines)-1].EOL = "\n"
				}
				lines = append(lines, Line{Text: endMarker(), EOL: line.EOL})
			}
			continue
		}
		lines = append(lines, line)
	}
	doc.Lines = lines
}

// uncommentByAddress 只按地址标记恢复，区间外的注释不受影响。
func uncommentByAddress(doc *Document, address string) ([]MarkerInfo, error) {
	lines := make([]Line, 0, len(doc.Lines))
	matched := make([]MarkerInfo, 0)
	index := 0
	for index < len(doc.Lines) {
		found, ok := parseStartMarker(doc.Lines[index].Text)
		if !ok || found != address {
			lines = append(lines, doc.Lines[index])
			index++
			continue
		}
		startLine := index
		endLine := -1
		for next := index + 1; next < len(doc.Lines); next++ {
			if isEndMarker(doc.Lines[next].Text) {
				endLine = next
				break
			}
		}
		if endLine < 0 {
			return nil, fmt.Errorf("地址 %s 的注释标记缺少结束行", address)
		}
		for cursor := startLine + 1; cursor < endLine; cursor++ {
			line := doc.Lines[cursor]
			switch {
			case strings.HasPrefix(line.Text, "# "):
				line.Text = line.Text[2:]
			case strings.TrimSpace(line.Text) == "#":
				line.Text = ""
			}
			lines = append(lines, line)
		}
		if doc.Lines[endLine].EOL == "" && len(lines) > 0 && lines[len(lines)-1].EOL == "\n" {
			lines[len(lines)-1].EOL = ""
		}
		matched = append(matched, MarkerInfo{
			Address:   address,
			Kind:      "marked-range",
			LineStart: startLine + 1,
			LineEnd:   endLine + 1,
		})
		index = endLine + 1
	}
	if len(matched) == 0 {
		return nil, fmt.Errorf("未找到地址 %s 的注释标记", address)
	}
	doc.Lines = lines
	return matched, nil
}
