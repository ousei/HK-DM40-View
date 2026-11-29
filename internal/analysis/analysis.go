// Package analysis computes oscilloscope-style automatic measurements and spectra.
package analysis

import (
	"math"
	"sort"
)

// Result holds automatic measurements of one waveform. nil = not measurable.
type Result struct {
	Max       float64  `json:"max"`
	Min       float64  `json:"min"`
	Vpp       float64  `json:"vpp"`
	Top       float64  `json:"top"`
	Base      float64  `json:"base"`
	Amp       float64  `json:"amp"`
	Mean      float64  `json:"mean"`
	RMS       float64  `json:"rms"`
	ACRMS     float64  `json:"ac_rms"`
	Freq      *float64 `json:"freq"`
	Period    *float64 `json:"period"`
	DutyPos   *float64 `json:"duty_pos"` // %
	DutyNeg   *float64 `json:"duty_neg"`
	WidthPos  *float64 `json:"width_pos"` // s
	WidthNeg  *float64 `json:"width_neg"`
	Rise      *float64 `json:"rise"` // 10%-90%, s
	Fall      *float64 `json:"fall"`
	Overshoot *float64 `json:"overshoot"` // %
	Preshoot  *float64 `json:"preshoot"`
	Cycles    int      `json:"cycles"`
}

type Spectrum struct {
	DF      float64   `json:"df"`  // Hz per bin
	DBV     []float64 `json:"dbv"` // bins 0..N/2, dBV (RMS)
	PeakHz  *float64  `json:"peak_hz"`
	PeakDBV *float64  `json:"peak_dbv"`
	THD     *float64  `json:"thd"` // %, harmonics 2..6
}

