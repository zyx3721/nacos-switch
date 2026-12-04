// Package service 负责 Linux systemd 服务的安装与卸载。
package service

const (
	Name        = "nacos-nginx-agent"
	DisplayName = "Nacos Switch Nginx Agent"
)

// DisplayNameFor 返回服务显示名：默认服务沿用固定名称，自定义服务名追加后缀。
func DisplayNameFor(name string) string {
	if name == Name {
		return DisplayName
	}
	return DisplayName + " (" + name + ")"
}
