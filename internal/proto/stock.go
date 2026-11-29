// Package proto implements the DM40 stock binary protocol (also served by opendm40)
// and helpers for the opendm40 SCPI dialect.
//
// Binary frame: flag | dev(LE16) | func | len | data | check
//
//	flag 0xAF host->meter, 0xDF meter->host; check = (256 - sum%256) & 0xFF
package proto

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const (
	FlagTX       = 0xAF
	FlagRX       = 0xDF
	DevBroadcast = 0xFFFF
	DevDM40      = 0x0305 // 773

	FnDiscover = 0x00
	FnNop      = 0x01
	FnVersion  = 0x02
	FnReset    = 0x03 // stock app: "AUTO"; clears REL and HOLD
	FnHold     = 0x04
	FnRel      = 0x05
	FnMode     = 0x06
	FnSetName  = 0x07
	FnGetName  = 0x08
	FnMeasure  = 0x09

	RangeAuto     = 6
	RangeAutoPlus = 7
)

func Checksum(b []byte) byte {
	s := 0
	for _, x := range b {
		s += int(x)
	}
	return byte((256 - s%256) & 0xFF)
}

func BuildFrame(dev uint16, fn byte, data []byte) []byte {
	b := []byte{FlagTX, byte(dev), byte(dev >> 8), fn, byte(len(data))}
	b = append(b, data...)
	return append(b, Checksum(b))
}

type Frame struct {
	Dev  uint16
	Func byte
	Data []byte
}

// ModeByte encodes the SET_MODE payload: group | range<<3 | sub<<6.
func ModeByte(group, rng, sub int) byte {
	return byte(group&7 | (rng&7)<<3 | (sub&3)<<6)
}

// Gear presets: name -> (group, sub-mode)
var Gears = map[string][2]int{
	"vdc": {0, 0}, "vac": {0, 1}, "vacdc": {0, 2},
	"adc": {1, 0}, "aac": {1, 1}, "aacdc": {1, 2},
	"ohm": {2, 0}, "cap": {3, 0}, "diode": {4, 0}, "cont": {4, 1},
	"freq": {5, 0}, "temp": {5, 1},
}

type SubValue struct {
	Value *float64 `json:"value"`
	Unit  string   `json:"unit"`
	Raw   uint16   `json:"raw"`
	Info  byte     `json:"info"`
}

type Reading struct {
	T         float64   `json:"t"` // unix seconds
	Group     int       `json:"gear"`
	Function  string    `json:"function"`
	Coupling  string    `json:"coupling,omitempty"`
	Range     int       `json:"range"`
	RangeAuto bool      `json:"range_auto"`
	Value     *float64  `json:"value"` // display unit; nil = OL
	Unit      string    `json:"unit"`
	Display   string    `json:"display"`
	ValueSI   *float64  `json:"value_si"`
	SIUnit    string    `json:"si_unit,omitempty"`
	Overload  bool      `json:"overload"`
	Hold      bool      `json:"hold"`
	Rel       bool      `json:"rel"`
	Lock      bool      `json:"lock"`
	Battery   int       `json:"battery"`
	Charging  bool      `json:"charging"`
	Sec1      SubValue  `json:"sec1"`
	Sec2      SubValue  `json:"sec2"`
	Raw       string    `json:"raw"`
	Time      time.Time `json:"-"`
}

var units = map[int][]string{
	0: {"mV", "V"}, 1: {"uA", "mA", "A"}, 2: {"Ω", "kΩ", "MΩ"}, 3: {"nF", "uF", "mF"},
}
var unitScale = map[string]float64{
	"mV": 1e-3, "V": 1, "uA": 1e-6, "mA": 1e-3, "A": 1, "Ω": 1, "kΩ": 1e3, "MΩ": 1e6,
	"nF": 1e-9, "uF": 1e-6, "mF": 1e-3, "Hz": 1, "kHz": 1e3, "MHz": 1e6,
}
var siUnit = map[int]string{0: "V", 1: "A", 2: "Ω", 3: "F"}

func unitFor(group, sub, idx int) string {
	if u, ok := units[group]; ok {
		if idx < len(u) {
			return u[idx]
		}
		return "?"
	}
	switch group {
	case 4:
		if sub == 0 {
			return "V"
		}
		return "Ω"
	case 5:
		if sub == 0 {
			if idx < 3 {
				return []string{"Hz", "kHz", "MHz"}[idx]
			}
		} else if idx < 2 {
			return []string{"°C", "°F"}[idx]
		}
	}
	return "?"
}

func decodeValue(raw uint16, info byte) *float64 {
	if raw == 0xFFFF {
		return nil
	}
	v := float64(raw)
	if info&0x80 != 0 { // value was sent minus 0xFFF0
		v += 0xFFF0
	}
	v /= math.Pow10(int(info>>1) & 7)
	if info&1 != 0 {
		v = -v
	}
	return &v
}

// DecodeMeasure decodes the 11-byte payload of a FnMeasure reply.
func DecodeMeasure(d []byte, now time.Time) (*Reading, error) {
	if len(d) < 11 {
		return nil, fmt.Errorf("measure payload too short (%d)", len(d))
	}
	gs, st, i1, i2, im := d[0], d[1], d[2], d[3], d[4]
	le := func(o int) uint16 { return uint16(d[o]) | uint16(d[o+1])<<8 }
	group, rng, sub := int(gs&7), int(gs>>3&7), int(gs>>6&3)
	r := &Reading{
		T: float64(now.UnixNano()) / 1e9, Time: now,
		Group: group, Range: rng, RangeAuto: rng >= RangeAuto,
		Hold: st>>7&1 == 1, Rel: st>>5&1 == 1, Lock: st>>6&1 == 1,
		Battery: int(st & 7), Charging: st>>3&1 == 1,
		Raw: fmt.Sprintf("% x", d[:11]),
	}
	r.Unit = unitFor(group, sub, int(im>>4&3))
	r.Value = decodeValue(le(9), im)
	r.Overload = r.Value == nil
	dec := int(im>>1) & 7
	if r.Value == nil {
		r.Display = "OL " + r.Unit
	} else {
		r.Display = strconv.FormatFloat(*r.Value, 'f', dec, 64) + " " + r.Unit
	}
	if s, ok := unitScale[r.Unit]; ok {
		if su, ok := siUnit[group]; ok {
			r.SIUnit = su
		} else if group == 5 && sub == 0 {
			r.SIUnit = "Hz"
		}
		if r.SIUnit != "" && r.Value != nil {
			v := *r.Value * s
			r.ValueSI = &v
		}
	}
	switch group {
	case 0, 1:
		r.Coupling = []string{"DC", "AC", "AC+DC", "?"}[sub]
	case 2:
		r.Coupling = map[bool]string{true: "在线", false: "离线"}[sub == 1]
	}
	r.Function = map[int]string{0: "电压", 1: "电流", 2: "电阻", 3: "电容"}[group]
	if group == 4 {
		r.Function = map[bool]string{true: "二极管", false: "通断"}[sub == 0]
	} else if group == 5 {
		r.Function = map[bool]string{true: "频率", false: "温度"}[sub == 0]
	}
	r.Sec1 = SubValue{decodeValue(le(5), i1), unitFor(group, sub, int(i1>>4&3)), le(5), i1}
	r.Sec2 = SubValue{decodeValue(le(7), i2), unitFor(group, sub, int(i2>>4&3)), le(7), i2}
	return r, nil
}
