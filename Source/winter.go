package main

import "math"

type snowStack struct {
	base     point
	count    int
	finished float64
	nextToss float64
}

type thrownSnow struct {
	from, to point
	start    float64
}

type winterPlay struct {
	stacks                []snowStack
	tosses                []thrownSnow
	cursor                point
	carrying              bool
	icicles, antics       bool
	autoPlow              bool
	nextVisitor, nextPlow float64
	plowAt, plowX         float64
	plowSnow, plowLeaves  float64
	plowing               bool
}

type shelfHit struct {
	top   *shelf
	index int
}

var ballSizes = [3]float64{16, 12, 9}

func (a *animation) nearestPile(p point, radius float64, snowOnly bool) shelfHit {
	var hit shelfHit
	best := radius * radius
	for _, top := range a.shelfOrder {
		if math.Abs(p.y-float64(top.bounds.top)) > radius+14*a.scale {
			continue
		}
		start := max(0, int(p.x-radius-float64(top.bounds.left))/snowSegment)
		end := min(len(top.depth), 1+int(p.x+radius-float64(top.bounds.left))/snowSegment)
		for i := start; i < end; i++ {
			depth := top.depth[i]
			if !top.exposed[i] || (depth < .35 && (snowOnly || top.leaves[i] <= 0)) {
				continue
			}
			x := float64(min(top.bounds.right-1, top.bounds.left+i*snowSegment+snowSegment/2))
			y := float64(top.bounds.top) - math.Max(2, depth*.60)
			distance := (p.x-x)*(p.x-x) + (p.y-y)*(p.y-y)
			if distance < best {
				hit, best = shelfHit{top, i}, distance
			}
		}
	}
	return hit
}

func (a *animation) scoopSnow(p point) bool {
	if hit := a.nearestPile(p, 31*a.scale, true); hit.top != nil {
		hit.top.depth[hit.index] = math.Max(0, hit.top.depth[hit.index]-3.7*a.scale)
		return true
	}
	for i, flake := range a.snow {
		if math.Hypot(p.x-flake.x, p.y-flake.y) <= 25*a.scale {
			a.snow[i] = a.newParticle(false)
			return true
		}
	}
	for i, flake := range a.looseSnow {
		if math.Hypot(p.x-flake.x, p.y-flake.y) <= 25*a.scale {
			a.looseSnow = append(a.looseSnow[:i], a.looseSnow[i+1:]...)
			return true
		}
	}
	return false
}

func (a *animation) ballCenter(stack snowStack, index int) point {
	// Keep a full stack inside the screen even when it starts near the top.
	rise := [3]float64{0, 23, 40}
	baseY := math.Max(stack.base.y, (rise[stack.count-1]+ballSizes[stack.count-1]+11)*a.scale)
	return point{stack.base.x, baseY - rise[index]*a.scale}
}

func (a *animation) placeBall(p point) {
	chosen := -1
	distance := 43 * a.scale
	for i, stack := range a.winter.stacks {
		if stack.count == 3 {
			continue
		}
		top := a.ballCenter(stack, stack.count-1)
		above := point{top.x, top.y - 18*a.scale}
		candidate := math.Min(math.Hypot(p.x-top.x, p.y-top.y), math.Hypot(p.x-above.x, p.y-above.y))
		if candidate <= distance {
			distance, chosen = candidate, i
		}
	}
	if chosen < 0 {
		if len(a.winter.stacks) >= 48 {
			a.winter.stacks = a.winter.stacks[1:]
		}
		margin := ballSizes[0]*a.scale + 1
		p.x = clamp(p.x, margin, float64(a.width)-margin)
		p.y = clamp(p.y, margin, float64(a.height)-margin)
		a.winter.stacks = append(a.winter.stacks, snowStack{base: p, count: 1})
		return
	}
	stack := &a.winter.stacks[chosen]
	stack.count++
	if stack.count == 3 {
		stack.finished = a.clock
		stack.nextToss = a.clock + 5 + a.random.Float64()*5
	}
}

func (a *animation) knockSnow(p point) {
	for i := len(a.winter.stacks) - 1; i >= 0; i-- {
		stack := &a.winter.stacks[i]
		for n := stack.count - 1; n >= 0; n-- {
			center := a.ballCenter(*stack, n)
			if math.Hypot(p.x-center.x, p.y-center.y) > (ballSizes[n]+6)*a.scale {
				continue
			}
			a.burstStack(*stack, n)
			if n == 0 {
				a.winter.stacks = append(a.winter.stacks[:i], a.winter.stacks[i+1:]...)
			} else {
				stack.count = n
			}
			return
		}
	}
}

