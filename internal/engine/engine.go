// Package engine owns the meter connection, polls it, keeps history, and
// fans out events to the HTTP/SSE layer.
package engine

import (
	"context"
	"dm40studio/internal/analysis"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dm40studio/internal/link"
	"dm40studio/internal/meter"
	"dm40studio/internal/proto"
)

const historyCap = 36000

type Event struct {
	Type string `json:"type"` // reading | status | scope | gen
	Data any    `json:"data"`
}

type Status struct {
	State     string  `json:"state"` // idle | connecting | connected | reconnecting
	Target    string  `json:"target"`
	Firmware  string  `json:"firmware"` // stock | opendm40 | ""
	IDN       string  `json:"idn,omitempty"`
	Model     string  `json:"model,omitempty"`
	Version   string  `json:"version,omitempty"`
	BTName    string  `json:"bt_name,omitempty"`
	LastError string  `json:"last_error,omitempty"`
	Interval  float64 `json:"interval"`
	Samples   int     `json:"samples"`
	ScopeLive bool    `json:"scope_live"`
	HasScope  bool    `json:"has_scope"`
}

type Engine struct {
	mu       sync.RWMutex
	st       Status
	cli      *meter.Client
	history  []proto.Reading
	latest   *proto.Reading
	scope    *proto.ScopeFrame
	gen      *proto.GenSettings
	pre      *proto.Preamble
	preAt    time.Time
	metaAt   time.Time
	interval time.Duration

	scopeWant  atomic.Int32
	scopeForce atomic.Bool
	seq        atomic.Uint64
	retarget   chan struct{}

	subMu sync.Mutex
	subs  map[chan Event]struct{}
}

func New(target string, interval time.Duration) *Engine {
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	e := &Engine{interval: interval, retarget: make(chan struct{}, 1), subs: map[chan Event]struct{}{}}
	e.st = Status{State: "idle", Target: target, Interval: interval.Seconds()}
	return e
}

// ---------------- pub/sub ----------------

func (e *Engine) Subscribe(scope bool) (chan Event, func()) {
	ch := make(chan Event, 64)
	e.subMu.Lock()
	e.subs[ch] = struct{}{}
	e.subMu.Unlock()
	if scope {
		e.scopeWant.Add(1)
	}
	return ch, func() {
		e.subMu.Lock()
		delete(e.subs, ch)
		e.subMu.Unlock()
		if scope {
			e.scopeWant.Add(-1)
		}
	}
}

func (e *Engine) publish(ev Event) {
	e.subMu.Lock()
	defer e.subMu.Unlock()
	for ch := range e.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (e *Engine) setStatus(f func(s *Status)) {
	e.mu.Lock()
	f(&e.st)
	e.mu.Unlock()
	e.publish(Event{"status", e.Status()})
}

func (e *Engine) Status() Status {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.st
	s.Samples = len(e.history)
	s.ScopeLive = e.scopeWant.Load() > 0 || e.scopeForce.Load()
	s.HasScope = s.Firmware == "opendm40"
	return s
}

// ---------------- connection lifecycle ----------------

// SetTarget switches device ("" = disconnect, "auto" = first paired DM40).
func (e *Engine) SetTarget(t string) {
	e.mu.Lock()
	e.st.Target = t
	cli := e.cli
	e.mu.Unlock()
	if cli != nil {
		cli.Close()
	}
	select {
	case e.retarget <- struct{}{}:
	default:
	}
}

func (e *Engine) Run(ctx context.Context) {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		target := e.Status().Target
		if target == "" {
			e.setStatus(func(s *Status) { s.State = "idle" })
			select {
			case <-e.retarget:
			case <-ctx.Done():
				return
			}
			continue
		}
		err := e.session(ctx, target)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			e.setStatus(func(s *Status) { s.State = "reconnecting"; s.LastError = err.Error() })
		}
		select {
		case <-time.After(backoff):
			backoff = min(backoff*3/2, 15*time.Second)
		case <-e.retarget:
			backoff = 2 * time.Second
		case <-ctx.Done():
			return
		}
	}
}

