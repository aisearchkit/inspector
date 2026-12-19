//go:build !linux

package runtimeprofile

func processRSSBytes() uint64 { return 0 }
