//go:build purego

// Command zing-app is the desktop app: a window and an icon in the tray. It is the only program that knows Wails.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/sepcy/zingatia/assets"
	"github.com/sepcy/zingatia/internal/app"
	"github.com/sepcy/zingatia/internal/browser"
	"github.com/sepcy/zingatia/internal/config"
	"github.com/sepcy/zingatia/internal/connect"
	"github.com/sepcy/zingatia/internal/core"
	"github.com/sepcy/zingatia/internal/core/store"
	"github.com/sepcy/zingatia/internal/notify"
	"github.com/sepcy/zingatia/internal/service"
)

const (
	appID     = "io.github.sepcy.zingatia"
	lookEvery = time.Second
	// The ages move and a snooze ends without a write in the store, so the page also loads again after this time.
	reloadEvery = 30 * time.Second
)

// zing watch starts the app with digestArg when the user clicks the notification of the digest.
const digestArg = "--digest"

var version = "dev"

func main() {
	if slices.Contains(os.Args[1:], "--version") {
		fmt.Println("zing-app " + version)
		return
	}
	if err := run(context.Background(), slices.Contains(os.Args[1:], "--tray"), slices.Contains(os.Args[1:], digestArg)); err != nil {
		slog.Error("zing-app stopped", "err", err)
		tell(err)
		os.Exit(1)
	}
}

func run(ctx context.Context, trayOnly, openDigest bool) error {
	if err := checkLibraries(); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err := os.Setenv("PATH", service.SearchPath(runtime.GOOS, home, os.Getenv("PATH"))); err != nil {
		return err
	}
	if err := config.LoadSettings(); err != nil {
		return err
	}
	page, err := app.Page()
	if err != nil {
		return err
	}
	// A broken rules file stops the start, so the user sees the error in the terminal.
	if _, err := config.Rules(); err != nil {
		return err
	}
	manager, err := service.New(runtime.GOOS, strings.NewReader(""), io.Discard)
	if err != nil {
		return err
	}
	login, err := service.NewLogin(runtime.GOOS, appID)
	if err != nil {
		return err
	}
	dir := filepath.Dir(config.DBPath())
	options := app.Options{
		AgentsWrite: config.MCPActions,
		AtLogin:     login.On,
		Background: app.Background{
			Elsewhere: func() bool { return service.Elsewhere(dir) },
			Ready:     manager.Ready,
			Restart:   manager.Restart,
			Running:   manager.Running,
			Start:     manager.Start,
		},
		Breaks:          config.Breaks,
		Dir:             dir,
		LookPath:        exec.LookPath,
		Rules:           config.Rules,
		Run:             runProgram,
		SaveAgentsWrite: config.SaveMCPActions,
		SaveAtLogin:     login.Set,
		SaveBreaks:      config.SaveBreaks,
		Session:         connect.NewSession(browser.Open),
		Sources:         sources,
		Zing:            filepath.Join(manager.Bin, "zing"),
	}
	st, err := store.Open(config.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	var window *application.WebviewWindow
	var desktop *application.App
	desktop = application.New(application.Options{
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(page)},
		Linux: application.LinuxOptions{
			ApplicationID:                 appID,
			DisableQuitOnLastWindowClosed: true,
		},
		LogLevel: slog.LevelWarn,
		Name:     "Zingatia",
		Services: []application.Service{application.NewService(app.New(st, options))},
		SingleInstance: &application.SingleInstanceOptions{
			OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
				show(window)
				if slices.Contains(second.Args, digestArg) {
					desktop.Event.Emit("show", "digest")
				}
			},
			UniqueID: appID,
		},
	})
	window = mainWindow(desktop, trayOnly, openDigest)
	popup := popupWindow(desktop)
	tray := addTray(desktop, window, popup)
	desktop.Event.On("show-window", func(e *application.CustomEvent) {
		popup.Hide()
		show(window)
		desktop.Event.Emit("show", e.Data)
	})
	// Without this, Wails answers a click in the Dock with all hidden windows, also the pop-up of the tray.
	desktop.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		e.Cancel()
		show(window)
	})
	desktop.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go follow(ctx, st, func(counts map[core.Priority]int) {
			tray.SetTooltip(tooltip(counts))
			desktop.Event.Emit("changed")
		})
	})
	return desktop.Run()
}

