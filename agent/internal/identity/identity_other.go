//go:build !linux

package identity

func systemID() string {
	return ""
}