func (e *Engine) session(ctx context.Context, target string) error {
	e.setStatus(func(s *Status) { s.State = "connecting"; s.LastError = "" })
	resolved, err := link.Resolve(target)
	if err != nil {
		return err
	}
	rw, err := link.Open(resolved, 20*time.Second)
	if err != nil {
		return err
	}
	cli := meter.New(rw)
	defer cli.Close()
	e.mu.Lock()
	e.cli = cli
	e.pre = nil
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.cli = nil; e.mu.Unlock() }()

	cli.DrainBanner(400 * time.Millisecond)
	e.handshake(cli)
	e.setStatus(func(s *Status) { s.State = "connected"; s.LastError = "" })

	stop := context.AfterFunc(ctx, func() { cli.Close() })
	defer stop()
	nextDMM := time.Now()
	fails := 0
	nextProbe, probes := time.Now().Add(3*time.Second), 0
	railHeld, prevRail := false, ""
	for {
		select {
		case <-cli.Done():
			if err := cli.Err(); err != nil && !errors.Is(err, meter.ErrClosed) {
				return err
			}
			return errors.New("连接已断开")
		default:
		}
		now := time.Now()
		if !now.Before(nextDMM) {
			nextDMM = now.Add(e.getInterval())
			if err := e.pollDMM(cli); err != nil {
				fails++
				e.setStatus(func(s *Status) { s.LastError = err.Error() })
				if fails >= 10 {
					return fmt.Errorf("连续 %d 次读取失败: %w", fails, err)
				}
			} else {
				fails = 0
			}
		}
		if e.Status().Firmware != "opendm40" && probes < 20 && !now.Before(nextProbe) {
			probes++
			nextProbe = now.Add(3 * time.Second)
			e.detectOpen(cli, 2*time.Second)
		}
		// While the PC shows the scope, keep the scope front end powered even if the
		// meter's own screen stays on the multimeter page (opendm40 SYST:RAIL AUTO
		// powers only what the shown page needs). Restore the previous mode afterwards.
		want := e.Status().HasScope && (e.scopeWant.Load() > 0 || e.scopeForce.Load())
		if want && !railHeld {
			railHeld = true
			if prevRail = strings.TrimSpace(text(cli, "SYST:RAIL?")); prevRail != "" && prevRail != "BOTH" {
				_ = cli.Command("SYST:RAIL BOTH", 2*time.Second)
			}
		} else if !want && railHeld {
			railHeld = false
			if prevRail != "" && prevRail != "BOTH" {
				_ = cli.Command("SYST:RAIL "+prevRail, 2*time.Second)
			}
		}
		if want {
			if _, err := e.captureScope(cli, false); err != nil {
				e.setStatus(func(s *Status) { s.LastError = "示波器: " + err.Error() })
				time.Sleep(200 * time.Millisecond)
			}
			continue
		}
		select {
		case <-time.After(time.Until(nextDMM)):
		case <-cli.Done():
		}
	}
}

func (e *Engine) getInterval() time.Duration {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.interval
}

func (e *Engine) SetInterval(d time.Duration) {
	d = max(d, 50*time.Millisecond)
	e.mu.Lock()
	e.interval = d
	e.mu.Unlock()
	e.setStatus(func(s *Status) { s.Interval = d.Seconds() })
}

func (e *Engine) handshake(cli *meter.Client) {
	bc := uint16(proto.DevBroadcast)
	model, version, name, fw, idn := "", "", "", "stock", ""
	if f, err := cli.Binary(proto.FnDiscover, nil, &bc, 2*time.Second); err == nil && len(f.Data) >= 2 {
		cli.DevID = uint16(f.Data[0]) | uint16(f.Data[1])<<8
		if len(f.Data) >= 3 {
			model = "DM40" + string(rune(f.Data[2]))
		}
	}
	if f, err := cli.Binary(proto.FnVersion, nil, nil, 2*time.Second); err == nil && len(f.Data) >= 3 {
		v := func(b byte) string { return fmt.Sprintf("%d.%d", b/10, b%10) }
		version = fmt.Sprintf("boot %s / app %s / hw %s", v(f.Data[0]), v(f.Data[1]), v(f.Data[2]))
	}
	if f, err := cli.Binary(proto.FnGetName, nil, nil, 2*time.Second); err == nil {
		name = strings.TrimRight(string(f.Data), "\x00 ")
	}
	e.setStatus(func(s *Status) { s.Model, s.Version, s.BTName, s.Firmware, s.IDN = model, version, name, fw, idn })
	// The SCPI side of opendm40 may not answer right after the RFCOMM link comes up,
	// so try a few times here; the poll loop keeps re-probing while it still looks stock.
	for i := 0; i < 3 && !e.detectOpen(cli, 2500*time.Millisecond); i++ {
		time.Sleep(300 * time.Millisecond)
	}
}