func (a *animation) burstStack(stack snowStack, from int) {
	for n := from; n < stack.count; n++ {
		center := a.ballCenter(stack, n)
		a.shed(center.x, center.y, 6, -65, false)
		a.shed(center.x, center.y, 6, 75, false)
	}
}

func (a *animation) sweep(p point, direction float64) {
	hit := a.nearestPile(p, 29*a.scale, false)
	if hit.top == nil {
		return
	}
	top, i := hit.top, hit.index
	step := int(math.Copysign(1, direction))
	for j := 0; j < 3; j++ {
		from := i + j*step
		if from < 0 || from >= len(top.depth) || !top.exposed[from] {
			break
		}
		snow, leaves := top.depth[from], top.leaves[from]
		if snow <= 0 && leaves <= 0 {
			continue
		}
		x := float64(top.bounds.left + from*snowSegment + snowSegment/2)
		y := float64(top.bounds.top) - 4
		next := from + 2*step
		if next >= 0 && next < len(top.depth) && top.exposed[next] && math.Abs(direction) < 400 {
			top.depth[next] = math.Min(top.depth[next]+snow*.60, 17*a.scale)
			top.leaves[next] = math.Min(top.leaves[next]+leaves*.64, 4)
		}
		top.depth[from], top.leaves[from] = 0, 0
		push := math.Copysign(100+math.Min(270, math.Abs(direction)*.5), direction)
		a.shed(x, y, snow*.68, push, false)
		a.shed(x, y, leaves, push, true)
	}
}

func (a *animation) breakIcicles(top *shelf, dx int) {
	b := top.bounds
	if a.clock-top.lastMove < 6 || b.bottom <= b.top+24 || b.bottom >= a.height-4 {
		return
	}
	for i := 2; i < len(top.depth); i += 4 {
		if top.depth[i] >= 1 && top.exposed[i] {
			a.shed(float64(b.left+i*snowSegment), float64(b.bottom+3), 1,
				clamp(float64(dx)*2, -160, 160), false)
		}
	}
}

func (a *animation) drawIcicles(s scene) {
	if !a.winter.icicles || s.snow <= 0 {
		return
	}
	for order, top := range a.shelfOrder {
		b := top.bounds
		still := a.clock - top.lastMove
		if !top.regularWindow || b.bottom <= b.top+24 || b.bottom >= a.height-4 || still < 5 {
			continue
		}
		for i := 2; i < len(top.depth); i += 4 {
			if top.depth[i] < 1 {
				continue
			}
			x := b.left + i*snowSegment
			y := float64(b.bottom)
			length := math.Min((still-5)*2.1, float64(7+(i*7)%19)*a.scale)
			for _, above := range a.shelfOrder[:order] {
				if x >= above.bounds.left && x < above.bounds.right &&
					y+length >= float64(above.bounds.top) && y < float64(above.bounds.bottom) {
					length = 0
					break
				}
			}
			if length < 1 {
				continue
			}
			left := point{float64(x) - 2.1*a.scale, y}
			tip := point{float64(x) + .6*a.scale, y + length}
			a.line(left, tip, 3*a.scale, rgb{142, 191, 226}, .78)
			a.line(point{left.x + 1.7*a.scale, y}, tip, 1, rgb{227, 249, 255}, .90)
		}
	}
}

func (a *animation) drawBall(p point, radius, opacity float64) {
	a.ellipse(p.x+radius*.09, p.y+radius*.13, radius, radius*.94, 0, rgb{30, 60, 90}, .51*opacity)
	a.ellipse(p.x, p.y, radius, radius*.97, 0, rgb{155, 189, 215}, opacity)
	a.ellipse(p.x-radius*.09, p.y-radius*.13, radius*.88, radius*.81, 0, rgb{224, 242, 252}, opacity)
	a.ellipse(p.x-radius*.24, p.y-radius*.31, radius*.49, radius*.28, -.24, rgb{254, 254, 255}, .85*opacity)
}

