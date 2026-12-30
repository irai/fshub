//go:build !windows

package hid

func describe(*Device) string { return "" }
