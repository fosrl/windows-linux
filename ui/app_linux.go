package ui

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// checkWebView always succeeds on Linux: WebKitGTK is a package dependency,
// so the binary would not have started without it.
func checkWebView() error { return nil }

// beforeAppStart runs just before the Wails application is created.
func beforeAppStart() {
	// Wayland compositors decide where ordinary windows go. Where the tray
	// popup can be a layer surface it is placed that way and the UI runs on
	// Wayland; otherwise it runs under XWayland, the only other way to place
	// the popup. Under native Wayland KWin also gives the frameless popup a
	// title bar. Setting GDK_BACKEND overrides this.
	layerShell := layerShellUsable()
	if os.Getenv("GDK_BACKEND") == "" {
		if layerShell {
			os.Setenv("GDK_BACKEND", "wayland")
		} else {
			os.Setenv("GDK_BACKEND", "x11")
		}
	}
	trayOnLayerShell = layerShell && os.Getenv("GDK_BACKEND") == "wayland"

	// Wails turns WebKit's DMA-BUF renderer off on NVIDIA, where it draws
	// nothing under X11. Without it WebKit never erases a transparent window:
	// every submenu the popup closed stayed on screen. On Wayland the renderer
	// works on NVIDIA, so it stays on there unless the user turned it off.
	if os.Getenv("GDK_BACKEND") == "wayland" && !startedWithEnv("WEBKIT_DISABLE_DMABUF_RENDERER") {
		os.Unsetenv("WEBKIT_DISABLE_DMABUF_RENDERER")
	}
}

// startedWithEnv reports whether the process was started with name set.
// os.Getenv can't tell: Wails sets variables of its own before main runs.
func startedWithEnv(name string) bool {
	env, _ := os.ReadFile("/proc/self/environ")
	for _, v := range strings.Split(string(env), "\x00") {
		if strings.HasPrefix(v, name+"=") {
			return true
		}
	}
	return false
}

func setPlatformOptions(opts *application.Options) {
	if icon := appIconPNG(); icon != nil {
		opts.Icon = icon
	}
	opts.Linux = application.LinuxOptions{
		DisableQuitOnLastWindowClosed: true,
		ProgramName:                   "pangolin-client",
	}
}

// webviewUserDataPath is empty on Linux. On Windows it locates WebView2 data
// left by releases from before setup existed; no such Linux releases exist.
func webviewUserDataPath() string { return "" }
