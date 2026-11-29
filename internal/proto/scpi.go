package proto

import (
	"dm40studio/internal/analysis"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Preamble is the reply of WAVeform:PREamble? (opendm40).
type Preamble struct {
	Format int     `json:"format"` // 0 BYTE, 1 WORD
	Type   int     `json:"type"`   // 0 screen, 2 record
	Points int     `json:"points"`
	Count  int     `json:"count"`
	XInc   float64 `json:"xinc"`
	XOrig  float64 `json:"xorig"`
	XRef   float64 `json:"xref"`
	YInc   float64 `json:"yinc"`
	YOrig  float64 `json:"yorig"`
	YRef   float64 `json:"yref"`
}

func ParsePreamble(s string) (*Preamble, error) {
	f := strings.Split(strings.TrimSpace(s), ",")
	if len(f) < 10 {
		return nil, fmt.Errorf("bad preamble %q", s)
	}
	n := make([]float64, 10)
	for i := range n {
		v, err := strconv.ParseFloat(strings.TrimSpace(f[i]), 64)
		if err != nil {
			return nil, fmt.Errorf("bad preamble field %d %q", i, f[i])
		}
		n[i] = v
	}
	return &Preamble{int(n[0]), int(n[1]), int(n[2]), int(n[3]), n[4], n[5], n[6], n[7], n[8], n[9]}, nil
}

// Volts converts a raw waveform block to volts using the preamble.
func (p *Preamble) Volts(block []byte) []float64 {
	var out []float64
	if p.Format == 1 {
		out = make([]float64, len(block)/2)
		for i := range out {
			c := float64(uint16(block[2*i]) | uint16(block[2*i+1])<<8)
			out[i] = (c-p.YRef)*p.YInc + p.YOrig
		}
		return out
	}
	out = make([]float64, len(block))
	for i, b := range block {
		out[i] = (float64(b)-p.YRef)*p.YInc + p.YOrig
	}
	return out
}

func (p *Preamble) Time(i int) float64 { return (float64(i)-p.XRef)*p.XInc + p.XOrig }

// ParseNR3 parses an SCPI number; returns nil for overload / no value markers.
func ParseNR3(s string) (*float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil, err
	}
	if math.Abs(v) >= 9.89e37 {
		return nil, nil
	}
	return &v, nil
}

// ScopeMeas holds the scope's own automatic measurements.
type ScopeMeas struct {
	Vpp  *float64 `json:"vpp"`
	Vavg *float64 `json:"vavg"`
	Vrms *float64 `json:"vrms"`
	Freq *float64 `json:"freq"`
}

type ScopeSettings struct {
	Timebase   float64 `json:"timebase"` // s/div
	VDiv       float64 `json:"vdiv"`     // V/div
	Coupling   string  `json:"coupling"`
	Offset     float64 `json:"offset"`
	TrigLevel  float64 `json:"trig_level"`
	TrigSlope  string  `json:"trig_slope"`
	TrigSweep  string  `json:"trig_sweep"`
	TrigSource string  `json:"trig_source"`
	SRate      float64 `json:"srate"`
}

type ScopeFrame struct {
	T        float64       `json:"t"`
	Status   string        `json:"status"`
	Preamble *Preamble     `json:"preamble"`
	Volts    []float64     `json:"volts"`
	Settings ScopeSettings `json:"settings"`
	Meas     ScopeMeas     `json:"meas"`
	Seq      uint64        `json:"seq"`
	// host-side analysis of Volts (all automatic measurements + spectrum)
	Analysis *analysis.Result   `json:"analysis,omitempty"`
	Spectrum *analysis.Spectrum `json:"spectrum,omitempty"`
}

type GenSettings struct {
	Function string  `json:"function"`
	Freq     float64 `json:"freq"`
	Vpp      float64 `json:"vpp"`
	Offset   string  `json:"offset"`
	Duty     float64 `json:"duty"`
	Output   bool    `json:"output"`
}
