package analysis

import (
	"math"
	"testing"
)

func near(t *testing.T, name string, got *float64, want, tol float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %g", name, want)
	}
	if math.Abs(*got-want) > tol {
		t.Fatalf("%s = %g, want %g ± %g", name, *got, want, tol)
	}
}

func TestSine(t *testing.T) {
	const n, dt = 400, 12.5e-6 // 5 ms window
	v := make([]float64, n)
	for i := range v {
		v[i] = 0.2 + math.Sin(2*math.Pi*1000*float64(i)*dt+0.3)
	}
	r := Measure(v, dt)
	near(t, "freq", r.Freq, 1000, 5)
	near(t, "period", r.Period, 1e-3, 5e-6)
	vpp, mean, acrms := r.Vpp, r.Mean, r.ACRMS
	near(t, "vpp", &vpp, 2, 0.01)
	near(t, "mean", &mean, 0.2, 0.01)
	near(t, "acrms", &acrms, 1/math.Sqrt2, 0.01)
	near(t, "duty", r.DutyPos, 50, 1)
	sp := FFT(v, dt)
	near(t, "fft peak", sp.PeakHz, 1000, 40)
	near(t, "fft dBV", sp.PeakDBV, 20*math.Log10(1/math.Sqrt2), 1.5)
	if sp.THD == nil || *sp.THD > 3 {
		t.Fatalf("thd of pure sine = %v", sp.THD)
	}
}

func TestSquare(t *testing.T) {
	const n, dt = 400, 10e-6 // 4 ms, 2 kHz -> 8 cycles
	v := make([]float64, n)
	for i := range v {
		ph := math.Mod(2000*float64(i)*dt, 1)
		switch {
		case ph < 0.3:
			v[i] = 3.3
		default:
			v[i] = 0
		}
	}
	r := Measure(v, dt)
	near(t, "freq", r.Freq, 2000, 10)
	near(t, "duty+", r.DutyPos, 30, 2)
	near(t, "duty-", r.DutyNeg, 70, 2)
	near(t, "width+", r.WidthPos, 150e-6, 6e-6)
	top, base := r.Top, r.Base
	near(t, "top", &top, 3.3, 0.06)
	near(t, "base", &base, 0, 0.06)
	sp := FFT(v, dt)
	near(t, "fft peak", sp.PeakHz, 2000, 60)
}

func TestFlat(t *testing.T) {
	v := make([]float64, 100)
	r := Measure(v, 1e-6)
	if r.Freq != nil || r.Vpp != 0 {
		t.Fatalf("flat: %+v", r)
	}
	if Measure(nil, 1) != nil {
		t.Fatal("nil input")
	}
}

func TestSuppressNoise(t *testing.T) {
	v := make([]float64, 400)
	for i := range v {
		v[i] = -0.14 + 0.038*float64((i*7)%3%2) // tiny two-level noise
	}
	r := Measure(v, 1e-6)
	SuppressNoise(r, nil, 0.25)
	if r.Freq != nil || r.DutyPos != nil {
		t.Fatalf("noise not suppressed: %+v", r)
	}
}
