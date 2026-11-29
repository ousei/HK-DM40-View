package proto

import (
	"math"
	"testing"
	"time"
)

func payload(gs, st, info byte, main uint16) []byte {
	return []byte{gs, st, 0, 0, info, 0xFF, 0xFF, 0xFF, 0xFF, byte(main), byte(main >> 8)}
}

func TestFrameMatchesOpendm40Docs(t *testing.T) {
	// opendm40 docs: discovery "AF 05 03 00 00 49", measure "AF 05 03 09 00 40"
	if got := BuildFrame(DevDM40, FnDiscover, nil); string(got) != "\xAF\x05\x03\x00\x00\x49" {
		t.Fatalf("discover % x", got)
	}
	if got := BuildFrame(DevDM40, FnMeasure, nil); string(got) != "\xAF\x05\x03\x09\x00\x40" {
		t.Fatalf("measure % x", got)
	}
}

func TestDecodeDCVolts(t *testing.T) {
	r, err := DecodeMeasure(payload(ModeByte(0, RangeAuto, 0), 0x84, 1<<4|3<<1, 12345), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if r.Display != "12.345 V" || r.Coupling != "DC" || !r.Hold || !r.RangeAuto || r.Battery != 4 {
		t.Fatalf("%+v", r)
	}
	if math.Abs(*r.ValueSI-12.345) > 1e-9 {
		t.Fatal(*r.ValueSI)
	}
}

func TestDecodeNegativeMilliVolt(t *testing.T) {
	r, _ := DecodeMeasure(payload(ModeByte(0, 0, 1), 0, 0<<4|1<<1|1, 1500), time.Now())
	if *r.Value != -150 || r.Unit != "mV" || math.Abs(*r.ValueSI+0.15) > 1e-12 || r.Coupling != "AC" {
		t.Fatalf("%+v", r)
	}
}

func TestDecodeOverloadAndOffset(t *testing.T) {
	r, _ := DecodeMeasure(payload(ModeByte(2, RangeAuto, 0), 0, 1<<4, 0xFFFF), time.Now())
	if !r.Overload || r.Display != "OL kΩ" {
		t.Fatalf("%+v", r)
	}
	r, _ = DecodeMeasure(payload(ModeByte(4, 0, 1), 0, 0x80, 5), time.Now())
	if *r.Value != 0xFFF0+5 {
		t.Fatalf("offset flag: %v", *r.Value)
	}
}

func TestPreambleScaling(t *testing.T) {
	p, err := ParsePreamble("0,0,400,1,+2.500000E-05,-5.000000E-03,0,+1.562500E-02,0,128")
	if err != nil {
		t.Fatal(err)
	}
	v := p.Volts([]byte{128, 192, 64})
	if v[0] != 0 || v[1] != 1 || v[2] != -1 {
		t.Fatal(v)
	}
	if math.Abs(p.Time(200)) > 1e-12 {
		t.Fatal(p.Time(200))
	}
}
