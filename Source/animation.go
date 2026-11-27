package main

import (
	"math"
	"math/rand"
	"time"
)

type point struct{ x, y float64 }
type rectangle struct{ left, top, right, bottom int }
type rgb struct{ r, g, b uint8 }

type canvas struct {
	width, height int
	pixels        []uint32
}

func (c canvas) plot(x, y int, color rgb, opacity float64) {
	if uint(x) >= uint(c.width) || uint(y) >= uint(c.height) || opacity <= 0 {
		return
	}
	a := uint32(math.Min(255, opacity*255))
	inv := 255 - a
	i := y*c.width + x
	old := c.pixels[i]
	r := uint32(color.r)*a + ((old>>16)&255)*inv
	g := uint32(color.g)*a + ((old>>8)&255)*inv
	b := uint32(color.b)*a + (old&255)*inv
	alpha := a + ((old>>24)*inv+127)/255
	c.pixels[i] = alpha<<24 | ((r+127)/255)<<16 | ((g+127)/255)<<8 | (b+127)/255
}

func (c canvas) ellipse(x, y, rx, ry, rotation float64, color rgb, opacity float64) {
	sine, cosine := math.Sincos(rotation)
	extent := int(math.Ceil(math.Max(rx, ry) + 1))
	for py := max(0, int(y)-extent); py <= min(c.height-1, int(y)+extent); py++ {
		for px := max(0, int(x)-extent); px <= min(c.width-1, int(x)+extent); px++ {
			dx, dy := float64(px)+.5-x, float64(py)+.5-y
			ox, oy := (dx*cosine+dy*sine)/rx, (dy*cosine-dx*sine)/ry
			distance := ox*ox + oy*oy
			c.plot(px, py, color, opacity*clamp((1.10-distance)*2, 0, 1))
		}
	}
}

func (c canvas) line(start, end point, width float64, color rgb, opacity float64) {
	dx, dy := end.x-start.x, end.y-start.y
	steps := max(1, int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dy)))))
	for i := 0; i <= steps; i++ {
		fraction := float64(i) / float64(steps)
		x, y := start.x+dx*fraction, start.y+dy*fraction
		if width > 1.2 {
			c.ellipse(x, y, width*.5, width*.5, 0, color, opacity*.64)
		} else {
			px, py := math.Floor(x), math.Floor(y)
			fx, fy := x-px, y-py
			c.plot(int(px), int(py), color, opacity*(1-fx)*(1-fy))
			c.plot(int(px)+1, int(py), color, opacity*fx*(1-fy))
			c.plot(int(px), int(py)+1, color, opacity*(1-fx)*fy)
			c.plot(int(px)+1, int(py)+1, color, opacity*fx*fy)
		}
	}
}

type particle struct {
	x, y, size, variation, angle float64
	palette                      int
	vx, vy                       float64
}

type windowBounds struct {
	id uintptr
	rectangle
}

const snowSegment = 12
const desktopIcon = ^uintptr(0)/2 + 1

type shelf struct {
	regularWindow    bool
	bounds           rectangle
	depth            []float64
	leaves           []float64
	exposed          []bool
	lastDX, lastDY   int
	lastMove         float64
	nextShake        float64
	motionX, motionY int
}

type animation struct {
	canvas
	scale                  float64
	ambient                []uint32
	background             atmosphere
	random                 *rand.Rand
	clock                  float64
	snow, rain, leaves     []particle
	hail, gustLines        []particle
	looseSnow, looseLeaves []particle
	winter                 winterPlay
	cursor                 cursorDrift
	shelves                map[uintptr]*shelf
	shelfOrder             []*shelf
	boltPaths              [][]point
	boltAt                 float64
	boltAge                float64
	boltLight              []uint32
	stormActive            bool
}

var snowColors = []rgb{{224, 241, 255}, {248, 252, 255}, {197, 221, 246}}
var leafColors = []rgb{{231, 162, 66}, {209, 101, 43}, {169, 65, 39}, {238, 188, 82}, {192, 126, 50}}

func newAnimation(width, height int, pixels []uint32, seed int64) *animation {
	return &animation{
		canvas:  canvas{width, height, pixels},
		scale:   clamp(float64(height)/920, .75, 2.2),
		random:  rand.New(rand.NewSource(seed)),
		shelves: make(map[uintptr]*shelf),
	}
}

