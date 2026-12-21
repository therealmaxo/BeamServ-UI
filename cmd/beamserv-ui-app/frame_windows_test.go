package main

import (
	"runtime"
	"testing"
	"unsafe"
)

var (
	getWindowRect  = user32.NewProc("GetWindowRect")
	getClientRect  = user32.NewProc("GetClientRect")
	clientToScreen = user32.NewProc("ClientToScreen")
	sendMessage    = user32.NewProc("SendMessageW")
	isWindow       = user32.NewProc("IsWindow")
)

func TestFrame(t *testing.T) {
	runtime.LockOSThread()
	mayClose := false
	nothing := func() {}
	w := &frameWindow{
		smallest: point{420, 560},
		onSize:   nothing, onMove: nothing, onActivate: nothing, onTimer: nothing, onWaiting: nothing, onShutdown: nothing,
		onClose: func() bool { return mayClose },
	}
	if err := openFrame(0, w); err != nil {
		t.Fatal(err)
	}
	areas := func() (outside, page rect) {
		getWindowRect.Call(w.handle, uintptr(unsafe.Pointer(&outside)))
		getClientRect.Call(w.handle, uintptr(unsafe.Pointer(&page)))
		var corner point
		clientToScreen.Call(w.handle, uintptr(unsafe.Pointer(&corner)))
		return outside, rect{corner.x, corner.y, corner.x + page.right, corner.y + page.bottom}
	}
	screen := func() rect {
		monitor, _, _ := monitorOf.Call(w.handle, nearestMonitor)
		info := monitorInfo{size: sizeOfInfo}
		getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
		return info.work
	}

	w.place(shape{}, false)
	if w.visible() {
		t.Error("the window shows before there is a page")
	}
	w.show(showNormal)
	outside, page := areas()
	t.Log("normal", outside, page, "screen", screen())
	if page.top != outside.top {
		t.Errorf("there is a title bar of %d", page.top-outside.top)
	}
	if page.left <= outside.left || page.right >= outside.right || page.bottom >= outside.bottom {
		t.Error("the other edges are gone, so nobody can resize the window", outside, page)
	}
	if s := screen(); outside.left < s.left || outside.top < s.top || outside.right > s.right || outside.bottom > s.bottom {
		t.Error("larger than the screen", outside, s)
	}

	w.show(showMaximized)
	_, page = areas()
	t.Log("maximized", page)
	if s := screen(); page.left != s.left || page.top != s.top || page.right != s.right || page.bottom < s.bottom-2 || page.bottom > s.bottom {
		t.Errorf("the page fills %v of the screen %v", page, s)
	}
	if !w.shape().Maximized {
		t.Error("forgets that it was maximized")
	}
	w.show(showRestored)
	if again, _ := areas(); again != outside {
		t.Errorf("comes back as %v instead of %v", again, outside)
	}

	want := shape{X: 100, Y: 60, Width: 800, Height: 600}
	w.place(want, true)
	w.show(showNormal)
	if got := w.shape(); got != want {
		t.Errorf("opens at %v instead of %v", got, want)
	}

	setWindowPos.Call(w.handle, 0, 0, 0, 10, 10, leaveOrder)
	if small, _ := areas(); small.width() != w.scaled(420) || small.height() != w.scaled(560) {
		t.Error("can get smaller than allowed", small)
	}

	sendMessage.Call(w.handle, messageClose, 0, 0)
	if there, _, _ := isWindow.Call(w.handle); there == 0 {
		t.Error("closes although it must not")
	}
	mayClose = true
	sendMessage.Call(w.handle, messageClose, 0, 0)
	if there, _, _ := isWindow.Call(w.handle); there != 0 {
		t.Error("does not close")
	}
}
