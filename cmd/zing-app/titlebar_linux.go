//go:build purego && linux

package main

import (
	"errors"
	"unsafe"

	"github.com/ebitengine/purego"
)

// COSMIC draws its own title bar on a GTK window without decorations. With an empty title bar of its own,
// GTK tells the desktop that the window draws its frame itself. The window must not be on the screen yet.
func hideTitleBar(window unsafe.Pointer) error {
	if window == nil {
		return errors.New("the pop-up has no GTK window yet")
	}
	gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	var newBox func(orientation, spacing int32) uintptr
	var setDecorated, setVisible func(widget uintptr, on int32)
	var setTitlebar func(window, titlebar uintptr)
	purego.RegisterLibFunc(&newBox, gtk, "gtk_box_new")
	purego.RegisterLibFunc(&setDecorated, gtk, "gtk_window_set_decorated")
	purego.RegisterLibFunc(&setTitlebar, gtk, "gtk_window_set_titlebar")
	purego.RegisterLibFunc(&setVisible, gtk, "gtk_widget_set_visible")
	bar := newBox(0, 0)
	setVisible(bar, 0)
	setTitlebar(uintptr(window), bar)
	setDecorated(uintptr(window), 1)
	return nil
}