func (a *animation) updateShelves(windows []windowBounds) {
	seen := make(map[uintptr]bool, len(windows))
	a.shelfOrder = a.shelfOrder[:0]
	for i, window := range windows {
		bounds := window.rectangle
		if bounds.top < 4 || bounds.top > a.height || bounds.left >= a.width ||
			bounds.right <= 0 || bounds.right-bounds.left < 12 {
			continue
		}
		seen[window.id] = true
		top := a.shelves[window.id]
		if top == nil {
			top = &shelf{bounds: bounds, regularWindow: window.id != 0 && window.id&desktopIcon == 0}
			a.shelves[window.id] = top
		}
		nextSize := (bounds.right - bounds.left + snowSegment - 1) / snowSegment
		if len(top.depth) != nextSize {
			depth := make([]float64, nextSize)
			copy(depth, top.depth)
			top.depth = depth
			leaves := make([]float64, nextSize)
			copy(leaves, top.leaves)
			top.leaves = leaves
			top.exposed = make([]bool, nextSize)
		}
		dx, dy := bounds.left-top.bounds.left, bounds.top-top.bounds.top
		if window.id != 0 && (dx != 0 || dy != 0) {
			if a.winter.icicles && top.regularWindow {
				a.breakIcicles(top, dx)
			}
			top.motionX += dx
			top.motionY += dy
			shaken := a.clock-top.lastMove < .50 && dx*top.lastDX+dy*top.lastDY < -95
			movedFar := absInt(top.motionX)+absInt(top.motionY) >= 52
			if a.clock >= top.nextShake && (shaken || movedFar || window.id&desktopIcon != 0) {
				a.spillShelf(top, bounds, float64(dx))
				top.nextShake = a.clock + .40
				top.motionX, top.motionY = 0, 0
			}
			if absInt(dx)+absInt(dy) >= 6 {
				top.lastDX, top.lastDY = dx, dy
			}
			top.lastMove = a.clock
		}
		top.bounds = bounds
		for segment := range top.depth {
			x := min(bounds.right-1, bounds.left+segment*snowSegment+snowSegment/2)
			exposed := x >= 0 && x < a.width
			// Windows returned earlier are higher in the z order.
			for _, above := range windows[:i] {
				if x >= above.left && x < above.right && bounds.top >= above.top && bounds.top-9 < above.bottom {
					exposed = false
					break
				}
			}
			top.exposed[segment] = exposed
		}
		a.shelfOrder = append(a.shelfOrder, top)
	}
	for id := range a.shelves {
		if !seen[id] {
			top := a.shelves[id]
			if a.winter.icicles && top.regularWindow {
				a.breakIcicles(top, 0)
			}
			a.spillShelf(top, top.bounds, 0)
			delete(a.shelves, id)
		}
	}
}

func absInt(value int) int {
	return max(value, -value)
}

func (a *animation) shed(x, y, amount, push float64, leaves bool) {
	particles := &a.looseSnow
	if leaves {
		particles = &a.looseLeaves
	}
	for i := 0; i < min(5, int(math.Ceil(amount))); i++ {
		if len(*particles) >= 420 {
			break
		}
		p := a.newParticle(false)
		p.x = x + (a.random.Float64()-.5)*snowSegment
		p.y = y - a.random.Float64()*amount
		p.vx = push + (a.random.Float64()-.5)*140
		p.vy = -25 - a.random.Float64()*85
		*particles = append(*particles, p)
	}
}

func (a *animation) spillShelf(top *shelf, bounds rectangle, dx float64) {
	for i, depth := range top.depth {
		if top.exposed[i] {
			x := float64(bounds.left + i*snowSegment + snowSegment/2)
			y := float64(bounds.top) - 1
			a.shed(x, y, depth, clamp(dx*3, -275, 275), false)
			a.shed(x, y, top.leaves[i], clamp(dx*3, -275, 275), true)
		}
		top.depth[i], top.leaves[i] = 0, 0
	}
}

func (a *animation) settle(p particle, oldY float64) bool {
	return a.landOnShelf(p, oldY, false)
}

func (a *animation) landOnShelf(p particle, oldY float64, leaf bool) bool {
	for _, top := range a.shelfOrder {
		if !(oldY < float64(top.bounds.top) && p.y >= float64(top.bounds.top)) ||
			p.x < float64(top.bounds.left) || p.x >= float64(top.bounds.right) {
			continue
		}
		i := int(p.x-float64(top.bounds.left)) / snowSegment
		if top.exposed[i] {
			if leaf {
				top.leaves[i] = math.Min(top.leaves[i]+1, 3)
			} else {
				top.depth[i] = math.Min(top.depth[i]+(.48+p.size*.25)*a.scale, 14*a.scale)
			}
			return true
		}
	}
	return false
}

