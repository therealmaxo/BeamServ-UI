package main

import (
	"bytes"
	"errors"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/therealmaxo/BeamServ-UI/internal/i18n"
	"github.com/therealmaxo/BeamServ-UI/internal/program"
)

const (
	iconID            = 1 // see winres/winres.json
	imageIcon         = 1
	defaultSizeShared = 0x8040
	warningYesNo      = 0x34
	answerYes         = 6
	longestWait       = 5000 // milliseconds until the window opens even if the page is not there yet
	webViewDownload   = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
	webViewBackground = "WEBVIEW2_DEFAULT_BACKGROUND_COLOR"
)

var errNoWebView = errors.New("Microsoft Edge WebView2 is missing. The download opens in your browser. Install it and start BeamServ-UI again.")

// windowsWindow fills a window without a title bar with WebView2, the browser of Windows for programs.
type windowsWindow struct {
	frameWindow
	view    *edge.Chromium
	on      events
	how     uintptr // to show it the first time
	zoom    float64
	mu      sync.Mutex
	waiting []func()
}

func newWindow(folder string, on events) (window, error) {
	runtime.LockOSThread() // a window belongs to one thread
	if err := loadLoader(filepath.Join(folder, "WebView2Loader.dll")); err != nil {
		return nil, err
	}
	if installed, err := webviewloader.GetInstalledVersion(); err != nil || installed == "" {
		slog.Error("WebView2", "installed", installed, "error", err)
		openOutside(webViewDownload)
		return nil, errNoWebView
	}
	os.Setenv(webViewBackground, "FF070708") // otherwise it flashes white

	noteVersion()

	w := &windowsWindow{view: edge.NewChromium(), on: on, how: showNormal, zoom: 1}
	w.smallest = point{420, 560}
	w.onSize = func() {
		if w.view.GetController() != nil { // it takes a moment until there is a page
			w.view.Resize()
			w.showFrame()
		}
	}
	w.onMove = func() { w.view.NotifyParentWindowPositionChanged() }
	w.onActivate = w.view.Focus
	w.onTimer = w.appear
	w.onWaiting = w.runWaiting
	w.onShutdown = on.shutdown
	w.onClose = func() bool {
		if !on.mayClose() {
			return false
		}
		w.shape().save(folder)
		return true
	}
	var instance windows.Handle
	windows.GetModuleHandleEx(0, nil, &instance)
	icon, _, _ := loadImage.Call(uintptr(instance), iconID, imageIcon, 0, 0, defaultSizeShared)
	if err := openFrame(icon, &w.frameWindow); err != nil {
		return nil, err
	}
	before, again := loadShape(folder)
	w.place(before, again)
	if before.Maximized {
		w.how = showMaximized
	}

	w.view.DataPath = filepath.Join(folder, "window")
	w.view.MessageCallback = func(message string) { on.receive(w, message) }
	w.view.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, result *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if couldNotLoad(result) {
			on.failed()
			return
		}
		w.applyZoom() // WebView2 may forget it when the address changes
		w.appear()
	}
	if !w.view.Embed(w.handle) {
		return nil, errNoWebView
	}
	w.view.Resize()
	if err := likeAProgram(w.view); err != nil {
		slog.Warn("setting up WebView2", "error", err)
	}
	// The left, right and lower edge lie outside of the page, where Windows takes care of them
	w.view.Init(script("text => window.chrome.webview.postMessage(text)", "sides: ['n', 'ne', 'nw'], bordered: false"))
	setTimer.Call(w.handle, firstTimer, longestWait, 0)
	return w, nil
}

// likeAProgram switches off what only makes sense in a browser.
func likeAProgram(view *edge.Chromium) error {
	settings, err := view.GetSettings()
	if err != nil {
		return err
	}
	return errors.Join(
		worked(settings.PutAreDevToolsEnabled(false)),
		worked(settings.PutIsStatusBarEnabled(false)),
		worked(settings.PutIsBuiltInErrorPageEnabled(false)),
		worked(settings.PutAreBrowserAcceleratorKeysEnabled(false)), // reload, search, print
		worked(settings.PutIsSwipeNavigationEnabled(false)),
		worked(settings.PutIsZoomControlEnabled(false)), // frame.js does it, so that the size is remembered
	)
}

// worked leaves out errors that do not say anything: the package returns whatever Windows reported last.
func worked(err error) error {
	if number, ok := err.(windows.Errno); ok && number == windows.ERROR_SUCCESS {
		return nil
	}
	return err
}

// couldNotLoad tells whether there is no page. A download also ends the loading of a page, but that is no failure.
func couldNotLoad(result *edge.ICoreWebView2NavigationCompletedEventArgs) bool {
	const isSuccess, status = 3, 4 // places in the table of functions
	args := (*struct{ functions *[6]edge.ComProc })(unsafe.Pointer(result))
	var success, reason int32
	args.functions[isSuccess].Call(uintptr(unsafe.Pointer(result)), uintptr(unsafe.Pointer(&success)))
	args.functions[status].Call(uintptr(unsafe.Pointer(result)), uintptr(unsafe.Pointer(&reason)))
	if success != 0 {
		return false
	}
	slog.Info("page not loaded", "reason", reason)
	const (
		firstCertificate, badAnswer = 1, 8
		reset, unknownName          = 10, 13
	)
	return reason >= firstCertificate && reason <= badAnswer || reason >= reset && reason <= unknownName
}

