package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/therealmaxo/BeamServ-UI/internal/program"
)

const (
	scriptInTopFrame = 1
	scriptAtStart    = 0
	cookiesInSQLite  = 1
	folderDownloads  = 2
	decisionResponse = 2
	answerClose      = 1
	answerCancel     = 2
	leftButton       = 1
	atDownload       = 102 // codes of errors that only say that a page did not change
	atCancel         = 302
)

// edges are the numbers of GdkWindowEdge.
var edges = map[string]int32{"nw": 0, "n": 1, "ne": 2, "w": 3, "e": 4, "sw": 5, "s": 6, "se": 7}

type gtkWindow struct {
	window, view uintptr
	on           events
	runWaiting   uintptr // callback for things that have to happen on the thread of GTK

	mu      sync.Mutex
	waiting []func()
}

func newWindow(folder string, on events) (window, error) {
	runtime.LockOSThread() // GTK only works on one thread
	if _, err := os.Stat("/proc/driver/nvidia"); err == nil {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1") // the window stays empty with the driver of NVIDIA otherwise
	}
	if err := loadLibraries(); err != nil {
		return nil, err
	}
	if !gtkInitCheck(0, 0) {
		return nil, errors.New("There is no graphical desktop. On a server, use beamserv-ui without a window.")
	}
	gSetPrgname("beamserv-ui") // connects the window with the .desktop file and its icon
	preferDark()

	w := &gtkWindow{window: gtkWindowNew(0), on: on}
	w.runWaiting = purego.NewCallback(w.onIdle)
	gtkWindowSetTitle(w.window, "BeamServ-UI")
	gtkWindowSetIconName(w.window, "beamserv-ui")
	gtkWindowSetDecorated(w.window, false)
	before, again := loadShape(folder)
	if !again {
		before = shape{Width: 1280, Height: 820}
	}
	gtkWindowSetDefaultSize(w.window, int32(before.Width), int32(before.Height))
	if before.Maximized {
		gtkWindowMaximize(w.window)
	}

	context := webContextGetDefault()
	cookiesSetStorage(webContextGetCookies(context), filepath.Join(folder, "cookies.db"), cookiesInSQLite)
	manager := contentManagerNew()
	contentManagerRegister(manager, "app")
	frame := script("text => webkit.messageHandlers.app.postMessage(text)", "sides: ['n', 'e', 's', 'w', 'ne', 'se', 'sw', 'nw'], bordered: true")
	contentManagerAddScript(manager, userScriptNew(frame, scriptInTopFrame, scriptAtStart, 0, 0))
	w.view = webViewNew(manager)
	webViewSetBackground(w.view, &rgba{0.027, 0.027, 0.031, 1})
	gtkWidgetSetSizeRequest(w.view, 360, 480)
	gtkContainerAdd(w.window, w.view)

	connect(manager, "script-message-received::app", func(_, result, _ uintptr) uintptr {
		text := valueToString(resultGetValue(result))
		message := textAt(text)
		gFree(text)
		on.receive(w, message)
		return 0
	})
	connect(w.view, "load-failed", func(_, _, _, err, _ uintptr) uintptr {
		if code := (*gError)(pointer(err)).code; code == atDownload || code == atCancel {
			return 0
		}
		on.failed()
		return 1 // instead of the page with an error
	})
	connect(w.view, "load-failed-with-tls-errors", func(_, _, _, _, _ uintptr) uintptr { on.failed(); return 1 })
	connect(w.window, "notify::is-maximized", func(_, _, _ uintptr) uintptr { w.showFrame(); return 0 })
	connect(w.window, "delete-event", func(_, _, _ uintptr) uintptr {
		if !on.mayClose() {
			return 1
		}
		w.shape(before).save(folder)
		return 0
	})
	connect(w.window, "destroy", func(_, _ uintptr) uintptr { gtkMainQuit(); return 0 })
	w.followDownloads(context)
	return w, nil
}

// connect calls f, a function with as many arguments as the signal has plus an unused one. It stays in memory forever.
func connect(object uintptr, signal string, f any) {
	connectCallback(object, signal, purego.NewCallback(f))
}

func connectCallback(object uintptr, signal string, callback uintptr) {
	gSignalConnectData(object, signal, callback, 0, 0, 0)
}

// followDownloads saves files in the folder for downloads and tells the website when they are there.
func (w *gtkWindow) followDownloads(context uintptr) {
	connect(w.view, "decide-policy", downloadUnknown)
	var broken uintptr // the download that failed last; "finished" follows right after
	decide := purego.NewCallback(chooseDestination)
	failed := purego.NewCallback(func(download, _, _ uintptr) uintptr { broken = download; return 0 })
	finished := purego.NewCallback(func(download, _ uintptr) uintptr {
		var path string
		if address, err := url.Parse(downloadGetDestination(download)); err == nil {
			path = address.Path
		}
		name, _ := json.Marshal(filepath.Base(path))
		webViewRunScript(w.view, fmt.Sprintf("window.beamservPage?.downloaded(%s, %t)", name, download != broken), 0, 0, 0)
		broken = 0
		return 0
	})
	connect(context, "download-started", func(_, download, _ uintptr) uintptr {
		connectCallback(download, "decide-destination", decide)
		connectCallback(download, "failed", failed)
		connectCallback(download, "finished", finished)
		return 0
	})
}

// downloadUnknown saves what the window cannot show, such as mods.
func downloadUnknown(_, decision uintptr, kind int32, _ uintptr) uintptr {
	if kind != decisionResponse || responseDecisionCanShow(decision) {
		return 0
	}
	policyDecisionDownload(decision)
	return 1
}