func p(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func mean(a []float64) float64 {
	if len(a) == 0 {
		return math.NaN()
	}
	s := 0.0
	for _, v := range a {
		s += v
	}
	return s / float64(len(a))
}

// topBase uses a histogram of the upper/lower halves to find the two dominant
// levels (good for pulses); falls back to max/min for sine-like signals.
func topBase(v []float64, mn, mx float64) (float64, float64) {
	if mx-mn < 1e-12 {
		return mx, mn
	}
	const bins = 64
	h := make([]int, bins)
	for _, x := range v {
		i := int((x - mn) / (mx - mn) * (bins - 1))
		h[i]++
	}
	mode := func(a, b int) (int, int) {
		bi, bc := a, -1
		for i := a; i < b; i++ {
			if h[i] > bc {
				bi, bc = i, h[i]
			}
		}
		return bi, bc
	}
	ti, tc := mode(bins/2, bins)
	bi, bc := mode(0, bins/2)
	lvl := func(i int) float64 { return mn + (float64(i)+0.5)/(bins-1)*(mx-mn) }
	top, base := mx, mn
	// a level is "dominant" if it holds >5% of the samples
	if float64(tc) > 0.05*float64(len(v)) {
		top = math.Min(mx, lvl(ti))
	}
	if float64(bc) > 0.05*float64(len(v)) {
		base = math.Max(mn, lvl(bi))
	}
	return top, base
}

// crossing returns the interpolated sample index where v crosses level between i-1 and i.
func crossing(v []float64, i int, level float64) float64 {
	a, b := v[i-1], v[i]
	if b == a {
		return float64(i)
	}
	return float64(i-1) + (level-a)/(b-a)
}

// Measure analyses samples taken every dt seconds.
func Measure(v []float64, dt float64) *Result {
	n := len(v)
	if n < 4 {
		return nil
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	r := &Result{Min: s[0], Max: s[n-1]}
	r.Vpp = r.Max - r.Min
	r.Mean = mean(v)
	sq := 0.0
	for _, x := range v {
		sq += x * x
	}
	r.RMS = math.Sqrt(sq / float64(n))
	r.ACRMS = math.Sqrt(math.Max(0, r.RMS*r.RMS-r.Mean*r.Mean))
	r.Top, r.Base = topBase(v, r.Min, r.Max)
	r.Amp = r.Top - r.Base
	if r.Amp <= 0 || dt <= 0 || r.Vpp < 1e-9 {
		return r
	}
	if r.Max > r.Top {
		r.Overshoot = p((r.Max - r.Top) / r.Amp * 100)
	}
	if r.Min < r.Base {
		r.Preshoot = p((r.Base - r.Min) / r.Amp * 100)
	}

	// edges with hysteresis around the mid level
	mid := (r.Top + r.Base) / 2
	hyst := 0.1 * r.Amp
	var rises, falls []float64
	state := 0 // 1 high, -1 low
	if v[0] > mid {
		state = 1
	} else {
		state = -1
	}
	for i := 1; i < n; i++ {
		if state < 0 && v[i] > mid+hyst {
			j := i
			for j > 1 && v[j-1] > mid {
				j--
			}
			rises = append(rises, crossing(v, max(j, 1), mid))
			state = 1
		} else if state > 0 && v[i] < mid-hyst {
			j := i
			for j > 1 && v[j-1] < mid {
				j--
			}
			falls = append(falls, crossing(v, max(j, 1), mid))
			state = -1
		}
	}
	if len(rises) >= 2 {
		per := (rises[len(rises)-1] - rises[0]) / float64(len(rises)-1) * dt
		r.Period, r.Freq = p(per), p(1/per)
		r.Cycles = len(rises) - 1
		var wp []float64
		for _, a := range rises {
			for _, b := range falls {
				if b > a {
					wp = append(wp, (b-a)*dt)
					break
				}
			}
		}
		if len(wp) > 0 {
			w := mean(wp)
			if w < per {
				r.WidthPos, r.WidthNeg = p(w), p(per-w)
				r.DutyPos, r.DutyNeg = p(w/per*100), p((per-w)/per*100)
			}
		}
	}
	// rise / fall time 10%..90%
	lo, hi := r.Base+0.1*r.Amp, r.Base+0.9*r.Amp
	edgeTime := func(rising bool) *float64 {
		var ts []float64
		i := 1
		for i < n {
			if rising && v[i-1] <= lo && v[i] > lo {
				t0 := crossing(v, i, lo)
				for j := i; j < n; j++ {
					if v[j] < lo {
						break
					}
					if v[j-1] < hi && v[j] >= hi {
						ts = append(ts, (crossing(v, j, hi)-t0)*dt)
						i = j
						break
					}
				}
			} else if !rising && v[i-1] >= hi && v[i] < hi {
				t0 := crossing(v, i, hi)
				for j := i; j < n; j++ {
					if v[j] > hi {
						break
					}
					if v[j-1] > lo && v[j] <= lo {
						ts = append(ts, (crossing(v, j, lo)-t0)*dt)
						i = j
						break
					}
				}
			}
			i++
		}
		if len(ts) == 0 {
			return nil
		}
		return p(mean(ts))
	}
	r.Rise, r.Fall = edgeTime(true), edgeTime(false)
	return r
}

// FFT computes a Hann-windowed amplitude spectrum in dBV (RMS) via a direct DFT.
func FFT(v []float64, dt float64) *Spectrum {
	n := len(v)
	if n < 16 || dt <= 0 {
		return nil
	}
	m := mean(v)
	w := make([]float64, n)
	for i := range v {
		w[i] = (v[i] - m) * 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(n-1)))
	}
	half := n / 2
	amp := make([]float64, half+1)
	for k := 0; k <= half; k++ {
		var re, im float64
		for i, x := range w {
			a := -2 * math.Pi * float64(k*i%n) / float64(n)
			re += x * math.Cos(a)
			im += x * math.Sin(a)
		}
		amp[k] = 2 * math.Hypot(re, im) / (float64(n) * 0.5) / math.Sqrt2 // RMS, Hann gain 0.5
	}
	amp[0] = math.Abs(m)
	sp := &Spectrum{DF: 1 / (float64(n) * dt), DBV: make([]float64, half+1)}
	for k, a := range amp {
		sp.DBV[k] = 20 * math.Log10(math.Max(a, 1e-7))
	}
	pk := 2
	for k := 3; k < half; k++ {
		if amp[k] > amp[pk] {
			pk = k
		}
	}
	if amp[pk] < 1e-6 {
		return sp
	}
	// parabolic interpolation on log magnitude
	d := 0.0
	if pk > 0 && pk < half {
		a, b, c := sp.DBV[pk-1], sp.DBV[pk], sp.DBV[pk+1]
		if den := a - 2*b + c; den != 0 {
			d = 0.5 * (a - c) / den
		}
	}
	f0 := (float64(pk) + d) * sp.DF
	sp.PeakHz, sp.PeakDBV = p(f0), p(sp.DBV[pk])
	// THD from harmonics 2..6 that fit below Nyquist (needs a few cycles on screen)
	if float64(pk) >= 3 {
		h2 := 0.0
		got := 0
		for h := 2; h <= 6; h++ {
			c := int(math.Round(float64(h) * (float64(pk) + d)))
			if c+2 > half {
				break
			}
			best := 0.0
			for k := c - 2; k <= c+2; k++ {
				best = math.Max(best, amp[k])
			}
			h2 += best * best
			got++
		}
		if got > 0 {
			sp.THD = p(math.Sqrt(h2) / amp[pk] * 100)
		}
	}
	return sp
}

// SuppressNoise drops timing/shape results when the signal swing is below minAmp
// (e.g. a fraction of a vertical division): edges in noise give meaningless numbers.
func SuppressNoise(r *Result, sp *Spectrum, minAmp float64) {
	if r == nil || r.Amp >= minAmp {
		return
	}
	r.Freq, r.Period, r.DutyPos, r.DutyNeg, r.WidthPos, r.WidthNeg = nil, nil, nil, nil, nil, nil
	r.Rise, r.Fall, r.Overshoot, r.Preshoot, r.Cycles = nil, nil, nil, nil, 0
	if sp != nil {
		sp.THD = nil
	}
}