// appear shows the window once there is something to see.
func (w *windowsWindow) appear() {
	if w.visible() || w.how == 0 {
		return
	}
	// WebView2 sometimes stays empty if its window was hidden in the beginning
	w.view.Hide()
	w.view.Show()
	w.show(w.how)
	w.how = 0
	w.view.Focus()
}

// loadLoader loads the library of Microsoft that starts WebView2 from a file. The package webview2 would otherwise
// run it from memory, which does not work everywhere and looks suspicious to virus scanners.
func loadLoader(path string) error {
	if now, _ := os.ReadFile(path); !bytes.Equal(now, webviewloader.WebView2Loader) {
		if err := os.WriteFile(path, webviewloader.WebView2Loader, 0o600); err != nil {
			return err
		}
	}
	_, err := windows.LoadLibrary(path)
	return err
}

// onWindowThread runs f as soon as the window has time.
func (w *windowsWindow) onWindowThread(f func()) {
	w.mu.Lock()
	w.waiting = append(w.waiting, f)
	w.mu.Unlock()
	postMessage.Call(w.handle, messageWaiting, 0, 0)
}

func (w *windowsWindow) runWaiting() {
	w.mu.Lock()
	waiting := w.waiting
	w.waiting = nil
	w.mu.Unlock()
	for _, f := range waiting {
		f()
	}
}

func (w *windowsWindow) navigate(address string) {
	w.onWindowThread(func() { w.view.Navigate(address) })
}

func (w *windowsWindow) run() { w.loop() }

func (w *windowsWindow) drag() { w.press(inTitleBar) }

func (w *windowsWindow) resize(side string) {
	if part, ok := hitCodes[side]; ok {
		w.press(part)
	}
}

func (w *windowsWindow) minimize() { w.show(showMinimize) }

func (w *windowsWindow) maximize() {
	if w.maximized() {
		w.show(showRestored)
	} else {
		w.show(showMaximized)
	}
}

func (w *windowsWindow) close() { postMessage.Call(w.handle, messageClose, 0, 0) }

func (w *windowsWindow) runScript(script string) {
	w.onWindowThread(func() { w.view.Eval(script) })
}

func (w *windowsWindow) setZoom(factor float64) {
	w.onWindowThread(func() {
		w.zoom = factor
		w.applyZoom()
	})
}

// applyZoom calls PutZoomFactor of ICoreWebView2Controller, which the package does not offer.
// Go hands the number over in the registers for whole numbers and for floating point numbers alike.
func (w *windowsWindow) applyZoom() {
	controller := w.view.GetController()
	if controller == nil {
		return
	}
	const putZoomFactor = 8 // place in the table of functions
	functions := (*struct {
		table *[putZoomFactor + 1]edge.ComProc
	})(unsafe.Pointer(controller)).table
	functions[putZoomFactor].Call(uintptr(unsafe.Pointer(controller)), uintptr(math.Float64bits(w.zoom)))
}

func (w *windowsWindow) showFrame() {
	w.onWindowThread(func() { w.view.Eval(w.on.frameScript(w.maximized())) })
}

func (w *windowsWindow) ask(question string) bool {
	answer, _ := windows.MessageBox(windows.HWND(w.handle), utf16(question), utf16("BeamServ-UI"), warningYesNo)
	return answer == answerYes
}

func showError(err error) {
	windows.MessageBox(0, utf16(i18n.Text(systemLanguage(), err.Error())), utf16("BeamServ-UI"), windows.MB_ICONERROR)
}

// systemLanguage is for messages before there is a page, which knows the chosen language.
func systemLanguage() string {
	names, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	for _, name := range names { // "de-DE"
		if language, _, _ := strings.Cut(name, "-"); i18n.Known(language) {
			return language
		}
	}
	return i18n.English
}

func openOutside(address string) {
	if strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://") {
		windows.ShellExecute(0, utf16("open"), utf16(address), nil, nil, windows.SW_SHOWNORMAL)
	}
}

func homeFolder() (string, error) {
	local, err := os.UserCacheDir() // %LocalAppData%
	return filepath.Join(local, "BeamServ-UI"), err
}

// noteVersion keeps the version right that Windows shows under "Installed apps", as the app updates itself.
func noteVersion() {
	entry, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\BeamServ-UI`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return // not installed
	}
	defer entry.Close()
	folder, _, err := entry.GetStringValue("InstallLocation")
	if err == nil && strings.EqualFold(filepath.Clean(folder), program.Folder()) {
		entry.SetStringValue("DisplayVersion", version)
	}
}

// only is held by the open app, so that a second start brings its window to the front instead of opening another one.
var only windows.Handle

func isOpenAlready() bool {
	var err error
	only, err = windows.CreateMutex(nil, false, utf16(`Local\BeamServ-UI`))
	if err != windows.ERROR_ALREADY_EXISTS {
		return false
	}
	window, _, _ := findWindow.Call(uintptr(unsafe.Pointer(utf16(windowClass))), 0)
	if window == 0 {
		return false // it is just closing
	}
	now := placement{size: sizeOfPlacement}
	getPlacement.Call(window, uintptr(unsafe.Pointer(&now)))
	if now.show == showMinimized {
		showWindow.Call(window, showRestored)
	}
	setForegroundWindow.Call(window)
	return true
}

func startAgain() error {
	file, err := program.File()
	if err != nil {
		return err
	}
	windows.CloseHandle(only)
	if err := exec.Command(file).Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