// detectOpen probes *IDN? and switches the status to opendm40 when it answers.
func (e *Engine) detectOpen(cli *meter.Client, timeout time.Duration) bool {
	r, err := cli.Query("*IDN?", timeout)
	if err != nil {
		return false
	}
	return e.noteIDN(r.Text)
}

// noteIDN records an *IDN? reply; returns true if it identifies opendm40.
func (e *Engine) noteIDN(text string) bool {
	text = strings.TrimSpace(text)
	if !strings.Contains(strings.ToLower(text), "opendm40") {
		return false
	}
	e.setStatus(func(s *Status) {
		s.Firmware, s.IDN = "opendm40", text
		if p := strings.Split(text, ","); len(p) >= 2 {
			s.Model = strings.TrimSpace(p[1])
		}
	})
	return true
}

func (e *Engine) client() (*meter.Client, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.cli == nil || e.st.State != "connected" {
		return nil, errors.New("未连接万用表")
	}
	return e.cli, nil
}

// ---------------- DMM ----------------

func (e *Engine) pollDMM(cli *meter.Client) error {
	f, err := cli.Binary(proto.FnMeasure, nil, nil, 3*time.Second)
	if err != nil {
		return err
	}
	r, err := proto.DecodeMeasure(f.Data, time.Now())
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.latest = r
	if len(e.history) >= historyCap {
		copy(e.history, e.history[len(e.history)-historyCap+1:])
		e.history = e.history[:historyCap-1]
	}
	e.history = append(e.history, *r)
	e.mu.Unlock()
	e.publish(Event{"reading", r})
	return nil
}

func (e *Engine) Latest() *proto.Reading {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.latest
}

func (e *Engine) History(seconds float64, limit int) []proto.Reading {
	e.mu.RLock()
	defer e.mu.RUnlock()
	h := e.history
	if seconds > 0 {
		cut := float64(time.Now().UnixNano())/1e9 - seconds
		i := len(h)
		for i > 0 && h[i-1].T >= cut {
			i--
		}
		h = h[i:]
	}
	if limit > 0 && len(h) > limit {
		h = h[len(h)-limit:]
	}
	return append([]proto.Reading(nil), h...)
}

func (e *Engine) ClearHistory() {
	e.mu.Lock()
	e.history = nil
	e.mu.Unlock()
}

type Stats struct {
	Count      int      `json:"count"`
	ValidCount int      `json:"valid_count"`
	Function   string   `json:"function,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	SpanS      float64  `json:"span_s"`
	Min        *float64 `json:"min,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	Mean       *float64 `json:"mean,omitempty"`
	Std        *float64 `json:"std,omitempty"`
	Last       *float64 `json:"last,omitempty"`
	Overloads  int      `json:"overloads"`
}

func ComputeStats(h []proto.Reading) Stats {
	s := Stats{Count: len(h)}
	if len(h) == 0 {
		return s
	}
	last := h[len(h)-1]
	s.Function, s.Unit, s.SpanS = last.Function+" "+last.Coupling, last.Unit, last.T-h[0].T
	var vals []float64
	for _, r := range h {
		if r.Overload {
			s.Overloads++
		}
		if r.Group == last.Group && r.Unit == last.Unit && r.Value != nil {
			vals = append(vals, *r.Value)
		}
	}
	s.ValidCount = len(vals)
	if len(vals) == 0 {
		return s
	}
	mn, mx, sum := vals[0], vals[0], 0.0
	for _, v := range vals {
		mn, mx, sum = math.Min(mn, v), math.Max(mx, v), sum+v
	}
	mean := sum / float64(len(vals))
	vr := 0.0
	for _, v := range vals {
		vr += (v - mean) * (v - mean)
	}
	std := math.Sqrt(vr / float64(len(vals)))
	l := vals[len(vals)-1]
	s.Min, s.Max, s.Mean, s.Std, s.Last = &mn, &mx, &mean, &std, &l
	return s
}