func (a *animation) drawShelves(dt float64, s scene) {
	for _, top := range a.shelfOrder {
		for i, depth := range top.depth {
			if s.snow <= 0 {
				top.depth[i] = math.Max(0, depth-dt*.44*a.scale)
			}
			leaves := top.leaves[i]
			if s.leaves <= 0 {
				top.leaves[i] = math.Max(0, leaves-dt*.28)
			}
			if !top.exposed[i] {
				continue
			}
			left := top.bounds.left + i*snowSegment
			y := float64(top.bounds.top)
			for n := 0; n < int(math.Ceil(leaves)); n++ {
				// Use the ledge position to keep resting leaves still between frames.
				x := float64(min(top.bounds.right-3, left+3+(i*3+5*n)%8))
				a.drawLeaf(x, y-2-float64(n)*2, (4.5+float64((i+n)%3))*a.scale,
					float64((i+3*n)%13)*.30-.9, (i*7+n*3)%len(leafColors), clamp(leaves-float64(n), 0, 1))
			}
			if depth < .20 {
				continue
			}
			for x := max(0, left); x < min(left+snowSegment, min(top.bounds.right, a.width)); x++ {
				neighbor := i + 1
				fraction := (float64(x-left)+.5)/snowSegment - .5
				if fraction < 0 {
					neighbor, fraction = i-1, -fraction
				}
				h := depth
				if neighbor >= 0 && neighbor < len(top.depth) {
					h += (top.depth[neighbor] - depth) * fraction
				}
				h *= .92 + .08*math.Sin(float64(x)*.49)
				for n := 0; n < int(math.Ceil(h)); n++ {
					a.plot(x, top.bounds.top-1-n, rgb{231, 243, 255}, .90*clamp(h-float64(n), 0, 1))
				}
			}
		}
	}
}

func (a *animation) drawLoose(s scene, dt float64, particles []particle, leaves bool) []particle {
	remaining := particles[:0]
	for _, p := range particles {
		oldY := p.y
		p.vy += dt * (140 + p.size*28)
		vx, vy := a.cursor.steer(s.windX*85+p.vx, p.vy)
		a.move(&p, dt, vx, vy)
		if p.y < -25 || p.y > float64(a.height+12) || a.landOnShelf(p, oldY, leaves) {
			continue
		}
		if leaves {
			a.drawLeaf(p.x, p.y, (4+p.size*2)*a.scale, p.angle+a.clock*2, p.palette, .9)
		} else {
			a.ellipse(p.x, p.y, p.size*a.scale, p.size*a.scale, 0, snowColors[p.palette%len(snowColors)], .79)
		}
		remaining = append(remaining, p)
	}
	return remaining
}

func (a *animation) newParticle(scatter bool) particle {
	p := particle{x: a.random.Float64() * float64(a.width), y: -20,
		size: .65 + a.random.Float64()*1.9, variation: a.random.Float64(),
		angle: a.random.Float64() * math.Pi * 2, palette: a.random.Intn(15)}
	if scatter {
		p.y = a.random.Float64() * float64(a.height)
	}
	return p
}

func (a *animation) respawn(p *particle, vy float64) {
	*p = a.newParticle(false)
	if vy < 0 {
		p.y = float64(a.height + 18)
	}
}

func (a *animation) populate(particles []particle, opacity, maximum float64) []particle {
	relativeArea := clamp(float64(a.width*a.height)/1_550_000, .35, 2.1)
	count := int(maximum * opacity * relativeArea)
	if len(particles) > count {
		return particles[:count]
	}
	for len(particles) < count {
		particles = append(particles, a.newParticle(true))
	}
	return particles
}

func (a *animation) move(p *particle, dt, vx, vy float64) {
	p.x += dt * vx * a.scale
	p.y += dt * vy * a.scale
	if p.x < -35 {
		p.x += float64(a.width + 70)
	} else if p.x > float64(a.width+35) {
		p.x -= float64(a.width + 70)
	}
}

