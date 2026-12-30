// Package assets holds the logo files that the program needs when it runs.
package assets

import _ "embed"

//go:embed icon.svg
var Icon []byte

// Tray is the logo for the tray, which reads PNG only.
//
//go:embed tray.png
var Tray []byte