func (a *animation) drawSnowman(stack snowStack, opacity, melt float64) {
	base, body, head := a.ballCenter(stack, 0), a.ballCenter(stack, 1), a.ballCenter(stack, 2)
	head.y += melt * 4 * a.scale
	head.x += melt * 11 * a.scale
	if melt < .7 {
		wood := rgb{100, 59, 43}
		for _, side := range []float64{-1, 1} {
			wave := 0.0
			if side > 0 && math.Sin(a.clock*.80) > .28 {
				wave = 6 * math.Sin(a.clock*7)
			}
			arm := point{body.x + side*23*a.scale, body.y - (10+wave)*a.scale}
			a.line(body, arm, 2.0*a.scale, wood, opacity)
			a.line(arm, point{arm.x + side*4*a.scale, arm.y - 5*a.scale}, 1.2*a.scale, wood, opacity)
		}
	}
	for i, center := range [3]point{base, body, head} {
		a.drawBall(center, ballSizes[i]*a.scale*(1-.39*melt), opacity)
	}
	ink, teal, gold := rgb{22, 37, 53}, rgb{19, 117, 112}, rgb{245, 174, 79}
	k := a.scale
	if melt < .75 {
		a.line(point{head.x - 8*k, head.y - 7*k}, point{head.x + 8*k, head.y - 7*k}, 3*k, ink, opacity)
		a.line(point{head.x - 4*k, head.y - 10*k}, point{head.x + 4*k, head.y - 10*k}, 5*k, ink, opacity)
		a.ellipse(head.x-3*k, head.y-1*k, 1.15*k, 1.25*k, 0, ink, opacity)
		a.ellipse(head.x+3*k, head.y-1*k, 1.15*k, 1.25*k, 0, ink, opacity)
		a.line(point{head.x, head.y + 2*k}, point{head.x + 6*k, head.y + (3+6*melt)*k}, 2.1*k, gold, opacity)
		a.line(point{body.x - 8*k, body.y - 7*k}, point{body.x + 8*k, body.y - 7*k}, 4*k, teal, opacity)
		a.line(point{body.x + 5*k, body.y - 6*k}, point{body.x + 8*k, body.y + 5*k}, 4*k, teal, opacity)
	}
	for _, y := range []float64{body.y, body.y + 5*k, base.y - 1*k} {
		a.ellipse(body.x, y, 1.45*k, 1.6*k, 0, ink, opacity)
	}
}

func (a *animation) visit(s scene) {
	w := &a.winter
	if !w.antics || s.snow <= 0 {
		w.nextVisitor = 0
		return
	}
	if w.nextVisitor == 0 {
		w.nextVisitor = a.clock + 18 + a.random.Float64()*10
	}
	floor := a.shelves[0]
	if a.clock < w.nextVisitor || floor == nil {
		return
	}
	w.nextVisitor = a.clock + 55 + a.random.Float64()*24
	if len(w.stacks) > 0 {
		return
	}
	p := point{float64(floor.bounds.left+floor.bounds.right)*.5 + (a.random.Float64()-.5)*float64(a.width)*.36,
		float64(floor.bounds.top) - 16*a.scale}
	a.placeBall(p)
	a.placeBall(p)
	a.placeBall(p)
}

func (a *animation) drawTosses() {
	w := &a.winter
	if !w.antics {
		w.tosses = w.tosses[:0]
		return
	}
	active := w.tosses[:0]
	for _, toss := range w.tosses {
		t := (a.clock - toss.start) / .77
		if t >= 1 {
			a.shed(toss.to.x, toss.to.y, 5, 130, false)
			a.shed(toss.to.x, toss.to.y, 5, -140, false)
			continue
		}
		p := point{toss.from.x + (toss.to.x-toss.from.x)*t,
			toss.from.y + (toss.to.y-toss.from.y)*t - math.Sin(t*math.Pi)*54*a.scale}
		a.drawBall(p, 4.6*a.scale, .98)
		active = append(active, toss)
	}
	w.tosses = active
}

func (a *animation) sendPlow() bool {
	if a.shelves[0] == nil {
		return false
	}
	w := &a.winter
	w.plowAt, w.plowX, w.plowing = a.clock, float64(a.shelves[0].bounds.left)-44*a.scale, true
	w.plowSnow, w.plowLeaves = 0, 0
	w.nextPlow = a.clock + 55
	return true
}

