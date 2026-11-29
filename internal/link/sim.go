package link

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Simulated DM40 running opendm40 (target "sim"); useful for UI/CLI/MCP tests.
type sim struct {
	toHost                  *io.PipeReader
	hostW                   *io.PipeWriter
	inR                     *io.PipeReader
	inW                     *io.PipeWriter
	mu                      sync.Mutex
	hold, rel               bool
	mode                    byte
	run                     bool
	tb, vd, off, tl         float64
	coup, slope, sweep, src string
	gfn                     string
	gfreq, gvpp, duty       float64
	gout                    bool
	errq                    []string
	t0                      time.Time
}

func openSim() io.ReadWriteCloser {
	s := &sim{mode: 0x30, run: true, tb: 1e-3, vd: 0.5, coup: "DC", slope: "POS", sweep: "AUTO", src: "CHAN1",
		gfn: "SIN", gfreq: 1000, gvpp: 2, duty: 50, t0: time.Now()}
	s.toHost, s.hostW = io.Pipe()
	s.inR, s.inW = io.Pipe()
	go s.loop()
	return s
}

func (s *sim) Read(p []byte) (int, error)  { return s.toHost.Read(p) }
func (s *sim) Write(p []byte) (int, error) { return s.inW.Write(p) }
func (s *sim) Close() error                { s.inW.Close(); s.hostW.Close(); return nil }

func simFrame(fn byte, data []byte) []byte {
	b := []byte{0xDF, 0x05, 0x03, fn, byte(len(data))}
	b = append(b, data...)
	sum := 0
	for _, x := range b {
		sum += int(x)
	}
	return append(b, byte((256-sum%256)&0xFF))
}

func (s *sim) loop() {
	s.hostW.Write([]byte("\x00BLE03:VER2.1-sim\r\nCBN:DM40A\r\n"))
	r := bufio.NewReader(s.inR)
	for {
		b, err := r.ReadByte()
		if err != nil {
			return
		}
		if b == 0xAF {
			h := make([]byte, 4)
			if _, err := io.ReadFull(r, h); err != nil {
				return
			}
			d := make([]byte, int(h[3])+1)
			if _, err := io.ReadFull(r, d); err != nil {
				return
			}
			time.Sleep(15 * time.Millisecond)
			s.hostW.Write(s.binary(h[2], d[:len(d)-1]))
			continue
		}
		line, _ := r.ReadString('\n')
		line = strings.TrimSpace(string(b) + line)
		if line == "" {
			continue
		}
		time.Sleep(10 * time.Millisecond)
		if out := s.scpi(line); out != nil {
			s.hostW.Write(out)
		}
	}
}

func (s *sim) binary(fn byte, d []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch fn {
	case 0:
		return simFrame(0, []byte{0x05, 0x03, 'A'})
	case 2:
		return simFrame(2, []byte{10, 26, 10})
	case 3:
		s.hold, s.rel = false, false
	case 4:
		s.hold = len(d) > 0 && d[0] != 0
	case 5:
		s.rel = len(d) > 0 && d[0] != 0
	case 6:
		if len(d) > 0 {
			s.mode = d[0]
		}
	case 8:
		n := make([]byte, 20)
		copy(n, "DM40A-SIM")
		return simFrame(8, n)
	case 9:
		t := time.Since(s.t0).Seconds()
		v := 3.3 + 0.05*math.Sin(t/3) + rand.Float64()*0.002 // ~3.3 V
		raw := uint16(math.Round(v * 1000))
		st := byte(4)
		if s.hold {
			st |= 0x80
		}
		if s.rel {
			st |= 0x20
		}
		info := byte(1<<4 | 3<<1) // unit V, 3 decimals
		return simFrame(9, []byte{s.mode, st, 0, 0, info, 0xFF, 0xFF, 0xFF, 0xFF, byte(raw), byte(raw >> 8)})
	}
	return simFrame(fn, []byte{0})
}