// tell shows the error as a notification, because a person who starts the app from the menu sees no terminal.
func tell(err error) {
	note := notify.Note{Body: err.Error(), Summary: "Zingatia did not start", Urgent: true}
	if _, err := notify.New(runtime.GOOS).Send(context.Background(), note); err != nil {
		slog.Warn("zing-app did not show the error as a notification", "err", err)
	}
}

func runProgram(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// sources reads the settings again, because the setup in the window or zing in a terminal can connect a tool.
func sources() []string {
	if err := config.RefreshSettings(); err != nil {
		slog.Warn("zing-app did not read the settings again", "err", err)
	}
	var ids []string
	for _, source := range config.Sources() {
		ids = append(ids, source.ID())
	}
	return ids
}

func mainWindow(desktop *application.App, hidden, openDigest bool) *application.WebviewWindow {
	// The page is not ready for an event yet, so it reads the digest from its address.
	url := "/"
	if openDigest {
		url = "/#digest"
	}
	window := desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		BackgroundColour: application.NewRGB(15, 23, 41),
		Height:           860,
		Hidden:           hidden,
		MinHeight:        480,
		MinWidth:         480,
		Name:             "main",
		Title:            "Zingatia",
		URL:              url,
		Width:            1360,
	})
	// The close button hides the window, so the program and its icon stay.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})
	return window
}

func popupWindow(desktop *application.App) *application.WebviewWindow {
	return desktop.Window.NewWithOptions(application.WebviewWindowOptions{
		AlwaysOnTop:      true,
		BackgroundColour: application.NewRGB(15, 23, 41),
		DisableResize:    true,
		Frameless:        true,
		Height:           540,
		Hidden:           true,
		HideOnEscape:     true,
		HideOnFocusLost:  true,
		// Without this, macOS gives the pop-up a full screen of its own when another window is full screen.
		// A panel that does not activate the app also keeps the user in the space of the other window.
		Mac: application.MacWindow{
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary |
				application.MacWindowCollectionBehaviorIgnoresCycle |
				application.MacWindowCollectionBehaviorTransient,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true},
			TabbingMode:      application.MacWindowTabbingModeDisallowed,
			WindowClass:      application.MacWindowClassPanel,
			WindowLevel:      application.MacWindowLevelPopUpMenu,
		},
		Name:  "popup",
		Title: "Zingatia",
		URL:   "/tray.html",
		Width: 420,
	})
}

func addTray(desktop *application.App, window, popup *application.WebviewWindow) *application.SystemTray {
	menu := desktop.NewMenu()
	menu.Add("Open Zingatia").OnClick(func(*application.Context) { show(window) })
	menu.Add("Quit").OnClick(func(*application.Context) { desktop.Quit() })
	tray := desktop.SystemTray.New()
	tray.SetIcon(assets.Tray)
	// The menu bar of macOS shows the label as text next to the icon.
	if runtime.GOOS != "darwin" {
		tray.SetLabel("Zingatia")
	}
	tray.SetMenu(menu)
	tray.AttachWindow(popup).WindowOffset(6)
	// The GTK window exists at the first click for sure, and it was not on the screen yet.
	var once sync.Once
	tray.OnClick(func() {
		once.Do(func() {
			application.InvokeSync(func() {
				if err := hideTitleBar(popup.NativeWindow()); err != nil {
					slog.Warn("the pop-up keeps the title bar of the desktop", "err", err)
				}
			})
		})
		tray.ToggleWindow()
	})
	return tray
}

func show(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	window.Show()
	window.Focus()
}

// follow calls changed after each write of any Zingatia program, and after reloadEvery.
func follow(ctx context.Context, st *store.Store, changed func(map[core.Priority]int)) {
	ticker := time.NewTicker(lookEvery)
	defer ticker.Stop()
	var known int64 = -1
	var last time.Time
	for {
		version, err := st.Version(ctx)
		if err == nil && (version != known || time.Since(last) >= reloadEvery) {
			var counts map[core.Priority]int
			if counts, err = st.Count(ctx); err == nil {
				known, last = version, time.Now()
				changed(counts)
			}
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("zing-app did not read the store", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func tooltip(counts map[core.Priority]int) string {
	if counts[core.Urgent]+counts[core.ForYou] == 0 {
		return "Nothing needs you"
	}
	return fmt.Sprintf("%d urgent, %d for you", counts[core.Urgent], counts[core.ForYou])
}
