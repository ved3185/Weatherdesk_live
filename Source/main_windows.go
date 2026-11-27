package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	settingsClass = "Weatherdesk.Settings.1"
	overlayClass  = "Weatherdesk.Overlay.1"
	trayMessage   = 0x8001
	updateMessage = 0x8002
	openMessage   = 0x8003
	rescanMessage = 0x8004

	cityID         = 101
	searchID       = 102
	placesID       = 103
	applyID        = 104
	previewID      = 105
	pauseID        = 106
	leavesID       = 107
	lightningID    = 108
	refreshID      = 109
	exitID         = 110
	settingsID     = 111
	iciclesID      = 112
	anticsID       = 113
	iconsID        = 114
	autoPlowID     = 115
	plowID         = 116
	followCursorID = 117
)

type preferences struct {
	Place        place `json:"place"`
	Leaves       bool  `json:"autumn_leaves"`
	Lightning    bool  `json:"lightning"`
	Icicles      bool  `json:"icicles"`
	Antics       bool  `json:"snowman_antics"`
	Icons        bool  `json:"desktop_icon_piles"`
	AutoPlow     bool  `json:"automatic_plow"`
	FollowCursor bool  `json:"follow_cursor"`
}

type uiResult struct {
	search  bool
	token   uint64
	places  []place
	weather conditions
	err     error
}

type desktopApp struct {
	prefs                                               preferences
	configPath                                          string
	window, icon, taskbarCreated                        uintptr
	controls                                            map[int]uintptr
	fonts                                               []uintptr
	displays                                            []*display
	results                                             chan uiResult
	matches                                             []place
	searchToken, weatherToken                           uint64
	searchCancel, weatherCancel                         context.CancelFunc
	fetching, paused, weatherGood, feedFailed           bool
	snapshot                                            conditions
	preview                                             int
	previewEnds                                         time.Time
	lastFrame, lastWindows, lastForeground, lastWeather time.Time
	foreground                                          uintptr
	foregroundBounds                                    winRect
	sceneLabel, previousStatus                          string
	carryingSnow, sweeping, hotkeyUnavailable           bool
	sweepDisplay                                        *display
	sweepPoint                                          point
	lastSweep, lastIcons                                time.Time
	iconResults                                         chan []windowBounds
	iconsPending                                        bool
	desktopIcons                                        []windowBounds
}

var (
	module           uintptr
	app              *desktopApp
	monitors         []*display
	settingsCallback = callback(settingsProc)
	overlayCallback  = callback(overlayProc)
	monitorCallback  = callback(collectMonitor)
)

func callback(fn any) uintptr { return syscall.NewCallback(fn) }

func main() {
	runtime.LockOSThread()
	module = win(instanceModule, 0)
	if setDpiContext.Find() == nil {
		win(setDpiContext, signed(-4))
	}
	mutex, _, lastError := createMutex.Call(0, 0, uintptr(unsafe.Pointer(wide("Local\\Weatherdesk.DesktopOverlay.1"))))
	if mutex == 0 {
		failBox("Weatherdesk could not start.")
		return
	}
	defer win(closeHandle, mutex)
	if lastError == syscall.Errno(183) {
		if window := win(findWindow, uintptr(unsafe.Pointer(wide(settingsClass))), 0); window != 0 {
			win(postMessage, window, openMessage, 0, 0)
		}
		return
	}
	app = &desktopApp{controls: make(map[int]uintptr), results: make(chan uiResult, 24), preview: -1}
	if err := app.launch(); err != nil {
		failBox(err.Error())
		return
	}
	defer app.cleanup()

	var message winMsg
	for {
		result := int32(win(getMessage, uintptr(unsafe.Pointer(&message)), 0, 0, 0))
		if result <= 0 {
			break
		}
		if message.window == app.controls[cityID] && message.message == 0x0100 && message.wParam == 13 {
			app.search()
			continue
		}
		if win(isWindowVisible, app.window) != 0 && win(isDialogMessage, app.window, uintptr(unsafe.Pointer(&message))) != 0 {
			continue
		}
		win(translateMsg, uintptr(unsafe.Pointer(&message)))
		win(dispatchMsg, uintptr(unsafe.Pointer(&message)))
	}
}

