package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	createWindow     = user32.NewProc("CreateWindowExW")
	defWindow        = user32.NewProc("DefWindowProcW")
	showWindow       = user32.NewProc("ShowWindow")
	destroyWindow    = user32.NewProc("DestroyWindow")
	windowText       = user32.NewProc("SetWindowTextW")
	getWindowText    = user32.NewProc("GetWindowTextW")
	getWindowRect    = user32.NewProc("GetWindowRect")
	enableWindow     = user32.NewProc("EnableWindow")
	sendMessage      = user32.NewProc("SendMessageW")
	postMessage      = user32.NewProc("PostMessageW")
	setFocus         = user32.NewProc("SetFocus")
	setWindowPos     = user32.NewProc("SetWindowPos")
	findWindow       = user32.NewProc("FindWindowW")
	getForeground    = user32.NewProc("GetForegroundWindow")
	setForeground    = user32.NewProc("SetForegroundWindow")
	getClassName     = user32.NewProc("GetClassNameW")
	isWindowVisible  = user32.NewProc("IsWindowVisible")
	isIconic         = user32.NewProc("IsIconic")
	getWindowLong    = user32.NewProc("GetWindowLongW")
	registerClass    = user32.NewProc("RegisterClassExW")
	getMessage       = user32.NewProc("GetMessageW")
	translateMsg     = user32.NewProc("TranslateMessage")
	dispatchMsg      = user32.NewProc("DispatchMessageW")
	isDialogMessage  = user32.NewProc("IsDialogMessageW")
	postQuit         = user32.NewProc("PostQuitMessage")
	setTimer         = user32.NewProc("SetTimer")
	killTimer        = user32.NewProc("KillTimer")
	loadIcon         = user32.NewProc("LoadIconW")
	loadCursor       = user32.NewProc("LoadCursorW")
	getCursorPos     = user32.NewProc("GetCursorPos")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	registerHotKey   = user32.NewProc("RegisterHotKey")
	unregisterHotKey = user32.NewProc("UnregisterHotKey")
	findWindowEx     = user32.NewProc("FindWindowExW")
	getDpi           = user32.NewProc("GetDpiForWindow")
	setDpiContext    = user32.NewProc("SetProcessDpiAwarenessContext")
	messageBox       = user32.NewProc("MessageBoxW")
	enumMonitors     = user32.NewProc("EnumDisplayMonitors")
	getMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	enumWindows      = user32.NewProc("EnumWindows")
	updateLayered    = user32.NewProc("UpdateLayeredWindow")
	getDC            = user32.NewProc("GetDC")
	releaseDC        = user32.NewProc("ReleaseDC")
	createMenu       = user32.NewProc("CreatePopupMenu")
	appendMenu       = user32.NewProc("AppendMenuW")
	trackMenu        = user32.NewProc("TrackPopupMenu")
	destroyMenu      = user32.NewProc("DestroyMenu")
	registerMessage  = user32.NewProc("RegisterWindowMessageW")

	instanceModule = kernel32.NewProc("GetModuleHandleW")
	createMutex    = kernel32.NewProc("CreateMutexW")
	closeHandle    = kernel32.NewProc("CloseHandle")

	createDIB    = gdi32.NewProc("CreateDIBSection")
	createDC     = gdi32.NewProc("CreateCompatibleDC")
	deleteDC     = gdi32.NewProc("DeleteDC")
	selectObject = gdi32.NewProc("SelectObject")
	deleteObject = gdi32.NewProc("DeleteObject")
	createFont   = gdi32.NewProc("CreateFontW")
	notifyIcon   = shell32.NewProc("Shell_NotifyIconW")
	dwmAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
)

//go:uintptrescapes
func win(p *syscall.LazyProc, args ...uintptr) uintptr {
	value, _, _ := p.Call(args...)
	return value
}

func wide(value string) *uint16 {
	return syscall.StringToUTF16Ptr(value)
}

func signed(value int) uintptr { return uintptr(value) }

func textOf(handle uintptr) string {
	var text [160]uint16
	win(getWindowText, handle, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return syscall.UTF16ToString(text[:])
}

func classOf(handle uintptr) string {
	var text [96]uint16
	win(getClassName, handle, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return syscall.UTF16ToString(text[:])
}

type winRect struct{ left, top, right, bottom int32 }
type winPoint struct{ x, y int32 }

type winClass struct {
	size, style                        uint32
	procedure                          uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name, smallIcon              uintptr
}

type winMsg struct {
	window         uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	point          winPoint
	private        uint32
}

type monitorInfo struct {
	size         uint32
	bounds, work winRect
	flags        uint32
}

type bitmapInfo struct {
	size                   uint32
	width, height          int32
	planes, bitCount       uint16
	compression, sizeImage uint32
	xPixels, yPixels       int32
	used, important        uint32
}

type trayIcon struct {
	size               uint32
	window             uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, stateMask   uint32
	info               [256]uint16
	version            uint32
	title              [64]uint16
	infoFlags          uint32
	guid               [16]byte
	balloonIcon        uintptr
}

func failBox(message string) {
	win(messageBox, 0, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide("Weatherdesk"))), 0x10)
}

func register(name string, callback uintptr, background uintptr, icon uintptr) error {
	className := wide(name)
	class := winClass{procedure: callback, background: background, icon: icon,
		cursor: win(loadCursor, 0, 32512), instance: module, name: uintptr(unsafe.Pointer(className))}
	class.size = uint32(unsafe.Sizeof(class))
	result, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class)))
	runtime.KeepAlive(className)
	if result == 0 {
		return fmt.Errorf("register window: %w", err)
	}
	return nil
}
