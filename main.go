// HK-DM40-View: PC host for the Alientek DM40 (stock firmware + opendm40).
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"dm40studio/internal/api"
	"dm40studio/internal/engine"
	"dm40studio/internal/link"
	"dm40studio/internal/mcp"
	"dm40studio/internal/proto"
)

const version = "2.1.0"

type opts struct {
	target   string
	port     int
	interval float64
	json     bool
	seconds  float64
	count    int
	csv      string
	points   int
	tab      string
}

func usage() {
	fmt.Fprint(os.Stderr, `HK-DM40-View `+version+` — 正点原子 DM40 蓝牙上位机

用法: hkdm40 [全局参数] <命令> [参数]

  gui                     图形界面 (默认)
  serve                   后台服务 (保持蓝牙连接, API: http://127.0.0.1:8740)
  mcp                     MCP stdio 服务器 (给 AI 用)
  devices                 列出已配对蓝牙设备 / 串口
  status                  连接状态
  read                    当前万用表读数
  watch                   持续输出 (--seconds N --count N --csv 文件)
  stats                   最近 N 秒统计 (--seconds 60)
  history                 历史读数 (--seconds N)
  hold|rel [on|off]       HOLD / REL (不带参数=切换)
  reset                   清除 HOLD/REL
  gear <名称>             vdc vac vacdc adc aac aacdc ohm cap diode cont freq temp
  scope                   抓取示波器波形 (opendm40 固件) (--points 100)
  scope-set k=v ...       action=run|stop|single timebase=1e-3 vdiv=0.5 coupling=AC offset=0
                          trig_level=0.5 trig_slope=POS trig_sweep=AUTO
  gen [k=v ...]           信号发生器: function=SIN freq=1000 vpp=2 offset=AUTO duty=50 output=on
  scpi "<命令>"           原始 SCPI (opendm40)
  connect <目标>          auto | bt:<mac> | COM4
  disconnect

全局参数:
`)
	flag.PrintDefaults()
}

func main() {
	o := opts{}
	flag.StringVar(&o.target, "target", "", "设备: auto | bt:<mac> | COMx (默认读取上次的设置, 否则 auto)")
	flag.IntVar(&o.port, "port", api.DefaultPort, "本地 API 端口")
	flag.Float64Var(&o.interval, "interval", 0.2, "万用表轮询间隔(秒)")
	flag.BoolVar(&o.json, "json", false, "JSON 输出")
	flag.Float64Var(&o.seconds, "seconds", 0, "时长/时间窗口(秒)")
	flag.IntVar(&o.count, "count", 0, "watch: 输出条数")
	flag.StringVar(&o.csv, "csv", "", "watch: 保存 CSV")
	flag.IntVar(&o.points, "points", 100, "scope: 输出点数")
	flag.StringVar(&o.tab, "tab", "", "gui: 启动时打开的页面 dmm|scope|gen|ai")
	flag.Usage = usage
	flag.Parse()
	args := flag.Args()
	cmd := "gui"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	if o.target == "" {
		o.target = loadConfig().Target
		if o.target == "" {
			o.target = "auto"
		}
	}
	if err := run(cmd, args, &o); err != nil {
		if cmd == "gui" {
			fatalBox(err.Error())
		}
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

// ---------------- config ----------------

type config struct {
	Target string `json:"target"`
}

func configPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "HK-DM40-View", "config.json")
}