func (a *desktopApp) launch() error {
	a.prefs = preferences{Leaves: true, Lightning: true, Icicles: true, Antics: true, Icons: true, AutoPlow: true, FollowCursor: true}
	if dir, err := os.UserConfigDir(); err == nil {
		a.configPath = filepath.Join(dir, "Weatherdesk", "preferences.json")
		if data, err := os.ReadFile(a.configPath); err == nil {
			var loaded preferences = a.prefs
			if json.Unmarshal(data, &loaded) == nil {
				a.prefs = loaded
			}
		}
	}
	a.icon = win(loadIcon, module, 2)
	if a.icon == 0 {
		a.icon = win(loadIcon, 0, 32512)
	}
	if err := register(settingsClass, settingsCallback, 16, a.icon); err != nil {
		return err
	}
	if err := register(overlayClass, overlayCallback, 0, 0); err != nil {
		return err
	}
	a.taskbarCreated = win(registerMessage, uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	a.window = win(createWindow, 0x00010000, uintptr(unsafe.Pointer(wide(settingsClass))), uintptr(unsafe.Pointer(wide("Weatherdesk"))),
		0x00CA0000, signed(-2147483648), signed(-2147483648), 560, 470, 0, 0, module, 0)
	if a.window == 0 {
		return fmt.Errorf("Weatherdesk could not open its settings")
	}
	a.initControls()
	a.iconResults = make(chan []windowBounds, 1)
	a.registerWeatherKeys()
	a.weatherHelp()
	a.addTray()
	a.rescanDisplays()
	a.status()
	a.showSettings()
	if a.prefs.Place.Name != "" {
		a.refresh()
	}
	if win(setTimer, a.window, 1, 33, 0) == 0 {
		a.cleanup()
		return fmt.Errorf("Weatherdesk could not start the animation timer")
	}
	return nil
}

func (a *desktopApp) save() {
	if a.configPath == "" {
		return
	}
	data, err := json.MarshalIndent(a.prefs, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.configPath), 0700)
	}
	if err == nil {
		err = os.WriteFile(a.configPath+".tmp", data, 0600)
	}
	if err == nil {
		err = os.Rename(a.configPath+".tmp", a.configPath)
	}
	if err != nil {
		win(messageBox, a.window, uintptr(unsafe.Pointer(wide("Settings are active, but could not be saved for the next launch."))), uintptr(unsafe.Pointer(wide("Weatherdesk"))), 0x30)
	}
}

func (a *desktopApp) cleanup() {
	if a.weatherCancel != nil {
		a.weatherCancel()
	}
	if a.searchCancel != nil {
		a.searchCancel()
	}
	win(killTimer, a.window, 1)
	for _, id := range [...]uintptr{snowballHotkey, sweepHotkey, knockHotkey} {
		win(unregisterHotKey, a.window, id)
	}
	a.tray(2)
	for _, display := range a.displays {
		display.close()
	}
	for _, font := range a.fonts {
		win(deleteObject, font)
	}
}

func (a *desktopApp) showSettings() {
	win(showWindow, a.window, 9)
	win(setForeground, a.window)
}

func collectMonitor(id, _, _, _ uintptr) uintptr {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if win(getMonitorInfo, id, uintptr(unsafe.Pointer(&info))) != 0 {
		monitors = append(monitors, &display{info: info, id: id})
	}
	return 1
}

func (a *desktopApp) rescanDisplays() {
	for _, display := range a.displays {
		display.close()
	}
	a.displays = nil
	a.sweepDisplay = nil
	monitors = nil
	win(enumMonitors, 0, 0, monitorCallback, 0)
	for _, display := range monitors {
		if err := display.open(); err != nil {
			display.close()
			continue
		}
		a.displays = append(a.displays, display)
	}
	monitors = nil
	a.lastWindows = time.Time{}
	a.status()
}