func (s *sim) scpi(line string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	cmd, arg, _ := strings.Cut(line, " ")
	u := strings.ToUpper(cmd)
	f := func(v float64) []byte { return []byte(fmt.Sprintf("%+.6E\n", v)) }
	num := func() float64 { v, _ := strconv.ParseFloat(strings.TrimSpace(arg), 64); return v }
	switch u {
	case "*IDN?":
		return []byte("Alientek,DM40A,000000000000000000000000,opendm40 0.4.0 (sim)\n")
	case "SYST:ERR?":
		if len(s.errq) > 0 {
			e := s.errq[0]
			s.errq = s.errq[1:]
			return []byte(e + "\n")
		}
		return []byte("0,\"No error\"\n")
	case "WAV:PRE?":
		return []byte(fmt.Sprintf("0,0,400,1,%E,%E,0,%E,0,128\n", s.tb*10/400, -s.tb*5, s.vd*8/256))
	case "WAV:DATA?":
		blk := make([]byte, 400)
		ph := 0.0
		if s.run {
			ph = rand.Float64() * 0.05
		}
		for i := range blk {
			t := float64(i)*s.tb*10/400 - s.tb*5
			v := simWave(s.gfn, s.gfreq*t+ph/(2*math.Pi), s.duty, s.gvpp)
			v += rand.Float64()*0.02 - 0.01
			c := math.Round(v/(s.vd*8/256) + 128)
			blk[i] = byte(math.Max(0, math.Min(255, c)))
		}
		return append(append([]byte("#3400"), blk...), '\n')
	case "TRIG:STAT?":
		if s.run {
			return []byte("TD\n")
		}
		return []byte("STOP\n")
	case "SCOP:MEAS:VPP?":
		return f(s.gvpp)
	case "SCOP:MEAS:VAVG?":
		return f(0.001)
	case "SCOP:MEAS:VRMS?":
		return f(s.gvpp / 2 / math.Sqrt2)
	case "SCOP:MEAS:FREQ?":
		return f(s.gfreq)
	case "TIM:SCAL?":
		return f(s.tb)
	case "CHAN1:SCAL?":
		return f(s.vd)
	case "CHAN1:COUP?":
		return []byte(s.coup + "\n")
	case "CHAN1:OFFS?":
		return f(s.off)
	case "TRIG:LEV?":
		return f(s.tl)
	case "TRIG:SLOP?":
		return []byte(s.slope + "\n")
	case "TRIG:SWE?":
		return []byte(s.sweep + "\n")
	case "TRIG:SOUR?":
		return []byte(s.src + "\n")
	case "ACQ:SRAT?":
		return f(400 / (s.tb * 10))
	case "SOUR:FUNC?":
		return []byte(s.gfn + "\n")
	case "SOUR:FREQ?":
		return f(s.gfreq)
	case "SOUR:VOLT?":
		return f(s.gvpp)
	case "SOUR:VOLT:OFFS?":
		return []byte("AUTO\n")
	case "SOUR:FUNC:SQU:DCYC?":
		return f(s.duty)
	case "OUTP?":
		return []byte(map[bool]string{true: "1\n", false: "0\n"}[s.gout])
	case "MEAS:VOLT?", "READ?", "FETC?":
		return f(3.3)
	// setters (no reply)
	case "RUN":
		s.run = true
	case "STOP", "SING":
		s.run = false
	case "TIM:SCAL":
		s.tb = num()
	case "CHAN1:SCAL":
		s.vd = num()
	case "CHAN1:COUP":
		s.coup = strings.ToUpper(arg)
	case "CHAN1:OFFS":
		s.off = num()
	case "TRIG:LEV":
		s.tl = num()
	case "TRIG:SLOP":
		s.slope = strings.ToUpper(arg)
	case "TRIG:SWE":
		s.sweep = strings.ToUpper(arg)
	case "TRIG:SOUR":
		s.src = map[bool]string{true: "GEN", false: "CHAN1"}[strings.HasPrefix(strings.ToUpper(arg), "GEN")]
	case "SOUR:FUNC":
		s.gfn = strings.ToUpper(arg)[:3]
	case "SOUR:FREQ":
		s.gfreq = num()
	case "SOUR:VOLT":
		if v := num(); v < 0 || v > 3 {
			s.errq = append(s.errq, "-222,\"Data out of range\"")
		} else {
			s.gvpp = v
		}
	case "SOUR:FUNC:SQU:DCYC":
		s.duty = num()
	case "OUTP":
		s.gout = strings.EqualFold(arg, "ON") || arg == "1"
	default:
		if strings.HasSuffix(u, "?") {
			s.errq = append(s.errq, "-113,\"Undefined header\"")
			return []byte("\n")
		}
		s.errq = append(s.errq, "-113,\"Undefined header\"")
	}
	return nil
}

// simWave returns one sample of the generator waveform at phase cycles (0..1 per period).
func simWave(fn string, cyc, duty, vpp float64) float64 {
	ph := cyc - math.Floor(cyc)
	a := vpp / 2
	switch fn {
	case "SQU":
		d := duty / 100
		if d <= 0 || d >= 1 {
			d = 0.5
		}
		// trapezoid with ~2% edges and a little overshoot so rise/fall/overshoot are measurable
		const e = 0.02
		switch {
		case ph < e:
			return -a + 2*a*ph/e + 0.06*a*math.Exp(-ph/e)*boolf(ph > e*0.8)
		case ph < d:
			return a + 0.08*a*math.Exp(-(ph-e)/0.01)
		case ph < d+e:
			return a - 2*a*(ph-d)/e
		default:
			return -a - 0.08*a*math.Exp(-(ph-d-e)/0.01)
		}
	case "TRI":
		if ph < 0.5 {
			return -a + 4*a*ph
		}
		return 3*a - 4*a*ph
	case "RAM", "RAMP":
		return -a + 2*a*ph
	}
	return a * math.Sin(2*math.Pi*ph)
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
