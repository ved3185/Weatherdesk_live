package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestWeatherMapping(t *testing.T) {
	c := conditions{Interval: 900, Day: 1, Wind: 19, Direction: 270, LocalMonth: time.October}
	get := func(code int) scene {
		c.Code = &code
		return weatherScene(c, 43.45, true, true)
	}
	if light, heavy := get(71), get(75); light.snow <= 0 || heavy.snow <= light.snow*3 || heavy.leaves > 0 {
		t.Fatalf("light and heavy snow should visibly differ: %+v vs %+v", light, heavy)
	}
	if light, heavy := get(61), get(65); light.rain <= 0 || heavy.rain <= light.rain*3 {
		t.Fatalf("light and heavy rain should visibly differ: %+v vs %+v", light, heavy)
	}
	c.Snow = .07
	lightSnow := get(73).snow
	c.Snow = 1.15
	if get(73).snow <= lightSnow {
		t.Fatal("snowfall rate must affect density even when the weather code stays the same")
	}
	c.Snow, c.Rain, c.Showers = .20, .31, .45
	if mixed := get(81); mixed.rain == 0 || mixed.snow == 0 || mixed.sun != 0 {
		t.Fatalf("mixed precipitation should show rain and snow: %+v", mixed)
	}
	c.Snow, c.Rain, c.Showers = 0, 0, 0
	if sun := get(0); sun.sun == 0 || sun.leaves == 0 || sun.windX <= 0 {
		t.Fatalf("sunshine, autumn leaves and eastward movement should combine: %+v", sun)
	}
	if storm := get(97); storm.storm == 0 || !storm.bolt || storm.rain < .9 || storm.gusts < 1 || storm.leaves > 0 {
		t.Fatalf("thunderstorms should use the heavy rain and wind visual treatment: %+v", storm)
	}
	c.Day = 0
	if night := get(0); night.sun != 0 {
		t.Fatalf("sunshine should be off overnight: %+v", night)
	}
	c.LocalMonth = time.April
	if weatherScene(c, -31, true, true).leaves == 0 || weatherScene(c, 43, true, true).leaves != 0 {
		t.Fatal("autumn should follow the city hemisphere")
	}
}