func (a *desktopApp) search() {
	term := strings.TrimSpace(textOf(a.controls[cityID]))
	if len([]rune(term)) < 2 {
		a.notice("Type a city name with at least 2 characters.")
		return
	}
	if a.searchCancel != nil {
		a.searchCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.searchCancel = cancel
	a.searchToken++
	token := a.searchToken
	a.clearMatches()
	a.notice("Searching for " + term + "…")
	window := a.window
	go func() {
		places, err := findPlaces(ctx, term)
		if ctx.Err() == nil {
			a.results <- uiResult{search: true, token: token, places: places, err: err}
			win(postMessage, window, updateMessage, 0, 0)
		}
	}()
}

func (a *desktopApp) clearMatches() {
	a.matches = nil
	win(sendMessage, a.controls[placesID], 0x014b, 0, 0)
	win(enableWindow, a.controls[placesID], 0)
	win(enableWindow, a.controls[applyID], 0)
}

func (a *desktopApp) applyPlace() {
	index := int32(win(sendMessage, a.controls[placesID], 0x0147, 0, 0))
	if index < 0 || int(index) >= len(a.matches) {
		return
	}
	a.prefs.Place = a.matches[index]
	a.weatherGood, a.feedFailed = false, false
	win(windowText, a.controls[cityID], uintptr(unsafe.Pointer(wide(a.prefs.Place.Name))))
	a.clearMatches()
	a.setPreview(-1)
	a.refresh()
	a.save()
}

func (a *desktopApp) refresh() {
	if a.prefs.Place.Name == "" {
		a.status()
		return
	}
	if a.weatherCancel != nil {
		a.weatherCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.weatherCancel = cancel
	a.lastWeather = time.Now()
	a.weatherToken++
	token, city, window := a.weatherToken, a.prefs.Place, a.window
	a.fetching = true
	a.status()
	go func() {
		snapshot, err := currentWeather(ctx, city)
		if ctx.Err() == nil {
			a.results <- uiResult{token: token, weather: snapshot, err: err}
			win(postMessage, window, updateMessage, 0, 0)
		}
	}()
}

func (a *desktopApp) acceptResults() {
	for {
		select {
		case result := <-a.results:
			if result.search {
				if result.token != a.searchToken {
					continue
				}
				if result.err != nil {
					a.notice("City search failed. Check your connection and try again.")
					continue
				}
				if len(result.places) == 0 {
					a.notice("No matches found. Try a nearby city.")
					continue
				}
				a.matches = result.places
				for _, location := range a.matches {
					win(sendMessage, a.controls[placesID], 0x0143, 0, uintptr(unsafe.Pointer(wide(location.String()))))
				}
				win(sendMessage, a.controls[placesID], 0x014e, 0, 0)
				win(enableWindow, a.controls[placesID], 1)
				win(enableWindow, a.controls[applyID], 1)
				a.notice("Choose the right city, then click Use this city.")
			} else if result.token == a.weatherToken {
				a.fetching = false
				a.feedFailed = result.err != nil
				if !a.feedFailed && (!a.weatherGood || !result.weather.Reported.Before(a.snapshot.Reported)) {
					a.snapshot, a.weatherGood = result.weather, true
				}
				a.status()
			}
		default:
			return
		}
	}
}

func (a *desktopApp) setPreview(index int) {
	if index < -1 || index >= len(previewScenes) {
		return
	}
	a.preview = index
	if index >= 0 {
		a.previewEnds = time.Now().Add(durationForPreview(previewScenes[index]))
	}
	win(sendMessage, a.controls[previewID], 0x014e, uintptr(index+1), 0)
	a.status()
}

func (a *desktopApp) effect(now time.Time) scene {
	return chooseScene(now, a.previewEnds, a.preview, a.snapshot, a.weatherGood,
		a.prefs.Place, a.prefs.Leaves, a.prefs.Lightning)
}

func (a *desktopApp) tick(now time.Time) {
	if a.preview >= 0 && !now.Before(a.previewEnds) {
		a.setPreview(-1)
	}
	if a.prefs.Place.Name != "" && !a.fetching && weatherRefreshDue(now, a.lastWeather, a.feedFailed) {
		a.refresh()
	}
	s := a.effect(now)
	if s.name != a.sceneLabel {
		a.sceneLabel = s.name
		a.status()
	}
	if a.paused {
		return
	}
	dt := now.Sub(a.lastFrame)
	a.lastFrame = now

	if now.Sub(a.lastForeground) >= 190*time.Millisecond {
		a.lastForeground = now
		a.foreground = win(getForeground)
		a.foregroundBounds = winRect{}
		if a.foreground != 0 {
			win(getWindowRect, a.foreground, uintptr(unsafe.Pointer(&a.foregroundBounds)))
		}
	}
	surfaceWeather := s.snow+s.leaves > 0 || a.hasSettledMaterial()
	if a.prefs.Icons && surfaceWeather {
		a.refreshDesktopIcons(now)
	}
	if now.Sub(a.lastWindows) >= 115*time.Millisecond && surfaceWeather {
		a.lastWindows = now
		detectedWindows = detectedWindows[:0]
		win(enumWindows, windowEnumerator, 0)
		for _, d := range a.displays {
			windows := d.windows(detectedWindows, a.desktopIcons, a.prefs.Icons)
			d.render.updateShelves(windows)
		}
	}
	a.updateWeatherPointer(now, s.animated())
	for _, d := range a.displays {
		d.render.winter.icicles = a.prefs.Icicles
		d.render.winter.antics = a.prefs.Antics
		d.render.winter.autoPlow = a.prefs.AutoPlow
		if d.foregroundFullscreen(a.foreground, a.foregroundBounds) {
			d.show(false)
			continue
		}
		w := d.render.winter
		remaining := d.hasSettledMaterial() || len(d.render.looseSnow)+len(d.render.looseLeaves) > 0 ||
			w.carrying || w.plowing || len(w.stacks)+len(w.tosses) > 0
		if !s.animated() && !s.atmosphere.visible() && !remaining {
			d.show(false)
			if d.render.hasParticles() || d.render.stormActive {
				// Discard remnants so they do not reappear when the next condition starts.
				d.render.frame(scene{}, dt)
			}
			continue
		}
		if s.animated() || remaining || !d.visible || d.render.background != s.atmosphere ||
			d.render.hasParticles() || d.render.stormActive {
			d.paint(s, dt)
		}
	}
}

func (d *display) hasSettledMaterial() bool {
	for _, shelf := range d.render.shelfOrder {
		for i, depth := range shelf.depth {
			if depth >= .20 || shelf.leaves[i] > 0 {
				return true
			}
		}
	}
	return false
}

func (a *desktopApp) hasSettledMaterial() bool {
	for _, d := range a.displays {
		if d.hasSettledMaterial() {
			return true
		}
	}
	return false
}