func (e *Engine) DMMCommand(action string, on *bool, gear string, rng int) (any, error) {
	cli, err := e.client()
	if err != nil {
		return nil, err
	}
	toggle := func(cur bool) byte {
		if on != nil {
			cur = !*on
		}
		if cur {
			return 0
		}
		return 1
	}
	lt := e.Latest()
	switch action {
	case "hold":
		v := toggle(lt != nil && lt.Hold)
		_, err = cli.Binary(proto.FnHold, []byte{v}, nil, 3*time.Second)
		return map[string]bool{"hold": v == 1}, err
	case "rel":
		v := toggle(lt != nil && lt.Rel)
		_, err = cli.Binary(proto.FnRel, []byte{v}, nil, 3*time.Second)
		return map[string]bool{"rel": v == 1}, err
	case "reset":
		_, err = cli.Binary(proto.FnReset, []byte{1}, nil, 3*time.Second)
		return map[string]bool{"ok": err == nil}, err
	case "gear":
		g, ok := proto.Gears[strings.ToLower(gear)]
		if !ok {
			return nil, fmt.Errorf("未知档位 %q", gear)
		}
		if rng <= 0 {
			rng = proto.RangeAuto
		}
		_, err = cli.Binary(proto.FnMode, []byte{proto.ModeByte(g[0], rng, g[1])}, nil, 3*time.Second)
		return map[string]any{"gear": gear, "ok": err == nil}, err
	}
	return nil, fmt.Errorf("未知操作 %q", action)
}

// ---------------- scope (opendm40 only) ----------------

func (e *Engine) scopeClient() (*meter.Client, error) {
	cli, err := e.client()
	if err != nil {
		return nil, err
	}
	if !e.Status().HasScope {
		return nil, errors.New("示波器数据需要 opendm40 固件，原厂固件的蓝牙协议不提供波形")
	}
	return cli, nil
}

func num(cli *meter.Client, q string) (float64, error) {
	r, err := cli.Query(q, 3*time.Second)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(r.Text), 64)
	if err != nil {
		return 0, fmt.Errorf("%s -> %q", q, r.Text)
	}
	return v, nil
}

func text(cli *meter.Client, q string) string {
	r, err := cli.Query(q, 3*time.Second)
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(r.Text), `"`)
}

func optNum(cli *meter.Client, q string) *float64 {
	r, err := cli.Query(q, 3*time.Second)
	if err != nil {
		return nil
	}
	v, _ := proto.ParseNR3(r.Text)
	return v
}