func (a *animation) drawSnow(s scene, dt float64) {
	count, fallSpeed, flakeSize := 330.0, 28.0, 1.0
	if s.snowGrains {
		count, fallSpeed, flakeSize = 530, 61, .48
	}
	a.snow = a.populate(a.snow, s.snow, count)
	for i := range a.snow {
		p := &a.snow[i]
		oldY := p.y
		vx, vy := a.cursor.steer(84*s.windX+math.Sin(a.clock*(.8+p.variation)+p.angle)*21,
			fallSpeed+p.size*16+s.snow*18)
		a.move(p, dt, vx, vy)
		if a.settle(*p, oldY) || p.y < -25 || p.y > float64(a.height+25) {
			a.respawn(p, vy)
		}
		radius := p.size * a.scale * flakeSize * (1 + .12*s.snow)
		a.ellipse(p.x, p.y, radius, radius, 0, snowColors[p.palette%len(snowColors)], .39+p.variation*.49)
	}
}

func (a *animation) drawRain(s scene, dt float64) {
	count, fallScale := 245.0, 1.0
	if s.storm > 0 {
		count, fallScale = 830, 1.17
	} else if s.drizzle {
		count, fallScale = 360, .53
	}
	a.rain = a.populate(a.rain, s.rain, count)
	for i := range a.rain {
		p := &a.rain[i]
		vx := 40 + s.windX*230 + p.variation*25
		if s.storm > 0 {
			vx += math.Copysign(110+135*math.Sin(a.clock*2.6+p.y*.004), s.windX)
		}
		vx, vy := a.cursor.steer(vx, (435+p.size*150+s.rain*205)*fallScale)
		a.move(p, dt, vx, vy)
		if p.y < -25 || p.y > float64(a.height+25) {
			a.respawn(p, vy)
		}
		duration := (.010 + p.variation*.022) * fallScale
		tip := point{p.x, p.y}
		tail := point{p.x - vx*duration*a.scale, p.y - vy*duration*a.scale}
		middle := point{(tip.x + tail.x) / 2, (tip.y + tail.y) / 2}
		a.line(tail, middle, .7*a.scale, rgb{154, 202, 242}, .14+p.variation*.15+s.storm*.09)
		a.line(middle, tip, 1.05*a.scale, rgb{191, 222, 251}, .27+p.variation*.26+s.storm*.12)
	}
}

func (a *animation) drawHail(s scene, dt float64) {
	a.hail = a.populate(a.hail, s.hail, 205)
	for i := range a.hail {
		p := &a.hail[i]
		vx, vy := a.cursor.steer(30+s.windX*145, 530+p.variation*360)
		a.move(p, dt, vx, vy)
		if p.y < -25 || p.y > float64(a.height+25) {
			a.respawn(p, vy)
		}
		r := (1.1 + p.size*.64) * (1 + s.hail*.48) * a.scale
		a.line(point{p.x - vx*.014*a.scale, p.y - vy*.014*a.scale}, point{p.x, p.y}, 1,
			rgb{142, 192, 228}, .38)
		a.ellipse(p.x, p.y, r, r, 0, rgb{160, 201, 233}, .77)
		a.ellipse(p.x-r*.19, p.y-r*.27, r*.59, r*.55, 0, rgb{245, 254, 255}, .89)
	}
}

func (a *animation) drawGusts(s scene, dt float64) {
	count := 42.0
	if s.storm > 0 {
		count = 82
	}
	a.gustLines = a.populate(a.gustLines, s.gusts, count)
	for i := range a.gustLines {
		p := &a.gustLines[i]
		velocity := (176 + 93*p.variation + 110*s.gusts) * math.Copysign(1, s.windX)
		wave := math.Sin(a.clock*2 + p.angle)
		vx, vy := a.cursor.steer(velocity, wave*19)
		a.move(p, dt, vx, vy)
		if p.y < -25 {
			p.y += float64(a.height + 50)
		} else if p.y > float64(a.height+25) {
			p.y -= float64(a.height + 50)
		}
		length := (27 + 70*p.variation) * a.scale
		speed := math.Hypot(vx, vy)
		if speed < 1 {
			continue
		}
		a.line(point{p.x - vx/speed*length, p.y - vy/speed*length}, point{p.x, p.y}, 1,
			rgb{191, 217, 239}, .13+p.variation*.18)
	}
}

