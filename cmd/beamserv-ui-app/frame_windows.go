package main

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	windowClass      = "BeamServ-UI" // the installer looks for it, see deploy/windows
	overlapped       = 0x00CF0000    // WS_OVERLAPPEDWINDOW: a normal window, so that Windows still snaps, shadows and rounds it
	ownColour        = 0x00080707    // the background, written as 0x00BBGGRR
	darkTitleBar     = 20
	defaultDPI       = 96
	hideAutomatic    = 1 // ABS_AUTOHIDE
	taskbarState     = 4
	nearestMonitor   = 2
	leaveOrder       = 0x0004 | 0x0010 // SWP_NOZORDER, SWP_NOACTIVATE
	frameChanged     = 0x0020 | 0x0001 | 0x0002 | leaveOrder
	resizeBorder     = 33 // for GetSystemMetrics
	paddedBorder     = 92
	showMinimized    = 2
	showMaximized    = 3
	showNormal       = 1
	showMinimize     = 6
	showRestored     = 9
	inTitleBar       = 2 // answers to WM_NCHITTEST
	firstTimer       = 1
	sizeOfInfo       = uint32(unsafe.Sizeof(monitorInfo{}))
	sizeOfPlacement  = uint32(unsafe.Sizeof(placement{}))
	messageDestroy   = 0x0002
	messageMove      = 0x0003
	messageSize      = 0x0005
	messageActivate  = 0x0006
	messageClose     = 0x0010
	messageShutdown  = 0x0016
	messageSizeLimit = 0x0024
	messageFrame     = 0x0083
	messagePressed   = 0x00A1
	messageTimer     = 0x0113
	messageMoving    = 0x0216
	messageDPI       = 0x02E0
	messageWaiting   = 0x8000 // WM_APP
)

// hitCodes tell Windows which edge is being dragged.
var hitCodes = map[string]uintptr{"w": 10, "e": 11, "n": 12, "nw": 13, "ne": 14, "s": 15, "sw": 16, "se": 17}

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	dwmapi  = windows.NewLazySystemDLL("dwmapi.dll")

	registerClass       = user32.NewProc("RegisterClassExW")
	createWindow        = user32.NewProc("CreateWindowExW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	getMessage          = user32.NewProc("GetMessageW")
	translateMessage    = user32.NewProc("TranslateMessage")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	postQuitMessage     = user32.NewProc("PostQuitMessage")
	setTimer            = user32.NewProc("SetTimer")
	killTimer           = user32.NewProc("KillTimer")
	loadImage           = user32.NewProc("LoadImageW")
	loadCursor          = user32.NewProc("LoadCursorW")
	showWindow          = user32.NewProc("ShowWindow")
	isZoomed            = user32.NewProc("IsZoomed")
	isVisible           = user32.NewProc("IsWindowVisible")
	setWindowPos        = user32.NewProc("SetWindowPos")
	getPlacement        = user32.NewProc("GetWindowPlacement")
	setPlacement        = user32.NewProc("SetWindowPlacement")
	getDPI              = user32.NewProc("GetDpiForWindow")
	metricsForDPI       = user32.NewProc("GetSystemMetricsForDpi")
	monitorOf           = user32.NewProc("MonitorFromWindow")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	releaseCapture      = user32.NewProc("ReleaseCapture")
	getCursorPos        = user32.NewProc("GetCursorPos")
	findWindow          = user32.NewProc("FindWindowW")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	createSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	appBarMessage       = shell32.NewProc("SHAppBarMessage")
	extendFrame         = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	setWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
)

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

type message struct {
	window  uintptr
	message uint32
	a, b    uintptr
	time    uint32
	mouse   point
	_       uint32
}

type classInfo struct {
	size, style             uint32
	procedure               uintptr
	extraClass, extraWindow int32
	instance                windows.Handle
	icon, cursor, brush     uintptr
	menu, name              *uint16
	smallIcon               uintptr
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

type placement struct {
	size, flags, show uint32
	minimum, maximum  point
	normal            rect
}

type sizeLimits struct{ _, _, _, minimum, _ point }

type appBar struct {
	size          uint32
	window        uintptr
	message, edge uint32
	area          rect
	extra         uintptr
}

// frameWindow is a window without the usual title bar. The other three edges stay as they are in Windows.
type frameWindow struct {
	handle     uintptr
	smallest   point // in units of a screen without scaling
	onSize     func()
	onMove     func()
	onActivate func()
	onTimer    func()
	onWaiting  func()
	onClose    func() bool // whether it may close
	onShutdown func()
}

// openFrame creates the window without showing it.
func openFrame(icon uintptr, w *frameWindow) error {
	var instance windows.Handle
	windows.GetModuleHandleEx(0, nil, &instance)
	brush, _, _ := createSolidBrush.Call(ownColour)
	arrow, _, _ := loadCursor.Call(0, 32512)
	class := classInfo{
		procedure: windows.NewCallback(func(handle, message, a, b uintptr) uintptr {
			if w.handle == 0 {
				w.handle = handle // the first messages come before CreateWindowEx returns
			}
			return w.receive(uint32(message), a, b)
		}),
		instance: instance, icon: icon, smallIcon: icon, cursor: arrow, brush: brush, name: utf16(windowClass),
	}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return err
	}
	const anywhere = 0x80000000 // CW_USEDEFAULT
	handle, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), uintptr(unsafe.Pointer(utf16("BeamServ-UI"))),
		overlapped, anywhere, anywhere, anywhere, anywhere, 0, 0, uintptr(instance), 0)
	if handle == 0 {
		return err
	}
	dark := uint32(1)
	setWindowAttribute.Call(handle, darkTitleBar, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	line := struct{ left, right, top, bottom int32 }{top: 1} // keeps the shadow
	extendFrame.Call(handle, uintptr(unsafe.Pointer(&line)))
	setWindowPos.Call(handle, 0, 0, 0, 0, 0, frameChanged)
	return nil
}