func (e *Engine) captureScope(cli *meter.Client, full bool) (*proto.ScopeFrame, error) {
	e.mu.RLock()
	pre, preAt, metaAt, prev := e.pre, e.preAt, e.metaAt, e.scope
	e.mu.RUnlock()
	if pre == nil || full || time.Since(preAt) > 2*time.Second {
		r, err := cli.Query("WAV:PRE?", 3*time.Second)
		if err != nil {
			return nil, err
		}
		if pre, err = proto.ParsePreamble(r.Text); err != nil {
			return nil, err
		}
		preAt = time.Now()
	}
	r, err := cli.Query("WAV:DATA?", 4*time.Second)
	if err != nil {
		return nil, err
	}
	if !r.IsBlk {
		return nil, fmt.Errorf("WAV:DATA? 返回 %q", r.Text)
	}
	fr := &proto.ScopeFrame{T: float64(time.Now().UnixNano()) / 1e9, Preamble: pre, Volts: pre.Volts(r.Block), Seq: e.seq.Add(1)}
	if prev != nil {
		fr.Settings, fr.Meas, fr.Status = prev.Settings, prev.Meas, prev.Status
	}
	if full || prev == nil || time.Since(metaAt) > 1500*time.Millisecond {
		fr.Status = text(cli, "TRIG:STAT?")
		fr.Meas = proto.ScopeMeas{Vpp: optNum(cli, "SCOP:MEAS:VPP?"), Vavg: optNum(cli, "SCOP:MEAS:VAVG?"),
			Vrms: optNum(cli, "SCOP:MEAS:VRMS?"), Freq: optNum(cli, "SCOP:MEAS:FREQ?")}
		s := &fr.Settings
		s.Timebase, _ = num(cli, "TIM:SCAL?")
		s.VDiv, _ = num(cli, "CHAN1:SCAL?")
		s.Coupling = text(cli, "CHAN1:COUP?")
		s.Offset, _ = num(cli, "CHAN1:OFFS?")
		s.TrigLevel, _ = num(cli, "TRIG:LEV?")
		s.TrigSlope = text(cli, "TRIG:SLOP?")
		s.TrigSweep = text(cli, "TRIG:SWE?")
		s.TrigSource = text(cli, "TRIG:SOUR?")
		s.SRate, _ = num(cli, "ACQ:SRAT?")
		metaAt = time.Now()
	}
	fr.Analysis = analysis.Measure(fr.Volts, pre.XInc)
	fr.Spectrum = analysis.FFT(fr.Volts, pre.XInc)
	if fr.Settings.VDiv > 0 {
		analysis.SuppressNoise(fr.Analysis, fr.Spectrum, 0.25*fr.Settings.VDiv)
	}
	e.mu.Lock()
	e.pre, e.preAt, e.metaAt, e.scope = pre, preAt, metaAt, fr
	e.mu.Unlock()
	e.publish(Event{"scope", fr})
	return fr, nil
}

// CaptureScope grabs a fresh frame (with settings & measurements).
func (e *Engine) CaptureScope() (*proto.ScopeFrame, error) {
	cli, err := e.scopeClient()
	if err != nil {
		return nil, err
	}
	return e.captureScope(cli, true)
}

func (e *Engine) LatestScope() *proto.ScopeFrame {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.scope
}

func (e *Engine) SetScopeLive(on bool) { e.scopeForce.Store(on); e.setStatus(func(*Status) {}) }

type ScopeSet struct {
	Action     string   `json:"action,omitempty"` // run | stop | single
	Timebase   *float64 `json:"timebase,omitempty"`
	VDiv       *float64 `json:"vdiv,omitempty"`
	Coupling   string   `json:"coupling,omitempty"`
	Offset     *float64 `json:"offset,omitempty"`
	TrigLevel  *float64 `json:"trig_level,omitempty"`
	TrigSlope  string   `json:"trig_slope,omitempty"`
	TrigSweep  string   `json:"trig_sweep,omitempty"`
	TrigSource string   `json:"trig_source,omitempty"`
}

func f2s(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }

func (e *Engine) ScopeApply(s ScopeSet) error {
	cli, err := e.scopeClient()
	if err != nil {
		return err
	}
	var cmds []string
	switch strings.ToLower(s.Action) {
	case "":
	case "run":
		cmds = append(cmds, "RUN")
	case "stop":
		cmds = append(cmds, "STOP")
	case "single":
		cmds = append(cmds, "SING")
	default:
		return fmt.Errorf("未知操作 %q", s.Action)
	}
	if s.Timebase != nil {
		cmds = append(cmds, "TIM:SCAL "+f2s(*s.Timebase))
	}
	if s.VDiv != nil {
		cmds = append(cmds, "CHAN1:SCAL "+f2s(*s.VDiv))
	}
	if s.Coupling != "" {
		cmds = append(cmds, "CHAN1:COUP "+strings.ToUpper(s.Coupling))
	}
	if s.Offset != nil {
		cmds = append(cmds, "CHAN1:OFFS "+f2s(*s.Offset))
	}
	if s.TrigLevel != nil {
		cmds = append(cmds, "TRIG:LEV "+f2s(*s.TrigLevel))
	}
	if s.TrigSlope != "" {
		cmds = append(cmds, "TRIG:SLOP "+strings.ToUpper(s.TrigSlope))
	}
	if s.TrigSweep != "" {
		cmds = append(cmds, "TRIG:SWE "+strings.ToUpper(s.TrigSweep))
	}
	if s.TrigSource != "" {
		cmds = append(cmds, "TRIG:SOUR "+strings.ToUpper(s.TrigSource))
	}
	for _, c := range cmds {
		if err := cli.Command(c, 3*time.Second); err != nil {
			return err
		}
	}
	e.mu.Lock()
	e.metaAt = time.Time{} // refresh settings on next capture
	e.preAt = time.Time{}
	e.mu.Unlock()
	return nil
}

