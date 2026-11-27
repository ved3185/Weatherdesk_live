package main

import (
	"fmt"
	"time"
	"unsafe"
)

type display struct {
	info                          monitorInfo
	window, dc, bitmap, oldBitmap uintptr
	render                        *animation
	cursorWind                    cursorWind
	visible                       bool
	id                            uintptr
}

const noActivate = 0x0010

func overlayProc(window, message, wParam, lParam uintptr) uintptr {
	switch message {
	case 0x0084: // WM_NCHITTEST
		return signed(-1)
	case 0x0021: // WM_MOUSEACTIVATE
		return 3
	}
	return win(defWindow, window, message, wParam, lParam)
}

func (d *display) open() error {
	b := d.info.bounds
	width, height := int(b.right-b.left), int(b.bottom-b.top)
	if width <= 0 || height <= 0 {
		return fmt.Errorf("display has invalid dimensions")
	}
	// Layered, click-through, topmost, hidden from the taskbar, and never activated.
	d.window = win(createWindow, 0x080800A8, uintptr(unsafe.Pointer(wide(overlayClass))), 0, 0x80000000,
		signed(int(b.left)), signed(int(b.top)), uintptr(width), uintptr(height), 0, 0, module, 0)
	if d.window == 0 {
		return fmt.Errorf("could not create the desktop overlay")
	}
	d.dc = win(createDC, 0)
	if d.dc == 0 {
		return fmt.Errorf("could not create the drawing surface")
	}
	info := bitmapInfo{width: int32(width), height: -int32(height), planes: 1, bitCount: 32}
	info.size = uint32(unsafe.Sizeof(info))
	var pixels unsafe.Pointer
	d.bitmap = win(createDIB, 0, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if d.bitmap == 0 || pixels == nil {
		return fmt.Errorf("could not allocate the desktop drawing surface")
	}
	d.oldBitmap = win(selectObject, d.dc, d.bitmap)
	if d.oldBitmap == 0 {
		return fmt.Errorf("could not select the desktop drawing surface")
	}
	d.render = newAnimation(width, height, unsafe.Slice((*uint32)(pixels), width*height),
		time.Now().UnixNano()+int64(d.id))
	return nil
}

func (d *display) show(want bool) {
	if want == d.visible {
		return
	}
	d.visible = want
	if want {
		win(setWindowPos, d.window, signed(-1), 0, 0, 0, 0, 0x0043|noActivate)
	} else {
		win(showWindow, d.window, 0)
	}
}

func (d *display) close() {
	if d.window != 0 {
		win(destroyWindow, d.window)
	}
	if d.oldBitmap != 0 {
		win(selectObject, d.dc, d.oldBitmap)
	}
	if d.bitmap != 0 {
		win(deleteObject, d.bitmap)
	}
	if d.dc != 0 {
		win(deleteDC, d.dc)
	}
}

func (d *display) paint(s scene, dt time.Duration) {
	d.render.frame(s, dt)
	b := d.info.bounds
	size := winPoint{b.right - b.left, b.bottom - b.top}
	pos := winPoint{b.left, b.top}
	source := winPoint{}
	blend := uint32(0x01ff0000) // AC_SRC_OVER, full source opacity, per-pixel alpha
	if win(updateLayered, d.window, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), d.dc, uintptr(unsafe.Pointer(&source)), 0, uintptr(unsafe.Pointer(&blend)), 2) != 0 {
		d.show(true)
	}
}

func (d *display) windows(all, icons []windowBounds, includeIcons bool) []windowBounds {
	b := d.info.bounds
	result := make([]windowBounds, 0, len(all)+len(icons)+1)
	addVisible := func(windows []windowBounds) {
		for _, w := range windows {
			if w.right <= int(b.left) || w.left >= int(b.right) ||
				w.bottom <= int(b.top) || w.top >= int(b.bottom) {
				continue
			}
			w.left -= int(b.left)
			w.right -= int(b.left)
			w.top -= int(b.top)
			w.bottom -= int(b.top)
			result = append(result, w)
		}
	}
	addVisible(all)
	if includeIcons {
		addVisible(icons)
	}
	work := d.info.work
	return append(result, windowBounds{0, rectangle{int(work.left - b.left),
		int(work.bottom - b.top), int(work.right - b.left), int(work.bottom-b.top) + 1}})
}

func (d *display) foregroundFullscreen(foreground uintptr, bounds winRect) bool {
	if foreground == 0 || foreground == app.window || win(isIconic, foreground) != 0 {
		return false
	}
	b := d.info.bounds
	if bounds.left > b.left+1 || bounds.top > b.top+1 ||
		bounds.right < b.right-1 || bounds.bottom < b.bottom-1 {
		return false
	}
	return !isShellWindow(classOf(foreground)) && win(getWindowLong, foreground, signed(-16))&0x00C00000 == 0
}

func isShellWindow(class string) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Windows.UI.Core.CoreWindow", overlayClass:
		return true
	default:
		return false
	}
}

var detectedWindows []windowBounds
var windowEnumerator = callback(collectWindow)

func collectWindow(window, _ uintptr) uintptr {
	if win(isWindowVisible, window) == 0 || win(isIconic, window) != 0 ||
		win(getWindowLong, window, signed(-20))&0x08000000 != 0 || isShellWindow(classOf(window)) {
		return 1
	}
	var cloaked uint32
	win(dwmAttribute, window, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
	if cloaked != 0 {
		return 1
	}
	var b winRect
	if win(dwmAttribute, window, 9, uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b)) != 0 &&
		win(getWindowRect, window, uintptr(unsafe.Pointer(&b))) == 0 {
		return 1
	}
	if b.right-b.left >= 80 && b.bottom-b.top >= 35 {
		detectedWindows = append(detectedWindows,
			windowBounds{window, rectangle{int(b.left), int(b.top), int(b.right), int(b.bottom)}})
	}
	if len(detectedWindows) < 80 {
		return 1
	}
	return 0
}