func (a *animation) drawLeaf(x, y, length, angle float64, palette int, opacity float64) {
	color := leafColors[palette%len(leafColors)]
	sine, cosine := math.Sincos(angle)
	width := length * (.20 + .27*math.Abs(math.Sin(angle*.8)))
	// Overlapping lobes and a central vein give each leaf a curled silhouette.
	for side := -1.0; side <= 1; side += 2 {
		a.ellipse(x-cosine*length*.18-sine*width*.56*side, y-sine*length*.18+cosine*width*.56*side,
			length*.61, width*.57, angle+side*.36, color, opacity*.89)
	}
	a.ellipse(x+cosine*length*.26, y+sine*length*.26, length*.71, width*.71, angle, color, opacity)
	a.line(point{x - cosine*length*1.16, y - sine*length*1.16},
		point{x + cosine*length*.82, y + sine*length*.82}, .90, rgb{255, 215, 142}, opacity*.57)
}

func (a *animation) drawLeaves(s scene, dt float64) {
	a.leaves = a.populate(a.leaves, s.leaves, 150)
	for i := range a.leaves {
		p := &a.leaves[i]
		oldY := p.y
		sway := math.Sin(a.clock*(1+p.variation*1.9) + p.angle)
		vx, vy := a.cursor.steer(19+s.windX*118+sway*56, 26+p.size*19+sway*12)
		a.move(p, dt, vx, vy)
		if a.landOnShelf(*p, oldY, true) || p.y < -25 || p.y > float64(a.height+25) {
			a.respawn(p, vy)
		}
		a.drawLeaf(p.x, p.y, (3.1+p.size*2.5)*a.scale,
			p.angle+a.clock*(.9+p.variation), p.palette, .91)
	}
}

func (a *animation) drawAmbient() {
	s := a.background
	if !s.visible() {
		a.ambient = nil
		return
	}
	if a.ambient == nil {
		a.ambient = make([]uint32, a.width*a.height)
	}
	ambient := canvas{a.width, a.height, a.ambient}
	clear(ambient.pixels)
	for y := 0; y < a.height; y++ {
		ny := (float64(y) + .5) / float64(a.height)
		for x := 0; x < a.width; x++ {
			nx := (float64(x) + .5) / float64(a.width)
			if s.sun > 0 && ny < .77 {
				dx, dy := nx-.88, ny+.13
				falloff := clamp(1-math.Sqrt(dx*dx+dy*dy)*1.46, 0, 1)
				rays := .65 + .35*math.Pow(.5+.5*math.Cos(math.Atan2(dy, dx)*28), 4)
				ambient.plot(x, y, rgb{255, 219, 147}, s.sun*.25*falloff*falloff*rays)
			}
			if s.storm > 0 {
				edge := clamp(1-ny*.94, 0, 1)
				bank := .5 + .25*math.Sin(9*nx+ny*8) + .25*math.Cos(17*nx-ny*10)
				ambient.plot(x, y, rgb{9, 16, 32}, s.storm*(.40+.32*edge+.10*edge*bank))
			}
			if s.clouds > 0 && ny < .49 {
				softEdge := clamp(1-ny*2.05, 0, 1)
				ambient.plot(x, y, rgb{75, 97, 134}, .12*s.clouds*softEdge*softEdge)
			}
			if s.night > 0 && ny < .45 {
				dx, dy := (nx-.73)*1.15, ny+.11
				glow := math.Max(0, 1-math.Sqrt(dx*dx+dy*dy)*2)
				ambient.plot(x, y, rgb{111, 155, 236}, s.night*.16*glow*glow)
			}
			if s.mist > 0 && ny > .31 {
				wave := .74 + .26*math.Sin(nx*7+ny*11)
				bank := (ny - .31) / .69
				ambient.plot(x, y, rgb{208, 225, 238}, s.mist*.24*bank*bank*wave)
			}
			if s.frost > 0 {
				edge := math.Min(.65*math.Min(nx, 1-nx), math.Min(ny, 1-ny))
				if edge < .034 {
					lace := .57 + .29*math.Sin(nx*208+ny*172) + .14*math.Cos(nx*457-ny*326)
					veil := 1 - edge/.034
					ambient.plot(x, y, rgb{190, 226, 255}, s.frost*.48*veil*veil*lace)
				}
			}
		}
	}
}