// ---------------- generator (opendm40 only) ----------------

func (e *Engine) Generator() (*proto.GenSettings, error) {
	cli, err := e.scopeClient()
	if err != nil {
		return nil, err
	}
	g := &proto.GenSettings{Function: text(cli, "SOUR:FUNC?"), Offset: text(cli, "SOUR:VOLT:OFFS?")}
	g.Freq, _ = num(cli, "SOUR:FREQ?")
	g.Vpp, _ = num(cli, "SOUR:VOLT?")
	g.Duty, _ = num(cli, "SOUR:FUNC:SQU:DCYC?")
	o := text(cli, "OUTP?")
	g.Output = o == "1" || strings.EqualFold(o, "ON")
	e.mu.Lock()
	e.gen = g
	e.mu.Unlock()
	e.publish(Event{"gen", g})
	return g, nil
}

type GenSet struct {
	Function string   `json:"function,omitempty"`
	Freq     *float64 `json:"freq,omitempty"`
	Vpp      *float64 `json:"vpp,omitempty"`
	Offset   string   `json:"offset,omitempty"` // volts or AUTO
	Duty     *float64 `json:"duty,omitempty"`
	Output   *bool    `json:"output,omitempty"`
}

func (e *Engine) GenApply(g GenSet) (*proto.GenSettings, error) {
	cli, err := e.scopeClient()
	if err != nil {
		return nil, err
	}
	var cmds []string
	if g.Function != "" {
		cmds = append(cmds, "SOUR:FUNC "+strings.ToUpper(g.Function))
	}
	if g.Freq != nil {
		cmds = append(cmds, "SOUR:FREQ "+f2s(*g.Freq))
	}
	if g.Vpp != nil {
		cmds = append(cmds, "SOUR:VOLT "+f2s(*g.Vpp))
	}
	if g.Offset != "" {
		cmds = append(cmds, "SOUR:VOLT:OFFS "+g.Offset)
	}
	if g.Duty != nil {
		cmds = append(cmds, "SOUR:FUNC:SQU:DCYC "+f2s(*g.Duty))
	}
	if g.Output != nil {
		cmds = append(cmds, map[bool]string{true: "OUTP ON", false: "OUTP OFF"}[*g.Output])
	}
	for _, c := range cmds {
		if err := cli.Command(c, 3*time.Second); err != nil {
			return nil, err
		}
	}
	return e.Generator()
}

// SCPI sends a raw SCPI line (opendm40). Queries return the text (blocks as length).
func (e *Engine) SCPI(cmd string) (string, error) {
	cli, err := e.client()
	if err != nil {
		return "", err
	}
	up := strings.ToUpper(strings.TrimSpace(cmd))
	if strings.HasPrefix(up, "DBG") || strings.HasPrefix(up, "DIAG") || strings.HasPrefix(up, ":DBG") {
		return "", errors.New("调试命令已禁用")
	}
	if strings.Contains(cmd, "?") {
		r, err := cli.Query(cmd, 5*time.Second)
		if err != nil {
			return "", err
		}
		if r.IsBlk {
			return fmt.Sprintf("<block %d bytes>", len(r.Block)), nil
		}
		if up == "*IDN?" {
			e.noteIDN(r.Text)
		}
		return r.Text, nil
	}
	return "OK", cli.Command(cmd, 3*time.Second)
}
