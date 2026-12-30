package app

import (
	"embed"
	"io/fs"
)

//go:embed page
var files embed.FS

// Page gives the files of the window. embed puts them into the program, so the app needs no other file.
func Page() (fs.FS, error) {
	return fs.Sub(files, "page")
}