func (a *animation) drawPlow(s scene) {
	w := &a.winter
	floor := a.shelves[0]
	if w.autoPlow && s.snow+s.leaves > 0 {
		if w.nextPlow == 0 {
			w.nextPlow = a.clock + 35
		} else if a.clock >= w.nextPlow && !w.plowing {
			a.sendPlow()
		}
	} else if !w.plowing {
		w.nextPlow = 0
	}
	if !w.plowing || floor == nil {
		return
	}
	x := float64(floor.bounds.left) - 44*a.scale + (a.clock-w.plowAt)*220*a.scale
	y := float64(floor.bounds.top) - 8*a.scale
	if x > float64(floor.bounds.right)+45*a.scale {
		w.plowing = false
		w.plowSnow, w.plowLeaves = 0, 0
		return
	}
	for i, depth := range floor.depth {
		bin := float64(floor.bounds.left + i*snowSegment + snowSegment/2)
		if bin > x+26*a.scale || bin < w.plowX+24*a.scale {
			continue
		}
		w.plowSnow = math.Min(24, w.plowSnow+depth*.14)
		w.plowLeaves = math.Min(11, w.plowLeaves+floor.leaves[i]*.19)
		floor.depth[i], floor.leaves[i] = 0, 0
	}
	stacks := w.stacks[:0]
	for _, stack := range w.stacks {
		if stack.base.x >= w.plowX && stack.base.x <= x+20*a.scale && math.Abs(stack.base.y-y) < 23*a.scale {
			a.burstStack(stack, 0)
			continue
		}
		stacks = append(stacks, stack)
	}
	w.stacks = stacks
	w.plowX = x
	k := a.scale
	if w.plowSnow > .1 {
		pile := math.Min(11, w.plowSnow*.60) * k
		a.ellipse(x+28*k, y+5*k-pile*.7, (7+w.plowSnow*.37)*k, pile, -.16,
			rgb{226, 242, 255}, .91)
	}
	for i := 0; i < int(w.plowLeaves); i++ {
		a.drawLeaf(x+float64(25+(i*7)%17)*k, y+float64(5-i/3*3)*k, 4*k,
			float64((i*7)%12)*.35, i, .93)
	}
	body := rgb{228, 158, 59}
	a.line(point{x - 16*k, y - 3*k}, point{x + 11*k, y - 3*k}, 11*k, body, 1)
	a.line(point{x - 7*k, y - 11*k}, point{x + 6*k, y - 11*k}, 10*k, body, 1)
	a.line(point{x + 1*k, y - 13*k}, point{x + 7*k, y - 13*k}, 5*k, rgb{70, 103, 122}, 1)
	a.line(point{x + 17*k, y - 8*k}, point{x + 24*k, y + 4*k}, 5*k, rgb{194, 214, 224}, 1)
	for _, dx := range []float64{-12, 9} {
		a.ellipse(x+dx*k, y+4*k, 4*k, 4*k, 0, rgb{29, 42, 51}, 1)
	}
	a.ellipse(x-4*k, y-19*k, 2.6*k, 1.8*k, 0, rgb{255, 210, 97}, .72+.27*math.Sin(a.clock*10))
}

func (a *animation) drawWinter(s scene) {
	w := &a.winter
	a.drawIcicles(s)
	a.visit(s)
	a.drawPlow(s)
	active := w.stacks[:0]
	for _, stack := range w.stacks {
		if stack.count < 3 {
			for i := 0; i < stack.count; i++ {
				a.drawBall(a.ballCenter(stack, i), ballSizes[i]*a.scale, 1)
			}
			active = append(active, stack)
			continue
		}
		age := a.clock - stack.finished
		melt := clamp((age-105)/35, 0, 1)
		if melt >= 1 {
			continue
		}
		if w.antics && s.snow > 0 && melt == 0 && a.clock >= stack.nextToss {
			stack.nextToss = a.clock + 11 + a.random.Float64()*9
			body := a.ballCenter(stack, 1)
			target := point{clamp(body.x+(a.random.Float64()-.5)*345*a.scale, 5, float64(a.width-5)),
				clamp(body.y-(30+a.random.Float64()*85)*a.scale, 8, float64(a.height-8))}
			if len(a.shelfOrder) > 0 {
				shelf := a.shelfOrder[a.random.Intn(len(a.shelfOrder))]
				target.x = clamp(float64(shelf.bounds.left)+(float64(shelf.bounds.right-shelf.bounds.left))*(.15+.7*a.random.Float64()), 5, float64(a.width-5))
				target.y = float64(shelf.bounds.top) - 1
			}
			w.tosses = append(w.tosses, thrownSnow{body, target, a.clock})
		}
		a.drawSnowman(stack, 1-melt, melt)
		active = append(active, stack)
	}
	w.stacks = active
	a.drawTosses()
	if w.carrying {
		margin := 8 * a.scale
		p := point{clamp(w.cursor.x+18*a.scale, margin, float64(a.width)-margin),
			clamp(w.cursor.y+16*a.scale, margin, float64(a.height)-margin)}
		a.drawBall(p, margin, 1)
	}
}
