//go:build !darwin

package collector

func Warmup() {}

func FrontmostApp() string { return "" }
