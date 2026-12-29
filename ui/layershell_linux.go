package ui

/*
#cgo pkg-config: gtk+-3.0
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <gtk/gtk.h>

// gtk-layer-shell is loaded at run time, so it is neither a build nor a
// package dependency: without it the UI runs under XWayland as before.
static gboolean (*layerIsLayerWindow)(GtkWindow *);
static void (*layerInitForWindow)(GtkWindow *);
static void (*layerSetNamespace)(GtkWindow *, const char *);
static void (*layerSetLayer)(GtkWindow *, int);
static void (*layerSetKeyboardMode)(GtkWindow *, int);
static void (*layerSetAnchor)(GtkWindow *, int, gboolean);
static void (*layerSetMargin)(GtkWindow *, int, int);

// Values of GtkLayerShellLayer, GtkLayerShellKeyboardMode and GtkLayerShellEdge.
enum { layerTop = 2, keyboardOnDemand = 2 };
enum { edgeLeft, edgeRight, edgeTop, edgeBottom };

static int pangolinLayerShellLoad(void) {
	void *lib = dlopen("libgtk-layer-shell.so.0", RTLD_NOW);
	if (!lib) return 0;
	layerIsLayerWindow = dlsym(lib, "gtk_layer_is_layer_window");
	layerInitForWindow = dlsym(lib, "gtk_layer_init_for_window");
	layerSetNamespace = dlsym(lib, "gtk_layer_set_namespace");
	layerSetLayer = dlsym(lib, "gtk_layer_set_layer");
	layerSetKeyboardMode = dlsym(lib, "gtk_layer_set_keyboard_mode");
	layerSetAnchor = dlsym(lib, "gtk_layer_set_anchor");
	layerSetMargin = dlsym(lib, "gtk_layer_set_margin");
	return layerIsLayerWindow && layerInitForWindow && layerSetNamespace && layerSetLayer &&
		layerSetKeyboardMode && layerSetAnchor && layerSetMargin;
}

// pangolinLayerPlace makes w a layer surface the first time, which has to
// happen before it is first shown, then sizes it and anchors it to a corner of
// the screen. The compositor chooses the screen, normally the one in use.
static void pangolinLayerPlace(void *w, int right, int bottom, int marginX, int marginY, int width, int height) {
	GtkWindow *win = GTK_WINDOW(w);
	if (!layerIsLayerWindow(win)) {
		layerInitForWindow(win);
		layerSetNamespace(win, "pangolin-client");
		layerSetLayer(win, layerTop);
		layerSetKeyboardMode(win, keyboardOnDemand);
	}
	layerSetAnchor(win, edgeLeft, !right);
	layerSetAnchor(win, edgeRight, right);
	layerSetAnchor(win, edgeTop, !bottom);
	layerSetAnchor(win, edgeBottom, bottom);
	layerSetMargin(win, right ? edgeRight : edgeLeft, marginX);
	layerSetMargin(win, bottom ? edgeBottom : edgeTop, marginY);
	// A layer surface takes its size from what the window asks for.
	gtk_widget_set_size_request(GTK_WIDGET(win), width, height);
}
*/
import "C"

import (
	"os"
	"strings"

	"github.com/fosrl/newt/logger"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// On Wayland an ordinary window goes wherever the compositor puts it. Where
// the compositor has wlr-layer-shell (Hyprland, Sway, niri, river, labwc,
// COSMIC and others; not GNOME), the tray popup is a layer surface instead,
// like a panel's own menus: the app picks the screen corner and the distance
// from it, and the compositor keeps the popup clear of panels. Everywhere
// else the UI runs under XWayland; see beforeAppStart.

// trayOnLayerShell is set once, before the application starts.
var trayOnLayerShell bool

// layerShellUsable reports whether the tray popup can be a layer surface in
// this session. It runs before GTK starts, so it asks the compositor itself.
func layerShellUsable() bool {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return false
	}
	// Plasma has layer-shell too, but its tray clicks are only worked out for
	// XWayland (see plasmaclick_linux.go), so it stays there for now.
	if strings.Contains(os.Getenv("XDG_CURRENT_DESKTOP"), "KDE") {
		return false
	}
	if !waylandSupports("zwlr_layer_shell_v1") {
		return false
	}
	if C.pangolinLayerShellLoad() == 0 {
		logger.Info("Tray: gtk-layer-shell is not installed, running under XWayland")
		return false
	}
	return true
}

// placeTrayLayer shows the popup at bounds (in GTK units, which are the
// compositor's logical pixels here). The bounds are on the first screen, as
// nothing says where the tray is (see trayFallbackCorner), and carry over to
// whichever screen the compositor picks as a corner and margins.
func placeTrayLayer(bounds application.Rect) {
	mons := monitors()
	if len(mons) == 0 {
		return
	}
	right, bottom, marginX, marginY := layerAnchor(bounds, mons[0].Bounds)
	logger.Debug("Tray: layer surface %dx%d, right=%v bottom=%v, margins %d,%d", bounds.Width, bounds.Height, right, bottom, marginX, marginY)
	application.InvokeSync(func() {
		if native := trayWindow.NativeWindow(); native != nil {
			C.pangolinLayerPlace(native, cBool(right), cBool(bottom),
				C.int(marginX), C.int(marginY), C.int(bounds.Width), C.int(bounds.Height))
		}
	})
}

// layerAnchor turns bounds on a screen into what a layer surface takes: the
// screen corner nearest to them and the distance from each of its two edges.
// The compositor measures those from the edge of the space panels leave free,
// so a popup that touches the screen edge ends up right beside the panel.
func layerAnchor(bounds, screen application.Rect) (right, bottom bool, marginX, marginY int) {
	marginX = bounds.X - screen.X
	if fromRight := screen.X + screen.Width - (bounds.X + bounds.Width); fromRight < marginX {
		right, marginX = true, fromRight
	}
	marginY = bounds.Y - screen.Y
	if fromBottom := screen.Y + screen.Height - (bounds.Y + bounds.Height); fromBottom < marginY {
		bottom, marginY = true, fromBottom
	}
	return right, bottom, max(marginX, 0), max(marginY, 0)
}

func cBool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
