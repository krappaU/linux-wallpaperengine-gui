package tray

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"linux-wallpaperengine-gui/src/backend/internal/config"
	"linux-wallpaperengine-gui/src/backend/internal/i18n"
	"linux-wallpaperengine-gui/src/backend/internal/logger"

	"github.com/getlantern/systray"
)

var (
	onShow             func()
	onClose            func()
	onRestartWallpaper func()
	onTogglePause      func()
	onQuit             func()

	menuLanguage string
	menuShow     *systray.MenuItem
	menuClose    *systray.MenuItem
	menuRestart  *systray.MenuItem
	menuPause    *systray.MenuItem
	menuQuit     *systray.MenuItem

	stateMutex sync.Mutex
	paused     bool
)

func RegisterCallbacks(show func(), close func(), restart func(), togglePause func(), quit func()) {
	onShow = show
	onClose = close
	onRestartWallpaper = restart
	onTogglePause = togglePause
	onQuit = quit
}

// SetPaused switches the pause item between "Pause" and "Resume". Safe to call
// before the tray is ready; the label is applied once the menu exists.
func SetPaused(isPaused bool) {
	stateMutex.Lock()
	paused = isPaused
	stateMutex.Unlock()
	relabel()
}

func Run() {
	systray.Run(onReady, onExit)
}

func onReady() {
	// Try to find the icon
	executable, _ := os.Executable()
	appDir := filepath.Dir(executable)
	cwd, _ := os.Getwd()

	// Potential icon paths in order of priority
	iconPaths := []string{
		filepath.Join(cwd, "packaging", "shared", "assets", "io.github.AzPepoze.linux-wallpaperengine-gui.png"), // dev
		filepath.Join(appDir, "icon.png"), // next to binary
		"/usr/share/icons/hicolor/512x512/apps/io.github.AzPepoze.linux-wallpaperengine-gui.png",
	}

	var iconData []byte
	var foundPath string
	for _, p := range iconPaths {
		data, err := os.ReadFile(p)
		if err == nil {
			iconData = data
			foundPath = p
			break
		}
	}

	if iconData != nil {
		fmt.Printf("[BACKEND] Found tray icon at: %s (%d bytes)\n", foundPath, len(iconData))
		systray.SetIcon(iconData)
	} else {
		fmt.Printf("[BACKEND] ERROR: Tray icon not found. Searched in: %v\n", iconPaths)
	}

	// Optionally hide the tray label per user config
	appConfig, err := config.ReadConfig()
	if err == nil && appConfig.HideTrayLabel {
		systray.SetTitle("")
		systray.SetTooltip("")
	} else {
		systray.SetTooltip("Linux Wallpaper Engine GUI")
		systray.SetTitle("Linux Wallpaper Engine GUI")
	}

	language := i18n.Resolve(appConfig.Language)
	stateMutex.Lock()
	menuLanguage = language
	stateMutex.Unlock()

	menuShow = systray.AddMenuItem("", "")
	menuClose = systray.AddMenuItem("", "")
	menuRestart = systray.AddMenuItem("", "")
	menuPause = systray.AddMenuItem("", "")
	systray.AddSeparator()
	menuQuit = systray.AddMenuItem("", "")
	relabel()

	go func() {
		for {
			select {
			case <-menuShow.ClickedCh:
				if onShow != nil {
					onShow()
				}
			case <-menuClose.ClickedCh:
				if onClose != nil {
					onClose()
				}
			case <-menuRestart.ClickedCh:
				if onRestartWallpaper != nil {
					onRestartWallpaper()
				}
			case <-menuPause.ClickedCh:
				if onTogglePause != nil {
					onTogglePause()
				}
			case <-menuQuit.ClickedCh:
				if onQuit != nil {
					onQuit()
				}
			}
		}
	}()
}

func onExit() {
	// Cleanup if needed
}

// SetLanguage relabels the tray menu in place. Unknown codes are ignored.
func SetLanguage(language string) {
	if !i18n.Available(language) {
		logger.Printf("Ignoring unknown tray language: %q", language)
		return
	}
	stateMutex.Lock()
	menuLanguage = language
	stateMutex.Unlock()
	relabel()
}

func relabel() {
	stateMutex.Lock()
	language := menuLanguage
	isPaused := paused
	stateMutex.Unlock()
	if menuShow == nil {
		return
	}
	text := func(key string) string { return i18n.T(language, "tray.menu."+key) }

	menuShow.SetTitle(text("show"))
	menuShow.SetTooltip(text("showTooltip"))
	menuClose.SetTitle(text("hide"))
	menuClose.SetTooltip(text("hideTooltip"))
	menuRestart.SetTitle(text("restartWallpaper"))
	menuRestart.SetTooltip(text("restartWallpaperTooltip"))
	if isPaused {
		menuPause.SetTitle(text("resumeWallpaper"))
		menuPause.SetTooltip(text("resumeWallpaperTooltip"))
	} else {
		menuPause.SetTitle(text("pauseWallpaper"))
		menuPause.SetTooltip(text("pauseWallpaperTooltip"))
	}
	menuQuit.SetTitle(text("quit"))
	menuQuit.SetTooltip(text("quitTooltip"))
}

// UpdateTitle sets or hides the tray label at runtime (no restart needed).
func UpdateTitle(hide bool) {
	if hide {
		systray.SetTitle("")
		systray.SetTooltip("")
	} else {
		systray.SetTooltip("Linux Wallpaper Engine GUI")
		systray.SetTitle("Linux Wallpaper Engine GUI")
	}
}

func Quit() {
	systray.Quit()
}
