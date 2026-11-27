package main

import (
	"math"
	"time"
	"unsafe"
)

const (
	snowballHotkey = 1
	sweepHotkey    = 2
	knockHotkey    = 3
)

func (a *desktopApp) registerWeatherKeys() {
	for i, key := range [...]uintptr{'S', 'D', 'X'} {
		// MOD_CONTROL | MOD_ALT | MOD_NOREPEAT
		if win(registerHotKey, a.window, uintptr(i+1), 0x4003, key) == 0 {
			a.hotkeyUnavailable = true
		}
	}
}

func (a *desktopApp) weatherHelp() {
	label := "Ctrl+Alt+S to scoop or place. Hold Ctrl+Alt+D and move to sweep."
	if a.hotkeyUnavailable {
		label = "A weather shortcut is in use. Close the conflicting app and restart."
	}
	win(windowText, a.controls[weatherHelpID], uintptr(unsafe.Pointer(wide(label))))
}

func (a *desktopApp) cursorDisplay() (*display, point, bool) {
	var cursor winPoint
	if win(getCursorPos, uintptr(unsafe.Pointer(&cursor))) == 0 {
		return nil, point{}, false
	}
	for _, d := range a.displays {
		b := d.info.bounds
		if cursor.x >= b.left && cursor.x < b.right && cursor.y >= b.top && cursor.y < b.bottom {
			local := point{float64(cursor.x - b.left), float64(cursor.y - b.top)}
			available := !d.foregroundFullscreen(a.foreground, a.foregroundBounds)
			return d, local, available
		}
	}
	return nil, point{}, false
}

func (a *desktopApp) weatherKey(id uintptr) {
	if a.paused {
		return
	}
	d, p, available := a.cursorDisplay()
	if id == knockHotkey && a.carryingSnow {
		a.carryingSnow = false
		return
	}
	if !available || !d.visible {
		// A carried snowball can be placed on a display with no local weather.
		if !available || id != snowballHotkey || !a.carryingSnow {
			return
		}
	}
	switch id {
	case snowballHotkey:
		if a.carryingSnow {
			d.render.placeBall(p)
			a.carryingSnow = false
		} else {
			a.carryingSnow = d.render.scoopSnow(p)
		}
	case sweepHotkey:
		a.sweeping = true
		a.sweepDisplay, a.sweepPoint = d, p
		a.lastSweep = time.Now()
		d.render.sweep(p, 1)
	case knockHotkey:
		d.render.knockSnow(p)
	}
}

func (a *desktopApp) updateWeatherPointer(now time.Time, animated bool) {
	follow := a.prefs.FollowCursor && animated
	var d *display
	var p point
	var available bool
	if follow || a.carryingSnow || a.sweeping {
		d, p, available = a.cursorDisplay()
	}
	for _, screen := range a.displays {
		screen.render.winter.carrying = available && screen == d && a.carryingSnow
		if screen.render.winter.carrying {
			screen.render.winter.cursor = p
		}
		if follow && available && screen == d {
			screen.cursorWind.sample(p, now, screen.render.scale)
		} else {
			screen.cursorWind = cursorWind{}
		}
		screen.render.cursor = screen.cursorWind.drift()
	}
	if !a.sweeping {
		return
	}
	const pressed = 0x8000
	if win(getAsyncKeyState, 0x11)&pressed == 0 || win(getAsyncKeyState, 0x12)&pressed == 0 ||
		win(getAsyncKeyState, 'D')&pressed == 0 {
		a.sweeping = false
		a.sweepDisplay = nil
		return
	}
	if !available || !d.visible {
		a.sweepDisplay = nil
		return
	}
	if d != a.sweepDisplay {
		a.sweepDisplay, a.sweepPoint, a.lastSweep = d, p, now
		d.render.sweep(p, 1)
		return
	}
	distance := math.Hypot(p.x-a.sweepPoint.x, p.y-a.sweepPoint.y)
	if distance < 3 {
		return
	}
	dx := p.x - a.sweepPoint.x
	speed := math.Copysign(distance/max(.025, now.Sub(a.lastSweep).Seconds()), dx)
	steps := min(12, int(math.Ceil(distance/(13*d.render.scale))))
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		d.render.sweep(point{a.sweepPoint.x + dx*t, a.sweepPoint.y + (p.y-a.sweepPoint.y)*t}, speed)
	}
	a.sweepPoint, a.lastSweep = p, now
}

func (a *desktopApp) sendWeatherPlow() {
	if a.paused {
		return
	}
	d, _, available := a.cursorDisplay()
	if available {
		// The desktop ledge is also available during clear weather.
		if d.render.shelves[0] == nil {
			d.render.updateShelves(d.windows(nil, nil, false))
		}
		d.render.sendPlow()
	}
}