func loadConfig() config {
	var c config
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func saveConfig(c config) {
	p := configPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.WriteFile(p, b, 0o644)
}

// ---------------- local server ----------------

// startLocal runs engine + API in this process. Returns nil client if the port is busy.
func startLocal(ctx context.Context, o *opts) (*api.Client, *engine.Engine, error) {
	e := engine.New(o.target, time.Duration(o.interval*float64(time.Second)))
	s := &api.Server{E: e, Port: o.port, OnTarget: func(t string) { saveConfig(config{Target: t}) }}
	ln, err := s.Listen()
	if err != nil {
		return nil, nil, err
	}
	go func() { _ = s.Serve(ln) }()
	go e.Run(ctx)
	return api.NewClient(o.port), e, nil
}

// ensure returns a client to a running instance, starting one in-process if needed.
func ensure(ctx context.Context, o *opts, waitReading bool) (*api.Client, error) {
	c := api.NewClient(o.port)
	if c.Alive() {
		return c, nil
	}
	c, e, err := startLocal(ctx, o)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "[已在本进程内连接 %s]\n", o.target)
	if waitReading {
		deadline := time.Now().Add(35 * time.Second)
		for time.Now().Before(deadline) {
			if e.Latest() != nil {
				return c, nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		st := e.Status()
		return nil, fmt.Errorf("未能读取到数据: %s %s", st.State, st.LastError)
	}
	return c, nil
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func fmtReading(r *proto.Reading) string {
	var flags []string
	if r.Hold {
		flags = append(flags, "HOLD")
	}
	if r.Rel {
		flags = append(flags, "REL")
	}
	if r.RangeAuto {
		flags = append(flags, "AUTO")
	}
	t := time.Unix(0, int64(r.T*1e9)).Format("15:04:05.000")
	return fmt.Sprintf("%s  %16s  [%s %s] %s", t, r.Display, r.Function, r.Coupling, strings.Join(flags, " "))
}

func kv(args []string) map[string]any {
	m := map[string]any{}
	for _, a := range args {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			continue
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			m[k] = f
		} else if lv := strings.ToLower(v); lv == "on" || lv == "true" {
			m[k] = true
		} else if lv == "off" || lv == "false" {
			m[k] = false
		} else {
			m[k] = v
		}
	}
	return m
}

func run(cmd string, args []string, o *opts) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	switch cmd {
	case "help", "-h":
		usage()
		return nil
	case "version":
		fmt.Println(version)
		return nil
	case "devices":
		ds := link.List()
		if o.json {
			printJSON(ds)
			return nil
		}
		for _, d := range ds {
			mark := " "
			if d.Likely {
				mark = "*"
			}
			fmt.Printf("%s %-18s %-20s %s\n", mark, d.Target, d.Address, d.Name)
		}
		return nil
	case "serve":
		_, e, err := startLocal(ctx, o)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "HK-DM40-View 服务: http://127.0.0.1:%d  目标: %s  (Ctrl+C 退出)\n", o.port, o.target)
		last := ""
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
				st := e.Status()
				s := fmt.Sprintf("%s %s %s %s", st.State, st.Model, st.Firmware, st.LastError)
				if s != last {
					fmt.Fprintln(os.Stderr, "状态:", s)
					last = s
				}
			}
		}
	case "mcp":
		c, err := ensure(ctx, o, false)
		if err != nil {
			return err
		}
		return mcp.Serve(c, version, nil)
	case "gui":
		return runGUI(ctx, o)
	}

	needReading := cmd == "read" || cmd == "watch" || cmd == "stats" || cmd == "history"
	c, err := ensure(ctx, o, needReading || cmd == "scope" || cmd == "gen" || cmd == "scpi" || cmd == "hold" || cmd == "rel" || cmd == "gear" || cmd == "reset" || cmd == "scope-set")
	if err != nil {
		return err
	}
	switch cmd {
	case "status":
		var st engine.Status
		if err := c.Get("/api/status", &st); err != nil {
			return err
		}
		printJSON(st)
	case "connect":
		t := "auto"
		if len(args) > 0 {
			t = args[0]
		}
		var st engine.Status
		return c.Post("/api/connect", map[string]string{"target": t}, &st)
	case "disconnect":
		return c.Post("/api/disconnect", nil, nil)
	case "read":
		var r proto.Reading
		if err := c.Get("/api/reading", &r); err != nil {
			return err
		}
		if o.json {
			printJSON(r)
		} else {
			fmt.Println(fmtReading(&r))
		}
	case "stats":
		sec := o.seconds
		if sec == 0 {
			sec = 60
		}
		var s json.RawMessage
		if err := c.Get(fmt.Sprintf("/api/stats?seconds=%g", sec), &s); err != nil {
			return err
		}
		fmt.Println(string(s))
	case "history":
		var h []proto.Reading
		if err := c.Get(fmt.Sprintf("/api/history?seconds=%g&limit=100000", o.seconds), &h); err != nil {
			return err
		}
		for i := range h {
			if o.json {
				b, _ := json.Marshal(h[i])
				fmt.Println(string(b))
			} else {
				fmt.Println(fmtReading(&h[i]))
			}
		}
	case "watch":
		var w *csv.Writer
		if o.csv != "" {
			f, err := os.Create(o.csv)
			if err != nil {
				return err
			}
			defer f.Close()
			f.WriteString("\xEF\xBB\xBF")
			w = csv.NewWriter(f)
			w.Write([]string{"time", "function", "coupling", "value", "unit", "value_si", "si_unit", "hold", "rel"})
			defer w.Flush()
		}
		end := time.Time{}
		if o.seconds > 0 {
			end = time.Now().Add(time.Duration(o.seconds * float64(time.Second)))
		}
		n := 0
		return c.Events(ctx, false, func(typ string, data json.RawMessage) bool {
			if typ != "reading" {
				return true
			}
			var r proto.Reading
			if json.Unmarshal(data, &r) != nil {
				return true
			}
			if o.json {
				fmt.Println(string(data))
			} else {
				fmt.Println(fmtReading(&r))
			}
			if w != nil {
				fv := func(p *float64) string {
					if p == nil {
						return ""
					}
					return strconv.FormatFloat(*p, 'g', -1, 64)
				}
				w.Write([]string{time.Unix(0, int64(r.T*1e9)).Format("2006-01-02 15:04:05.000"), r.Function, r.Coupling,
					fv(r.Value), r.Unit, fv(r.ValueSI), r.SIUnit, strconv.FormatBool(r.Hold), strconv.FormatBool(r.Rel)})
				w.Flush()
			}
			n++
			return !((o.count > 0 && n >= o.count) || (!end.IsZero() && time.Now().After(end)))
		})
	case "hold", "rel":
		body := map[string]any{"action": cmd}
		if len(args) > 0 && args[0] != "toggle" {
			body["on"] = args[0] == "on"
		}
		var res json.RawMessage
		if err := c.Post("/api/dmm", body, &res); err != nil {
			return err
		}
		fmt.Println(string(res))
	case "reset":
		return c.Post("/api/dmm", map[string]any{"action": "reset"}, nil)
	case "gear":
		if len(args) == 0 {
			return errors.New("需要档位名称")
		}
		return c.Post("/api/dmm", map[string]any{"action": "gear", "gear": args[0]}, nil)
	case "scope":
		var f proto.ScopeFrame
		if err := c.Get("/api/scope?fresh=1", &f); err != nil {
			return err
		}
		if o.json {
			printJSON(f)
			return nil
		}
		printScope(&f, o.points)
	case "scope-set":
		return c.Post("/api/scope", kv(args), nil)
	case "gen":
		var g json.RawMessage
		if len(args) == 0 {
			err = c.Get("/api/gen", &g)
		} else {
			err = c.Post("/api/gen", kv(args), &g)
		}
		if err != nil {
			return err
		}
		fmt.Println(string(g))
	case "scpi":
		if len(args) == 0 {
			return errors.New(`用法: hkdm40 scpi "*IDN?"`)
		}
		var r struct{ Reply string }
		if err := c.Post("/api/scpi", map[string]string{"cmd": strings.Join(args, " ")}, &r); err != nil {
			return err
		}
		fmt.Println(r.Reply)
	default:
		usage()
		return fmt.Errorf("未知命令 %q", cmd)
	}
	return nil
}