func chooseDestination(download, suggested, _ uintptr) uintptr {
	folder := gGetUserSpecialDir(folderDownloads)
	if folder == "" {
		folder, _ = os.UserHomeDir()
	}
	address := gFilenameToURI(freeName(folder, filepath.Base(textAt(suggested))), 0, 0)
	downloadSetDestination(download, textAt(address))
	gFree(address)
	return 1
}

// freeName adds a number if there is a file with this name already.
func freeName(folder, name string) string {
	path := filepath.Join(folder, name)
	extension := filepath.Ext(name)
	for i := 1; ; i++ {
		if _, err := os.Stat(path); err != nil {
			return path
		}
		path = filepath.Join(folder, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, extension), i, extension))
	}
}

func preferDark() {
	var on gValue
	gValueInit(&on, typeBoolean)
	gValueSetBoolean(&on, true)
	gObjectSetProperty(gtkSettingsGetDefault(), "gtk-application-prefer-dark-theme", &on)
}

// textAt reads a C string.
func textAt(address uintptr) string {
	if address == 0 {
		return ""
	}
	start := pointer(address)
	length := 0
	for *(*byte)(unsafe.Add(start, length)) != 0 {
		length++
	}
	return string(unsafe.Slice((*byte)(start), length))
}

// pointer turns the address of something that belongs to a library into a pointer.
func pointer(address uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&address)) }

// onWindowThread runs f as soon as GTK has time.
func (w *gtkWindow) onWindowThread(f func()) {
	w.mu.Lock()
	w.waiting = append(w.waiting, f)
	w.mu.Unlock()
	gIdleAdd(w.runWaiting, 0)
}

func (w *gtkWindow) onIdle(uintptr) uintptr {
	w.mu.Lock()
	waiting := w.waiting
	w.waiting = nil
	w.mu.Unlock()
	for _, f := range waiting {
		f()
	}
	return 0 // only once
}

func (w *gtkWindow) navigate(address string) {
	w.onWindowThread(func() { webViewLoadURI(w.view, address) })
}

func (w *gtkWindow) run() {
	gtkWidgetShowAll(w.window)
	gtkMain()
}

func (w *gtkWindow) drag() {
	x, y := mousePosition()
	gtkWindowBeginMove(w.window, leftButton, x, y, 0)
}

func (w *gtkWindow) resize(side string) {
	if edge, ok := edges[side]; ok {
		x, y := mousePosition()
		gtkWindowBeginResize(w.window, edge, leftButton, x, y, 0)
	}
}

func mousePosition() (x, y int32) {
	mouse := gdkSeatGetPointer(gdkDisplayGetSeat(gdkDisplayGetDefault()))
	gdkDeviceGetPosition(mouse, 0, &x, &y)
	return x, y
}

func (w *gtkWindow) minimize() { gtkWindowIconify(w.window) }

func (w *gtkWindow) maximize() {
	if gtkWindowIsMaximized(w.window) {
		gtkWindowUnmaximize(w.window)
	} else {
		gtkWindowMaximize(w.window)
	}
}

func (w *gtkWindow) close() { w.onWindowThread(func() { gtkWindowClose(w.window) }) }

func (w *gtkWindow) showFrame() {
	w.onWindowThread(func() { webViewRunScript(w.view, w.on.frameScript(gtkWindowIsMaximized(w.window)), 0, 0, 0) })
}

func (w *gtkWindow) runScript(script string) {
	w.onWindowThread(func() { webViewRunScript(w.view, script, 0, 0, 0) })
}

func (w *gtkWindow) setZoom(factor float64) {
	w.onWindowThread(func() { webViewSetZoom(w.view, factor) })
}

// shape is what to remember. A maximized window keeps the size it had before, as GTK does not tell it.
func (w *gtkWindow) shape(before shape) shape {
	if gtkWindowIsMaximized(w.window) {
		before.Maximized = true
		return before
	}
	var width, height int32
	gtkWindowGetSize(w.window, &width, &height)
	return shape{Width: int(width), Height: int(height)}
}

func (w *gtkWindow) ask(question string) bool {
	dialog := gtkDialogNew()
	defer gtkWidgetDestroy(dialog)
	gtkWindowSetTitle(dialog, "BeamServ-UI")
	gtkWindowSetTransient(dialog, w.window)
	gtkWindowSetModal(dialog, true)
	gtkWindowSetResizable(dialog, false)
	label := gtkLabelNew(question)
	gtkLabelSetLineWrap(label, true)
	gtkLabelSetMaxWidth(label, 46)
	for _, setMargin := range gtkWidgetSetMargin {
		setMargin(label, 18)
	}
	gtkContainerAdd(gtkDialogGetContentArea(dialog), label)
	gtkDialogAddButton(dialog, "gtk-cancel", answerCancel)
	gtkDialogAddButton(dialog, "gtk-close", answerClose)
	gtkWidgetShowAll(dialog)
	return gtkDialogRun(dialog) == answerClose
}

func showError(err error) {
	fmt.Fprintln(os.Stderr, "BeamServ-UI:", err)
	exec.Command("notify-send", "--icon=dialog-error", "BeamServ-UI", err.Error()).Run() // started from a menu, nobody sees the line above
}

func openOutside(address string) {
	if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
		return
	}
	if err := exec.Command("xdg-open", address).Start(); err != nil {
		slog.Error("opening the browser", "error", err)
	}
}

func homeFolder() (string, error) {
	if folder := os.Getenv("XDG_DATA_HOME"); folder != "" {
		return filepath.Join(folder, "beamserv-ui"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "beamserv-ui"), err
}

// isOpenAlready is only of use on Windows, where a program is started again to find its window.
func isOpenAlready() bool { return false }

func startAgain() error { return program.StartAgain() }
