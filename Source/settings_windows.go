package main

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const (
	headerID      = 160
	statusID      = 161
	detailID      = 162
	noticeID      = 163
	weatherHelpID = 164
)

func (a *desktopApp) initControls() {
	dpi := uintptr(96)
	if getDpi.Find() == nil {
		if current := win(getDpi, a.window); current != 0 {
			dpi = current
		}
	}
	size := func(n int) uintptr { return signed(n * int(dpi) / 96) }
	win(setWindowPos, a.window, 0, 0, 0, size(562), size(574), 0x0016)
	font := func(height, weight int) uintptr {
		value := win(createFont, size(-height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
		a.fonts = append(a.fonts, value)
		return value
	}
	regular, strong, title := font(15, 400), font(15, 600), font(26, 600)
	control := func(kind, label string, id, x, y, width, height int, flags, textFont uintptr) uintptr {
		child := win(createWindow, 0, uintptr(unsafe.Pointer(wide(kind))), uintptr(unsafe.Pointer(wide(label))), 0x50000000|flags,
			size(x), size(y), size(width), size(height), a.window, uintptr(id), module, 0)
		if id != 0 {
			a.controls[id] = child
		}
		win(sendMessage, child, 0x0030, textFont, 1) // WM_SETFONT
		return child
	}
	static := func(label string, id, x, y, width int, textFont uintptr) {
		control("STATIC", label, id, x, y, width, 25, 0x0080, textFont)
	}
	button := func(label string, id, x, y, width int) {
		control("BUTTON", label, id, x, y, width, 31, 0x00010000, regular)
	}

	control("STATIC", "Weatherdesk", headerID, 24, 19, 500, 37, 0x0080, title)
	static("", statusID, 25, 58, 500, strong)
	static("", detailID, 25, 81, 500, regular)

	static("Weather location", 0, 25, 110, 500, strong)
	edit := control("EDIT", a.prefs.Place.Name, cityID, 25, 137, 355, 30, 0x00810080, regular)
	win(sendMessage, edit, 0x00c5, 120, 0)
	button("Search", searchID, 390, 135, 134)
	control("COMBOBOX", "", placesID, 25, 175, 355, 237, 0x00210003, regular)
	button("Use this city", applyID, 390, 172, 134)
	a.clearMatches()
	static("Search by city name, then choose the matching location.", noticeID, 25, 207, 505, regular)

	static("Desktop effects", 0, 25, 240, 500, strong)
	preview := control("COMBOBOX", "", previewID, 25, 267, 355, 245, 0x00210003, regular)
	win(sendMessage, preview, 0x0143, 0, uintptr(unsafe.Pointer(wide("Live weather (automatic)"))))
	for _, s := range previewScenes {
		win(sendMessage, preview, 0x0143, 0, uintptr(unsafe.Pointer(wide("Preview: "+s.name))))
	}
	win(sendMessage, preview, 0x014e, 0, 0)
	button("Pause effects", pauseID, 390, 264, 134)

	check := func(label string, id, x, y int, enabled bool) {
		handle := control("BUTTON", label, id, x, y, 238, 25, 0x00010003, regular)
		if enabled {
			win(sendMessage, handle, 0x00f1, 1, 0)
		}
	}
	check("Seasonal autumn leaves", leavesID, 25, 300, a.prefs.Leaves)
	check("Lightning effects", lightningID, 267, 300, a.prefs.Lightning)
	check("Icicles under windows", iciclesID, 25, 326, a.prefs.Icicles)
	check("Piles on desktop icons", iconsID, 267, 326, a.prefs.Icons)
	check("Snowman visits and snowball tosses", anticsID, 25, 352, a.prefs.Antics)
	check("Automatic taskbar plow", autoPlowID, 267, 352, a.prefs.AutoPlow)
	check("Weather follows cursor", followCursorID, 25, 378, a.prefs.FollowCursor)
	static("", weatherHelpID, 25, 412, 515, regular)
	static("Ctrl+Alt+X cancels a carried ball or knocks a snowman apart.", 0, 25, 434, 515, regular)
	button("Refresh weather", refreshID, 25, 465, 150)
	button("Send plow", plowID, 184, 465, 133)
	button("Exit app", exitID, 390, 465, 134)
	static("Weather data by Open-Meteo. Closing this window keeps the effects running.", 0, 25, 504, 515, regular)
}

func (a *desktopApp) notice(message string) {
	win(windowText, a.controls[noticeID], uintptr(unsafe.Pointer(wide(message))))
}

func previewDurationLabel(s scene) string {
	if durationForPreview(s) > previewDuration {
		return "3 minutes"
	}
	return "45 seconds"
}

func (a *desktopApp) status() {
	if a.window == 0 {
		return
	}
	now := time.Now()
	location := a.prefs.Place.String()
	title, detail := "Choose your city", "You can preview an effect before setting your location."
	switch {
	case len(a.displays) == 0:
		title, detail = "Display overlay unavailable", "Try reopening Weatherdesk after changing your display settings."
	case a.preview >= 0:
		title = "Preview · " + previewScenes[a.preview].name
		detail = fmt.Sprintf("Returns to live weather after %s.", previewDurationLabel(previewScenes[a.preview]))
	case a.prefs.Place.Name == "":
	case a.fetching && (!a.weatherGood || now.Sub(a.snapshot.Reported) >= maxWeatherAge):
		title, detail = location, "Retrieving current weather…"
	case !a.weatherGood || now.Sub(a.snapshot.Reported) >= maxWeatherAge:
		title, detail = location, "Current weather unavailable. Use Refresh weather to retry."
	default:
		active := a.effect(now)
		title = fmt.Sprintf("%s  ·  %.0f°C", active.name, a.snapshot.Temperature)
		if active.leaves > 0 {
			title += " + autumn leaves"
		}
		detail = fmt.Sprintf("%s  •  %s local", location, a.snapshot.Reported.Format("3:04 PM"))
		if a.feedFailed {
			detail += "  •  Last available update"
		}
	}
	if a.paused {
		title = "Paused  |  " + title
	}
	status := title + "\n" + detail
	if a.previousStatus != status {
		a.previousStatus = status
		win(windowText, a.controls[statusID], uintptr(unsafe.Pointer(wide(title))))
		win(windowText, a.controls[detailID], uintptr(unsafe.Pointer(wide(detail))))
		a.tray(1)
	}
}

func (a *desktopApp) togglePause() {
	a.paused = !a.paused
	a.sweeping = false
	label := "Pause effects"
	if a.paused {
		label = "Resume effects"
		for _, display := range a.displays {
			display.cursorWind = cursorWind{}
			display.show(false)
		}
	}
	win(windowText, a.controls[pauseID], uintptr(unsafe.Pointer(wide(label))))
	a.status()
}

func (a *desktopApp) tray(action uintptr) uintptr {
	n := trayIcon{window: a.window, id: 1, flags: 7, message: trayMessage, icon: a.icon}
	n.size = uint32(unsafe.Sizeof(n))
	title := "Weatherdesk"
	if a.paused {
		title += " (paused)"
	}
	copy(n.tip[:], syscall.StringToUTF16(title))
	return win(notifyIcon, action, uintptr(unsafe.Pointer(&n)))
}

func (a *desktopApp) addTray() {
	if a.tray(0) == 0 {
		a.notice("The system tray is unavailable. Use the taskbar to open Weatherdesk.")
	}
}

func (a *desktopApp) trayMenu() {
	menu := win(createMenu)
	if menu == 0 {
		return
	}
	defer win(destroyMenu, menu)
	win(appendMenu, menu, 0, settingsID, uintptr(unsafe.Pointer(wide("Open Weatherdesk"))))
	label := "Pause effects"
	if a.paused {
		label = "Resume effects"
	}
	win(appendMenu, menu, 0, pauseID, uintptr(unsafe.Pointer(wide(label))))
	win(appendMenu, menu, 0, refreshID, uintptr(unsafe.Pointer(wide("Refresh weather"))))
	win(appendMenu, menu, 0, plowID, uintptr(unsafe.Pointer(wide("Send plow"))))
	win(appendMenu, menu, 0x800, 0, 0)
	win(appendMenu, menu, 0, exitID, uintptr(unsafe.Pointer(wide("Exit Weatherdesk"))))
	var cursor winPoint
	win(getCursorPos, uintptr(unsafe.Pointer(&cursor)))
	win(setForeground, a.window)
	action := win(trackMenu, menu, 0x0182, signed(int(cursor.x)), signed(int(cursor.y)), 0, a.window, 0)
	win(postMessage, a.window, 0, 0, 0)
	a.command(action, 0)
}

func (a *desktopApp) command(id, notice uintptr) {
	checked := func() bool {
		return win(sendMessage, a.controls[int(id)], 0x00f0, 0, 0) == 1
	}
	switch id {
	case searchID:
		a.search()
	case applyID:
		a.applyPlace()
	case previewID:
		if notice == 1 { // CBN_SELCHANGE
			index := int32(win(sendMessage, a.controls[previewID], 0x0147, 0, 0))
			if index >= 0 {
				a.setPreview(int(index) - 1)
			}
		}
	case pauseID:
		a.togglePause()
	case refreshID:
		a.refresh()
	case leavesID:
		a.prefs.Leaves = checked()
		a.status()
		a.save()
	case lightningID:
		a.prefs.Lightning = checked()
		a.save()
	case iciclesID:
		a.prefs.Icicles = checked()
		a.save()
	case anticsID:
		a.prefs.Antics = checked()
		a.save()
	case iconsID:
		a.prefs.Icons = checked()
		a.save()
	case autoPlowID:
		a.prefs.AutoPlow = checked()
		a.save()
	case followCursorID:
		a.prefs.FollowCursor = checked()
		a.save()
	case plowID:
		a.sendWeatherPlow()
	case exitID:
		win(destroyWindow, a.window)
	case settingsID:
		a.showSettings()
	}
}

func settingsProc(window, message, wParam, lParam uintptr) uintptr {
	if app.window == 0 {
		return win(defWindow, window, message, wParam, lParam)
	}
	switch message {
	case 0x0010: // WM_CLOSE
		if app.tray(1) == 0 {
			win(showWindow, window, 6)
		} else {
			win(showWindow, window, 0)
		}
		return 0
	case 0x0002: // WM_DESTROY
		app.tray(2)
		win(postQuit, 0)
		return 0
	case 0x0111: // WM_COMMAND
		app.command(wParam&0xffff, (wParam>>16)&0xffff)
		return 0
	case 0x0312: // WM_HOTKEY
		app.weatherKey(wParam)
		return 0
	case 0x0113: // WM_TIMER
		app.tick(time.Now())
		return 0
	case 0x0218: // WM_POWERBROADCAST
		if wParam == 0x0012 { // PBT_APMRESUMEAUTOMATIC
			app.lastWeather = time.Time{}
		}
		return 1
	case 0x007E, 0x001A: // Display or work-area settings changed.
		win(postMessage, window, rescanMessage, 0, 0)
	case updateMessage:
		app.acceptResults()
		return 0
	case openMessage:
		app.showSettings()
		return 0
	case rescanMessage:
		app.rescanDisplays()
		return 0
	case trayMessage:
		switch lParam {
		case 0x0202:
			app.showSettings()
		case 0x0205, 0x007b:
			app.trayMenu()
		}
		return 0
	default:
		if message == app.taskbarCreated {
			app.addTray()
		}
	}
	return win(defWindow, window, message, wParam, lParam)
}
