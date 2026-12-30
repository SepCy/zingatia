//go:build purego && !linux

package main

import "unsafe"

func hideTitleBar(unsafe.Pointer) error { return nil }
