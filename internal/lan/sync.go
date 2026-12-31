package lan

import (
	"math"
	"time"
)

// Retain only recent clock samples. A previous fast network should not
// prevent tracking the new route after switching adapters.
type clockFilter struct {
	samples [16]struct{ offset, rtt float64 }
	count   int
	offset  float64
}

func (c *clockFilter) observe(host, local int64, rtt float64) int64 {
	s := &c.samples[c.count%len(c.samples)]
	s.offset = float64(host-local) - rtt/2
	s.rtt = rtt
	c.count++
	best := *s
	for _, v := range c.samples[:min(c.count, len(c.samples))] {
		if v.rtt < best.rtt {
			best = v
		}
	}
	if c.count == 1 || math.Abs(best.offset-c.offset) > 150 {
		c.offset = best.offset
	} else {
		c.offset += (best.offset - c.offset) * .2
	}
	return int64(math.Round(c.offset))
}

// Follow the output position reported by the mixer, including its
// outstanding samples, rather than treating decoder reads as playback.
func (t *timeline) follow(hostMS int64, position time.Duration) {
	rate := int64(t.rate)
	if position <= 0 {
		return
	}
	heard := position.Microseconds() * rate / 1000000
	if heard > t.decoded {
		return
	}
	origin := hostMS*rate/1000 - heard
	if !t.locked || abs64(origin-t.origin) > rate/6 {
		t.origin = origin
		t.locked = true
	} else {
		t.origin += (origin - t.origin) / 5
	}
}
func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Small drift uses a bounded resampling ratio. A discontinuity, typically
// a suspended device, re-anchors immediately instead of chasing old audio.
func (t *timeline) advance(frames int) int {
	span := int64(frames)
	if t.locked {
		target := t.origin + t.decoded
		diff := target - t.next
		if abs64(diff) > int64(t.rate/6) {
			t.next = target
		} else if abs64(diff) > int64(t.rate/500) {
			limit := max(1, span/100)
			span += max(-limit, min(limit, diff/16))
		}
	}
	t.decoded += int64(frames)
	return int(span)
}
func interpolate(out, in []float32, ch int) {
	if ch <= 0 || len(in) < ch || len(out) == 0 {
		clear(out)
		return
	}
	frames := len(out) / ch
	for i := 0; i < frames; i++ {
		x := float64(i) * float64(len(in)/ch) / float64(frames)
		j := int(x) * ch
		f := float32(x - math.Floor(x))
		for c := 0; c < ch; c++ {
			a, b := in[j+c], in[min(j+ch, len(in)-ch)+c]
			out[i*ch+c] = a + (b-a)*f
		}
	}
}
