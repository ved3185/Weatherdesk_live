package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	ole32                      = syscall.NewLazyDLL("ole32.dll")
	oleacc                     = syscall.NewLazyDLL("oleacc.dll")
	coInitialize               = ole32.NewProc("CoInitializeEx")
	coUninitialize             = ole32.NewProc("CoUninitialize")
	accessibleObjectFromWindow = oleacc.NewProc("AccessibleObjectFromWindow")
)

func desktopListView() uintptr {
	defView := wide("SHELLDLL_DefView")
	listView := wide("SysListView32")
	shell := win(findWindow, uintptr(unsafe.Pointer(wide("Progman"))), 0)
	for after := uintptr(0); ; {
		if shell != 0 {
			view := win(findWindowEx, shell, 0, uintptr(unsafe.Pointer(defView)), 0)
			if view != 0 {
				list := win(findWindowEx, view, 0, uintptr(unsafe.Pointer(listView)), 0)
				if list != 0 && win(isWindowVisible, list) != 0 {
					return list
				}
			}
		}
		shell = win(findWindowEx, 0, after, uintptr(unsafe.Pointer(wide("WorkerW"))), 0)
		if shell == 0 {
			return 0
		}
		after = shell
	}
}

type accessibleVTable struct {
	reserved      [2]uintptr
	release       uintptr
	beforeCount   [5]uintptr
	getChildCount uintptr
	beforeBounds  [13]uintptr
	getBounds     uintptr
}

type childVariant struct {
	kind, reserved1, reserved2, reserved3 uint16
	child, unused                         uintptr
}

var iidAccessible = syscall.GUID{Data1: 0x618736e0, Data2: 0x3c3d, Data3: 0x11cf,
	Data4: [8]byte{0x81, 0x0c, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}

func desktopIconBounds() []windowBounds {
	list := desktopListView()
	if list == 0 {
		return nil
	}
	var table **accessibleVTable
	// OBJID_CLIENT exposes the shell list view's accessibility children.
	if res := win(accessibleObjectFromWindow, list, signed(-4),
		uintptr(unsafe.Pointer(&iidAccessible)), uintptr(unsafe.Pointer(&table))); res != 0 || table == nil {
		return nil
	}
	self := uintptr(unsafe.Pointer(table))
	defer syscall.SyscallN((*table).release, self)
	var count int32
	if res, _, _ := syscall.SyscallN((*table).getChildCount, self, uintptr(unsafe.Pointer(&count))); res != 0 ||
		count <= 0 {
		return nil
	}
	icons := make([]windowBounds, 0, min(count, 240))
	for i := 1; i <= int(min(count, 240)); i++ {
		var x, y, width, height int32
		// A 24-byte VARIANT is passed indirectly on both Windows targets.
		child := childVariant{kind: 3, child: uintptr(i)} // VT_I4
		res, _, _ := syscall.SyscallN((*table).getBounds, self, uintptr(unsafe.Pointer(&x)),
			uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&width)),
			uintptr(unsafe.Pointer(&height)), uintptr(unsafe.Pointer(&child)))
		if res != 0 || width < 12 || height < 12 || width > 240 || height > 240 {
			continue
		}
		icons = append(icons, windowBounds{desktopIcon | uintptr(i),
			rectangle{int(x), int(y), int(x + width), int(y + height)}})
	}
	return icons
}

func (a *desktopApp) refreshDesktopIcons(now time.Time) {
	select {
	case a.desktopIcons = <-a.iconResults:
		a.iconsPending = false
	default:
	}
	if a.iconsPending || now.Sub(a.lastIcons) < 1350*time.Millisecond {
		return
	}
	a.lastIcons, a.iconsPending = now, true
	result := a.iconResults
	// Accessibility calls can wait on Explorer. Keep them off the animation thread.
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if int32(win(coInitialize, 0, 2)) < 0 {
			result <- nil
			return
		}
		defer win(coUninitialize)
		result <- desktopIconBounds()
	}()
}
