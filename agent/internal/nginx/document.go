// Package nginx 实现 nginx 配置的定位、注释、恢复与校验。
package nginx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Line 保留一行的正文与原始行尾，避免修改后整文件换行符漂移。
type Line struct {
	Text string
	EOL  string
}

// Document 是一份已读入内存的 nginx 配置文件。
type Document struct {
	Path  string
	Lines []Line
	Mode  os.FileMode
}

// ReadDocument 读取配置文件并拆分行。
func ReadDocument(path string) (*Document, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("目标不是普通文件")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Document{Path: path, Lines: splitLines(string(raw)), Mode: info.Mode()}, nil
}

// Bytes 序列化文档内容。
func (d *Document) Bytes() []byte {
	var builder strings.Builder
	for _, line := range d.Lines {
		builder.WriteString(line.Text)
		builder.WriteString(line.EOL)
	}
	return []byte(builder.String())
}

// WriteAtomic 通过同目录临时文件与 rename 原子替换配置。
func (d *Document) WriteAtomic() error {
	directory := filepath.Dir(d.Path)
	temp, err := os.CreateTemp(directory, ".nacos-switch-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if _, err := temp.Write(d.Bytes()); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(d.Mode.Perm()); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, d.Path); err != nil {
		if removeErr := os.Remove(d.Path); removeErr != nil && !os.IsNotExist(removeErr) {
			return err
		}
		return os.Rename(tempPath, d.Path)
	}
	return nil
}

func splitLines(content string) []Line {
	result := make([]Line, 0)
	start := 0
	for index := 0; index < len(content); index++ {
		if content[index] != '\n' {
			continue
		}
		text := content[start:index]
		eol := "\n"
		if len(text) > 0 && text[len(text)-1] == '\r' {
			text = text[:len(text)-1]
			eol = "\r\n"
		}
		result = append(result, Line{Text: text, EOL: eol})
		start = index + 1
	}
	if start < len(content) {
		result = append(result, Line{Text: content[start:], EOL: ""})
	}
	return result
}

func chooseEOL(eol string) string {
	if eol == "" {
		return "\n"
	}
	return eol
}