func (w *frameWindow) receive(message uint32, a, b uintptr) uintptr {
	switch message {
	case messageFrame:
		if a == 0 {
			break
		}
		return w.removeTitleBar(message, a, b)
	case messageSizeLimit:
		limits := (*sizeLimits)(pointerAt(b))
		limits.minimum = point{w.scaled(w.smallest.x), w.scaled(w.smallest.y)}
		return 0
	case messageSize:
		w.onSize()
		return 0
	case messageMove, messageMoving:
		w.onMove()
	case messageActivate:
		if a&0xFFFF != 0 {
			w.onActivate()
		}
	case messageDPI: // the window came to a screen with another scaling
		wanted := (*rect)(pointerAt(b))
		setWindowPos.Call(w.handle, 0, uintptr(wanted.left), uintptr(wanted.top), uintptr(wanted.width()), uintptr(wanted.height()), leaveOrder)
		return 0
	case messageTimer:
		killTimer.Call(w.handle, firstTimer)
		w.onTimer()
		return 0
	case messageWaiting:
		w.onWaiting()
		return 0
	case messageShutdown:
		if a != 0 {
			w.onShutdown()
		}
		return 0
	case messageClose:
		if w.onClose() {
			destroyWindow.Call(w.handle)
		}
		return 0
	case messageDestroy:
		postQuitMessage.Call(0)
		return 0
	}
	result, _, _ := defWindowProc.Call(w.handle, uintptr(message), a, b)
	return result
}

// removeTitleBar lets the page reach up to the top edge. Windows Terminal does it the same way.
func (w *frameWindow) removeTitleBar(message uint32, a, b uintptr) uintptr {
	area := (*rect)(pointerAt(b)) // the whole window before, what is left for the page afterwards
	top := area.top
	if result, _, _ := defWindowProc.Call(w.handle, uintptr(message), a, b); result != 0 {
		return result
	}
	area.top = top
	if w.maximized() {
		area.top += w.borderHeight() // a maximized window is a bit larger than the screen
		if taskbarHides() {
			area.bottom -= 2 // otherwise the taskbar does not come back
		}
	}
	return 0
}

func (w *frameWindow) dpi() uint32 {
	dpi, _, _ := getDPI.Call(w.handle)
	if dpi == 0 {
		return defaultDPI
	}
	return uint32(dpi)
}

func (w *frameWindow) scaled(size int32) int32 { return size * int32(w.dpi()) / defaultDPI }

func (w *frameWindow) borderHeight() int32 {
	border, _, _ := metricsForDPI.Call(resizeBorder, uintptr(w.dpi()))
	padding, _, _ := metricsForDPI.Call(paddedBorder, uintptr(w.dpi()))
	return int32(border + padding)
}

func taskbarHides() bool {
	bar := appBar{}
	bar.size = uint32(unsafe.Sizeof(bar))
	state, _, _ := appBarMessage.Call(taskbarState, uintptr(unsafe.Pointer(&bar)))
	return state&hideAutomatic != 0
}

func (w *frameWindow) maximized() bool {
	yes, _, _ := isZoomed.Call(w.handle)
	return yes != 0
}

func (w *frameWindow) visible() bool {
	yes, _, _ := isVisible.Call(w.handle)
	return yes != 0
}

// place puts the window where it was, or in the middle of the screen. It stays hidden.
func (w *frameWindow) place(before shape, again bool) {
	area := rect{int32(before.X), int32(before.Y), int32(before.X + before.Width), int32(before.Y + before.Height)}
	if !again {
		monitor, _, _ := monitorOf.Call(w.handle, nearestMonitor)
		info := monitorInfo{size: sizeOfInfo}
		getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
		width := min(w.scaled(1280), info.work.width()*9/10)
		height := min(w.scaled(820), info.work.height()*9/10)
		left := (info.work.width() - width) / 2
		top := (info.work.height() - height) / 2
		area = rect{left, top, left + width, top + height} // counted from the corner of the work area
	}
	// Windows moves it back into view if that screen is gone
	setPlacement.Call(w.handle, uintptr(unsafe.Pointer(&placement{size: sizeOfPlacement, normal: area})))
}

func (w *frameWindow) shape() shape {
	now := placement{size: sizeOfPlacement}
	getPlacement.Call(w.handle, uintptr(unsafe.Pointer(&now)))
	const wasMaximized = 2 // WPF_RESTORETOMAXIMIZED, while it is minimized
	area := now.normal
	return shape{
		X: int(area.left), Y: int(area.top), Width: int(area.width()), Height: int(area.height()),
		Maximized: now.show == showMaximized || now.show == showMinimized && now.flags&wasMaximized != 0,
	}
}

func (w *frameWindow) show(how uintptr) { showWindow.Call(w.handle, how) }

// press acts as if the mouse was pressed on this part of the frame. Windows does the rest until it is released.
func (w *frameWindow) press(part uintptr) {
	var mouse point
	getCursorPos.Call(uintptr(unsafe.Pointer(&mouse)))
	releaseCapture.Call()
	postMessage.Call(w.handle, messagePressed, part, uintptr(uint32(uint16(mouse.x))|uint32(uint16(mouse.y))<<16))
}

func (w *frameWindow) loop() {
	var m message
	for {
		if more, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(more) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// pointerAt turns an address that Windows hands over into a pointer.
func pointerAt(address uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&address)) }

func utf16(text string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(text) // only fails with a zero byte in the text
	return p
}
