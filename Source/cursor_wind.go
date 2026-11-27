package main

import (
	"math"
	"time"
)

type cursorWind struct {
	last   point
	at     time.Time
	motion point
}

func (w *cursorWind) sample(position point, now time.Time, scale float64) {
	dt := now.Sub(w.at).Seconds()
	if w.at.IsZero() || dt > .25 || dt <= 0 {
		*w = cursorWind{last: position, at: now}
		return
	}
	dx, dy := position.x-w.last.x, position.y-w.last.y
	w.last, w.at = position, now
	// Limit sudden jumps and let the gust coast briefly after the cursor stops.
	distance := math.Hypot(dx, dy)
	rate := 1 / math.Max(dt*460*scale, distance)
	response := .075
	if dx == 0 && dy == 0 {
		response = .25
	}
	blend := 1 - math.Exp(-dt/response)
	w.motion.x += (dx*rate - w.motion.x) * blend
	w.motion.y += (dy*rate - w.motion.y) * blend
}

type cursorDrift struct {
	x, y, weight float64
}

func (w cursorWind) drift() cursorDrift {
	strength := math.Hypot(w.motion.x, w.motion.y)
	if strength < .015 {
		return cursorDrift{}
	}
	return cursorDrift{w.motion.x / strength, w.motion.y / strength, .96 * strength}
}

func (d cursorDrift) steer(vx, vy float64) (float64, float64) {
	if d.weight == 0 {
		return vx, vy
	}
	speed := math.Hypot(vx, vy)
	return vx*(1-d.weight) + d.x*speed*d.weight,
		vy*(1-d.weight) + d.y*speed*d.weight
}