func (a *animation) createBolt() {
	random := a.random.Float64
	width, height := float64(a.width), float64(a.height)
	start := point{(.06 + random()*.88) * width, 0}
	end := point{clamp(start.x+(random()-.5)*width*.55, .03*width, .97*width), (.59 + random()*.44) * height}
	trunk := make([]point, 19)
	for i := range trunk {
		t := float64(i) / float64(len(trunk)-1)
		trunk[i] = point{start.x + (end.x-start.x)*t + (random()-.5)*a.scale*104*math.Sin(math.Pi*t),
			start.y + (end.y-start.y)*t}
	}
	a.boltPaths = [][]point{trunk}
	for i := 0; i < 3; i++ {
		root := trunk[3+i*4]
		fork := []point{root}
		direction := 1.0
		if random() < .5 {
			direction = -1
		}
		for j := 1; j < 7-i; j++ {
			root.x += direction * (19 + random()*56) * a.scale
			root.y += (13 + random()*40) * a.scale
			fork = append(fork, root)
		}
		a.boltPaths = append(a.boltPaths, fork)
	}
}

func (a *animation) drawLightning(s scene, dt float64) {
	if !s.bolt || s.storm == 0 {
		a.stormActive = false
		a.boltPaths = nil
		a.boltLight = nil
		return
	}
	if !a.stormActive {
		a.boltAt = a.clock + .45 + a.random.Float64()*.65
		a.stormActive = true
	}
	if a.clock >= a.boltAt {
		a.createBolt()
		a.boltAge = 0
		a.boltAt = a.clock + 2.1 + a.random.Float64()*2.5 - .50*s.storm
	}
	if len(a.boltPaths) == 0 || a.boltAge >= .70 {
		return
	}
	age := a.boltAge
	a.boltAge += dt
	first := math.Max(0, 1-age/.28)
	second := clamp(1-math.Abs(age-.34)/.16, 0, 1)
	pulse := math.Max(first, .59*second)
	// One broad flash and a softer return stroke, centered on the strike.
	flash := .29 * pulse
	if flash > .025 {
		a.lightUp(a.boltPaths[0][0].x, flash)
	}
	opacity := clamp(.20+pulse+.49*(1-age/.70), 0, 1)
	for i, path := range a.boltPaths {
		width := (4.2 - .78*float64(i)) * a.scale
		for j := 1; j < len(path); j++ {
			a.line(path[j-1], path[j], width*4.5, rgb{93, 117, 255}, opacity*.18)
			a.line(path[j-1], path[j], width*1.9, rgb{151, 180, 255}, opacity*.47)
			a.line(path[j-1], path[j], width, rgb{246, 250, 255}, opacity)
		}
	}
}

func (a *animation) lightUp(x, strength float64) {
	if len(a.boltLight) != a.width {
		a.boltLight = make([]uint32, a.width)
	}
	for col := range a.boltLight {
		distance := math.Abs(float64(col)-x) / float64(a.width)
		a.boltLight[col] = uint32(255 * strength * (.24 + .76*clamp(1-distance*1.45, 0, 1)))
	}
	for y := 0; y < a.height; y++ {
		height := uint32(255 - 110*y/a.height)
		row := a.pixels[y*a.width : (y+1)*a.width]
		for col, old := range row {
			alpha := a.boltLight[col] * height / 255
			inv := 255 - alpha
			r := (205*alpha + ((old>>16)&255)*inv + 127) / 255
			g := (224*alpha + ((old>>8)&255)*inv + 127) / 255
			b := (255*alpha + (old&255)*inv + 127) / 255
			outAlpha := alpha + ((old>>24)*inv+127)/255
			row[col] = outAlpha<<24 | r<<16 | g<<8 | b
		}
	}
}

func (a *animation) frame(s scene, elapsed time.Duration) {
	dt := clamp(elapsed.Seconds(), .001, .075)
	a.clock += dt
	ambient := s.atmosphere
	if a.background != ambient {
		a.background = ambient
		a.drawAmbient()
	}
	if a.ambient == nil {
		clear(a.pixels)
	} else {
		copy(a.pixels, a.ambient)
	}
	a.drawShelves(dt, s)
	a.drawSnow(s, dt)
	a.drawRain(s, dt)
	a.drawHail(s, dt)
	a.drawGusts(s, dt)
	a.drawLeaves(s, dt)
	a.looseSnow = a.drawLoose(s, dt, a.looseSnow, false)
	a.looseLeaves = a.drawLoose(s, dt, a.looseLeaves, true)
	a.drawLightning(s, dt)
	a.drawWinter(s)
}

func (a *animation) hasParticles() bool {
	return len(a.snow)+len(a.rain)+len(a.hail)+len(a.leaves)+len(a.gustLines)+len(a.looseSnow)+len(a.looseLeaves) > 0
}
