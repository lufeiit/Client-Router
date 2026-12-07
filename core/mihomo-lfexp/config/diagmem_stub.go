//go:build !ios

package config

// iosDiagMem 非 iOS 平台占位（仅 iOS 提供真实实现）。
func iosDiagMem(tag string) {}