func eng(v float64, unit string) string {
	if v == 0 {
		return "0 " + unit
	}
	pre := []struct {
		f float64
		s string
	}{{1e6, "M"}, {1e3, "k"}, {1, ""}, {1e-3, "m"}, {1e-6, "µ"}, {1e-9, "n"}}
	for _, p := range pre {
		if math.Abs(v) >= p.f*0.999 {
			return strconv.FormatFloat(v/p.f, 'g', 4, 64) + " " + p.s + unit
		}
	}
	return strconv.FormatFloat(v/1e-9, 'g', 4, 64) + " n" + unit
}

func printScope(f *proto.ScopeFrame, _ int) {
	s := f.Settings
	fmt.Printf("状态 %s | %s/div  %s/div  %s | 触发 %s %s %s\n", f.Status, eng(s.Timebase, "s"), eng(s.VDiv, "V"),
		s.Coupling, eng(s.TrigLevel, "V"), s.TrigSlope, s.TrigSweep)
	m := f.Meas
	p := func(x *float64, u string) string {
		if x == nil {
			return "--"
		}
		return eng(*x, u)
	}
	fmt.Printf("设备测量: Vpp %s  Vavg %s  Vrms %s  Freq %s\n", p(m.Vpp, "V"), p(m.Vavg, "V"), p(m.Vrms, "V"), p(m.Freq, "Hz"))
	if a := f.Analysis; a != nil {
		pc := func(x *float64) string {
			if x == nil {
				return "--"
			}
			return fmt.Sprintf("%.1f%%", *x)
		}
		fmt.Printf("上位机分析: 顶 %s 底 %s 幅 %s | ACrms %s | 周期 %s | 占空 %s | 正脉宽 %s | 上升 %s 下降 %s | 过冲 %s\n",
			eng(a.Top, "V"), eng(a.Base, "V"), eng(a.Amp, "V"), eng(a.ACRMS, "V"), p(a.Period, "s"), pc(a.DutyPos),
			p(a.WidthPos, "s"), p(a.Rise, "s"), p(a.Fall, "s"), pc(a.Overshoot))
	}
	if sp := f.Spectrum; sp != nil && sp.PeakHz != nil {
		thd := "--"
		if sp.THD != nil {
			thd = fmt.Sprintf("%.2f%%", *sp.THD)
		}
		fmt.Printf("频谱: 主频 %s  %.1f dBV  THD %s\n", eng(*sp.PeakHz, "Hz"), *sp.PeakDBV, thd)
	}
	if len(f.Volts) == 0 {
		return
	}
	const W, H = 80, 16
	mn, mx := f.Volts[0], f.Volts[0]
	for _, v := range f.Volts {
		mn, mx = math.Min(mn, v), math.Max(mx, v)
	}
	if mx-mn < 1e-9 {
		mx, mn = mx+0.5, mn-0.5
	}
	grid := make([][]rune, H)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", W))
	}
	for x := 0; x < W; x++ {
		v := f.Volts[x*len(f.Volts)/W]
		y := int(math.Round((mx - v) / (mx - mn) * (H - 1)))
		grid[y][x] = '•'
	}
	fmt.Printf("%9s ┐\n", eng(mx, "V"))
	for _, row := range grid {
		fmt.Printf("%9s │%s\n", "", string(row))
	}
	fmt.Printf("%9s ┘\n", eng(mn, "V"))
}