func TestLiveWeather(t *testing.T) {
	if os.Getenv("WEATHERDESK_LIVE_TEST") != "1" {
		t.Skip("set WEATHERDESK_LIVE_TEST=1 to exercise the network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 27*time.Second)
	defer cancel()
	matches, err := findPlaces(ctx, "Kitchener")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range matches {
		if p.Region == "Ontario" && p.Country == "Canada" {
			c, err := currentWeather(ctx, p)
			if err != nil {
				t.Fatal(err)
			}
			if c.Reported.IsZero() || c.LocalMonth == 0 || c.Interval <= 0 {
				t.Fatalf("missing current observation metadata: %+v", c)
			}
			t.Logf("%s, %s, %s", p, weatherScene(c, p.Latitude, true, true).name, c.Reported)
			return
		}
	}
	t.Fatalf("city search omitted Kitchener, Ontario: %+v", matches)
}

func TestPreviewsAndLightning(t *testing.T) {
	for _, s := range previewScenes {
		t.Run(s.name, func(t *testing.T) {
			a := newAnimation(600, 340, make([]uint32, 600*340), 19)
			a.frame(s, time.Second/30)
			visible := false
			for _, p := range a.pixels {
				if p == 0 {
					continue
				}
				visible = true
				alpha := p >> 24
				if (p>>16)&255 > alpha || (p>>8)&255 > alpha || p&255 > alpha {
					t.Fatal("layered windows need premultiplied alpha")
				}
			}
			if !visible {
				t.Fatal("preview did not render any visible pixels")
			}
		})
	}
	a := newAnimation(600, 340, make([]uint32, 600*340), 93)
	stormCode := 95
	s := weatherScene(conditions{Code: &stormCode, Showers: 1}, 43, false, true)
	a.frame(s, time.Second/30)
	a.clock = a.boltAt
	a.frame(s, time.Second/30)
	if len(a.boltPaths) != 4 {
		t.Fatal("storm should generate a branched bolt")
	}
	first := a.boltPaths[0][0]
	a.clock = a.boltAt
	a.frame(s, time.Second/30)
	if a.boltPaths[0][0] == first {
		t.Fatal("strikes should start in different places")
	}
	s.bolt = false
	a.frame(s, time.Second/30)
	if a.boltPaths != nil {
		t.Fatal("lightning toggle should clear an ongoing bolt")
	}
}

func TestSnowStaysOnWindowAndFallsWhenShaken(t *testing.T) {
	a := newAnimation(600, 340, make([]uint32, 600*340), 99)
	a.updateShelves([]windowBounds{{18, rectangle{80, 150, 500, 310}}})
	for i := 0; i < 2; i++ {
		if !a.settle(particle{x: 120, y: 151, size: 2}, 147) {
			t.Fatal("flake missed window edge")
		}
	}
	shelf := a.shelves[18]
	a.clock = .20
	a.updateShelves([]windowBounds{{18, rectangle{100, 150, 520, 310}}})
	if shelf.depth[3] <= 0 || len(a.looseSnow) != 0 {
		t.Fatal("snow should move with the window during a simple drag")
	}
	a.clock = .29
	a.updateShelves([]windowBounds{{18, rectangle{79, 150, 499, 310}}})
	if shelf.depth[3] != 0 || len(a.looseSnow) == 0 {
		t.Fatal("shaking the window should knock snow loose")
	}
	a.updateShelves([]windowBounds{{42, rectangle{90, 110, 240, 193}},
		{18, rectangle{79, 150, 499, 310}}})
	if a.settle(particle{x: 120, y: 151, size: 2}, 147) {
		t.Fatal("snow should pass an edge covered by another window")
	}
}

func TestAllReportedWeatherCodes(t *testing.T) {
	// This list is the documented API contract, independent of the render mapping.
	codes := []int{0, 1, 2, 3, 45, 48, 51, 53, 55, 56, 57, 61, 63, 65, 66, 67,
		71, 73, 75, 77, 80, 81, 82, 85, 86, 95, 96, 97, 99}
	for _, code := range codes {
		c := conditions{Code: &code, Day: 1}
		s := weatherScene(c, 43, false, true)
		if s.name == "Current weather" || (!s.animated() && !s.atmosphere.visible()) {
			t.Errorf("weather code %d lacks a distinct description or a visible effect", code)
		}
		if code >= 95 && !s.bolt {
			t.Errorf("weather code %d should animate lightning", code)
		}
		if (code == 96 || code == 99) != (s.hail > 0) {
			t.Errorf("weather code %d incorrectly depicts hail", code)
		}
		if (code == 48 || code == 56 || code == 57 || code == 66 || code == 67) != (s.frost > 0) {
			t.Errorf("weather code %d incorrectly depicts frost", code)
		}
	}
	hailLight, hailHeavy := 96, 99
	weather := func(code *int) scene { return weatherScene(conditions{Code: code}, 43, false, true) }
	if weather(&hailHeavy).hail <= weather(&hailLight).hail {
		t.Fatal("heavy hail needs more pellets than light hail")
	}
}

func TestAutomaticChangesAndPreviewExpiry(t *testing.T) {
	now := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	city := place{Name: "Kitchener", Latitude: 43.4}
	light, heavy, storm, sun := 71, 75, 99, 0
	live := conditions{Day: 1, Code: &light, Reported: now}
	obtain := func(at time.Time, preview int) scene {
		return chooseScene(at, now.Add(previewDuration), preview, live, true, city, false, true)
	}

	flurry := obtain(now, -1)
	live.Code, live.Snow = &heavy, 1.4
	heavyScene := obtain(now.Add(5*time.Minute), -1)
	if flurry.snow == 0 || heavyScene.snow <= 3*flurry.snow {
		t.Fatal("successive live reports should replace a flurry with heavy snow automatically")
	}

	live.Code, live.Snow = &storm, 0
	hail := obtain(now.Add(10*time.Minute), -1)
	if !hail.bolt || hail.hail == 0 || hail.snow != 0 {
		t.Fatal("a hailstorm should replace snowfall as soon as the new report is applied")
	}

	live.Code = &sun
	if preview := obtain(now.Add(20*time.Second), 0); preview.snow == 0 {
		t.Fatal("manual preview should remain visible until it expires")
	}
	if live := obtain(now.Add(previewDuration), 0); live.sun == 0 || live.snow > 0 {
		t.Fatal("expiry should immediately go back to the latest live scene")
	}
	if stale := obtain(now.Add(maxWeatherAge), -1); stale != (scene{}) {
		t.Fatal("expired data should not be displayed as live")
	}
	if weatherRefreshDue(now.Add(4*time.Minute), now, false) ||
		!weatherRefreshDue(now.Add(5*time.Minute), now, false) ||
		!weatherRefreshDue(now.Add(time.Minute), now, true) {
		t.Fatal("automatic refresh and failure retry intervals are incorrect")
	}
}

func TestScoopPlaceStackAndKnockSnow(t *testing.T) {
	a := newAnimation(600, 340, make([]uint32, 600*340), 23)
	a.updateShelves([]windowBounds{{18, rectangle{80, 145, 500, 310}}})
	pickup := point{123, 141}
	if a.scoopSnow(pickup) {
		t.Fatal("scooping empty air produced a ball")
	}
	a.snow = []particle{{x: 120, y: 132}}
	if !a.scoopSnow(pickup) || a.snow[0].y >= 0 {
		t.Fatal("a nearby flake should be available for pickup and leave the scene")
	}
	shelf := a.shelves[18]
	shelf.depth[3] = 12
	anchor := point{375, 197}
	for i := 0; i < 3; i++ {
		if !a.scoopSnow(pickup) {
			t.Fatal("could not scoop another ball from the pile")
		}
		a.placeBall(point{anchor.x + float64(i*2), anchor.y - float64(i*11)})
	}
	stack := a.winter.stacks[0]
	if len(a.winter.stacks) != 1 || stack.count != 3 || shelf.depth[3] >= 12 {
		t.Fatalf("three placed balls should finish one snowman and remove snow: %+v", stack)
	}
	a.frame(scene{}, time.Second/30)
	head := a.ballCenter(stack, 2)
	if a.pixels[int(head.y)*a.width+int(head.x)] == 0 {
		t.Fatal("the snowman should draw in clear weather")
	}
	a.knockSnow(head)
	if a.winter.stacks[0].count != 2 || len(a.looseSnow) == 0 {
		t.Fatal("knocking the head should leave two balls and scatter snow")
	}
	a.placeBall(point{2, 2})
	a.placeBall(point{2, 2})
	a.placeBall(point{2, 2})
	if s := a.winter.stacks[1]; s.count != 3 || a.ballCenter(s, 2).y < ballSizes[2]*a.scale {
		t.Fatal("a stack placed at the screen edge should remain usable and visible")
	}
}

func TestLeafPilesSpillAndSweep(t *testing.T) {
	a := newAnimation(600, 340, make([]uint32, 600*340), 55)
	window := windowBounds{18, rectangle{80, 145, 500, 310}}
	icon := windowBounds{desktopIcon | 1, rectangle{44, 224, 77, 272}}
	floor := windowBounds{0, rectangle{0, 324, 600, 325}}
	a.updateShelves([]windowBounds{window, icon, floor})
	if !a.landOnShelf(particle{x: 122, y: 146}, 142, true) ||
		!a.landOnShelf(particle{x: 57, y: 225}, 219, true) ||
		!a.landOnShelf(particle{x: 400, y: 325}, 319, true) {
		t.Fatal("leaves should land on windows, small icons and the taskbar ledge")
	}
	a.sweep(point{122, 142}, 500)
	if a.shelves[window.id].leaves[3] > 0 || len(a.looseLeaves) == 0 {
		t.Fatal("a fast sweep must scatter leaves out of the pile")
	}
	a.landOnShelf(particle{x: 122, y: 146}, 142, true)
	loose := len(a.looseLeaves)
	a.updateShelves([]windowBounds{floor})
	if len(a.looseLeaves) <= loose {
		t.Fatal("closing a window or hiding icons must release their piles")
	}
	if !a.sendPlow() {
		t.Fatal("the plow should start at the taskbar ledge")
	}
	a.clock += 3
	a.drawPlow(scene{})
	if a.shelves[0].leaves[33] != 0 || a.winter.plowLeaves == 0 {
		t.Fatal("the plow should collect leaves and clear their ledge")
	}
}

func TestStormFlashAndRainRemainIndependent(t *testing.T) {
	a := newAnimation(600, 340, make([]uint32, 600*340), 93)
	code := 95
	s := weatherScene(conditions{Code: &code}, 43, false, true)
	a.frame(s, time.Second/30)
	if a.boltAt-a.clock > 1.2 || len(a.rain) == 0 || len(a.gustLines) == 0 {
		t.Fatal("storm previews should immediately start rain and wind and quickly show a strike")
	}
	before := a.ambient[a.width*a.height-1]
	if before>>24 < 85 {
		t.Fatal("storm tint should darken the bottom of the desktop as well as the top")
	}
	a.clock = a.boltAt
	a.frame(s, time.Second/30)
	if a.pixels[a.width*a.height-1]&255 <= before&255 {
		t.Fatal("the strike should illuminate the storm background")
	}
	s.bolt = false
	a.frame(s, time.Second/30)
	if len(a.boltPaths) != 0 || len(a.rain) == 0 || len(a.gustLines) == 0 {
		t.Fatal("disabling lightning must keep the storm's rain and wind")
	}
}

func TestCursorWindFollowsMovementAndSettles(t *testing.T) {
	var wind cursorWind
	tick := time.Second / 30
	now := time.Unix(10, 0)
	p := point{100, 100}
	wind.sample(p, now, 1)
	if wind.drift().weight != 0 {
		t.Fatal("the first sample must establish a starting point")
	}
	for i := 0; i < 8; i++ {
		now = now.Add(tick)
		p.x -= 19
		p.y -= 13
		wind.sample(p, now, 1)
	}
	if vx, vy := wind.drift().steer(60, 80); vx >= -50 || vy >= -30 {
		t.Fatalf("an up-left gesture should drive particles up-left, got %.1f, %.1f", vx, vy)
	}
	for i := 0; i < 8; i++ {
		now = now.Add(tick)
		p.x += 23
		wind.sample(p, now, 1)
	}
	if vx, _ := wind.drift().steer(-120, 80); vx < 100 {
		t.Fatalf("cursor reversal should overcome the original wind direction, got %.1f", vx)
	}
	for i := 0; i < 40; i++ {
		now = now.Add(tick)
		wind.sample(p, now, 1)
	}
	if vx, vy := wind.drift().steer(60, 80); vx != 60 || vy != 80 {
		t.Fatalf("an idle cursor should restore normal weather, got %.1f, %.1f", vx, vy)
	}
	wind.sample(point{750, 200}, now.Add(time.Second), 1)
	if wind.drift().weight != 0 {
		t.Fatal("a stale sample should not turn a cursor jump into a gust")
	}
}

func TestCursorSteersEveryAirborneWeatherEffect(t *testing.T) {
	s := scene{snow: 1, rain: 1, hail: 1, leaves: 1, gusts: 1, windX: 1.5,
		atmosphere: atmosphere{storm: 1}}
	a := newAnimation(720, 480, make([]uint32, 720*480), 68)
	a.cursor = cursorDrift{x: -.6, y: -.8, weight: .96}
	start := particle{x: 360, y: 240, size: 1}
	a.snow, a.rain, a.hail = []particle{start}, []particle{start}, []particle{start}
	a.leaves, a.gustLines = []particle{start}, []particle{start}
	a.looseSnow, a.looseLeaves = []particle{start}, []particle{start}
	a.frame(s, time.Second/30)
	for _, particles := range [][]particle{a.snow, a.rain, a.hail, a.leaves, a.gustLines, a.looseSnow, a.looseLeaves} {
		if p := particles[0]; p.x >= start.x || p.y >= start.y {
			t.Fatalf("particles must move with the cursor against the storm wind, got (%f,%f)", p.x, p.y)
		}
	}
	a.rain[0] = particle{x: 360, y: -23, size: 1}
	a.frame(s, time.Second/30)
	if p := a.rain[0]; p.y <= float64(a.height) {
		t.Fatalf("rain that exits upward should respawn below the screen, got y=%f", p.y)
	}
	a.cursor = cursorDrift{}
	a.rain[0] = start
	a.frame(s, time.Second/30)
	if p := a.rain[0]; p.x <= start.x || p.y <= start.y {
		t.Fatalf("ordinary rain should still follow the weather wind and fall: (%f,%f)", p.x, p.y)
	}
}
