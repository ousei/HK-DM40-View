// Package mcp is a minimal MCP (Model Context Protocol) stdio server that
// exposes the DM40 through the local HTTP API.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"sync"
	"time"

	"dm40studio/internal/apiclient"
	"dm40studio/internal/proto"
)

const instructions = `正点原子 DM40 万用表/示波器/信号发生器（经典蓝牙）。
- dm40_read: 当前万用表读数。value 为屏幕单位数值(unit)，value_si 为 V/A/Ω/F/Hz 国际单位；value=null 表示 OL。
- dm40_sample / dm40_stats: 观察一段时间内的变化与统计。
- dm40_scope_measure: 示波器全部自动测量(20 项)与 FFT 频谱/THD/谐波。
- dm40_scope_capture: 抓取示波器波形（电压序列 + 时基/垂直/触发设置 + Vpp/Vrms/频率等），仅 opendm40 固件可用；原厂固件会返回错误。
- 会改变仪器状态的工具（dmm_control / scope_configure / generator 设置 / scpi）只在用户要求时调用。信号发生器输出会对外部电路施加电压，开启前请确认。`

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	call        func(args map[string]any) (any, error)
}

func obj(props map[string]any, req ...string) map[string]any {
	// A nil map would be sent as "properties": null, which MCP clients
	// reject (it must be an object).
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(req) > 0 {
		s["required"] = req
	}
	return s
}
func numP(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func strP(desc string, enum ...string) map[string]any {
	m := map[string]any{"type": "string", "description": desc}
	if len(enum) > 0 {
		m["enum"] = enum
	}
	return m
}
func boolP(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }

func getF(a map[string]any, k string, def float64) float64 {
	if v, ok := a[k].(float64); ok {
		return v
	}
	if s, ok := a[k].(string); ok {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v
		}
	}
	return def
}
func getS(a map[string]any, k string) string { s, _ := a[k].(string); return s }

// pick only the keys present in args (used to forward partial settings)
func pick(a map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := a[k]; ok && v != nil {
			out[k] = v
		}
	}
	return out
}

func tools(c *apiclient.Client) []tool {
	get := func(p string) (any, error) {
		var raw json.RawMessage
		if err := c.Get(p, &raw); err != nil {
			return nil, err
		}
		return raw, nil
	}
	post := func(p string, body any) (any, error) {
		var raw json.RawMessage
		if err := c.Post(p, body, &raw); err != nil {
			return nil, err
		}
		return raw, nil
	}
	return []tool{
		{"dm40_status", "连接状态、型号、固件类型(stock/opendm40)、是否支持示波器。", obj(nil),
			func(map[string]any) (any, error) { return get("/api/status") }},
		{"dm40_connect", "连接/切换设备。target: auto(默认, 第一个已配对 DM40)、bt:<mac>、COMx；传空字符串断开。",
			obj(map[string]any{"target": strP("auto | bt:xxxxxxxxxxxx | COM4 | ''")}),
			func(a map[string]any) (any, error) {
				t, ok := a["target"].(string)
				if !ok {
					t = "auto"
				}
				if t == "" {
					return post("/api/disconnect", nil)
				}
				return post("/api/connect", map[string]string{"target": t})
			}},
		{"dm40_read", "读取万用表当前读数（功能、数值、单位、HOLD/REL、电量）。age_s 为数据距今秒数。", obj(nil),
			func(map[string]any) (any, error) {
				var r proto.Reading
				if err := c.Get("/api/reading", &r); err != nil {
					return nil, err
				}
				return map[string]any{"reading": r, "age_s": math.Round((float64(time.Now().UnixNano())/1e9-r.T)*1000) / 1000}, nil
			}},
		{"dm40_sample", "等待并采集接下来 seconds 秒(默认3, 最大120)的万用表读数，返回统计和数据点。",
			obj(map[string]any{"seconds": numP("采集时长秒"), "max_points": numP("最多返回点数, 默认200")}),
			func(a map[string]any) (any, error) {
				sec := math.Min(math.Max(getF(a, "seconds", 3), 0.2), 120)
				t0 := float64(time.Now().UnixNano()) / 1e9
				time.Sleep(time.Duration(sec * float64(time.Second)))
				var h []proto.Reading
				if err := c.Get(fmt.Sprintf("/api/history?seconds=%g&limit=100000", sec+0.5), &h); err != nil {
					return nil, err
				}
				var st json.RawMessage
				_ = c.Get(fmt.Sprintf("/api/stats?seconds=%g", sec), &st)
				type pt struct {
					T     float64  `json:"t"`
					Value *float64 `json:"value"`
					Unit  string   `json:"unit"`
				}
				var pts []pt
				for _, r := range h {
					if r.T >= t0 {
						pts = append(pts, pt{math.Round((r.T-t0)*1000) / 1000, r.Value, r.Unit})
					}
				}
				mp := int(getF(a, "max_points", 200))
				if mp > 0 && len(pts) > mp {
					step := float64(len(pts)) / float64(mp)
					var d []pt
					for i := 0.0; int(i) < len(pts); i += step {
						d = append(d, pts[int(i)])
					}
					pts = d
				}
				return map[string]any{"stats": st, "points": pts}, nil
			}},
		{"dm40_stats", "最近 seconds 秒(默认60)的万用表统计 min/max/mean/std。",
			obj(map[string]any{"seconds": numP("时间窗口秒")}),
			func(a map[string]any) (any, error) {
				return get(fmt.Sprintf("/api/stats?seconds=%g", getF(a, "seconds", 60)))
			}},
		{"dm40_history", "最近 seconds 秒的万用表历史读数(最多 limit 条, 默认200)。",
			obj(map[string]any{"seconds": numP("时间窗口秒"), "limit": numP("条数上限")}),
			func(a map[string]any) (any, error) {
				return get(fmt.Sprintf("/api/history?seconds=%g&limit=%d", getF(a, "seconds", 60), int(getF(a, "limit", 200))))
			}},
		{"dm40_dmm_control", "万用表控制: hold/rel 开关(on 省略则切换), reset 清除HOLD/REL, gear 切换档位(自动量程)。",
			obj(map[string]any{"action": strP("操作", "hold", "rel", "reset", "gear"), "on": boolP("hold/rel 目标状态"),
				"gear": strP("档位", "vdc", "vac", "vacdc", "adc", "aac", "aacdc", "ohm", "cap", "diode", "cont", "freq", "temp")}, "action"),
			func(a map[string]any) (any, error) { return post("/api/dmm", pick(a, "action", "on", "gear")) }},
		{"dm40_scope_capture", "抓取一帧示波器波形(opendm40 固件)。返回设置、自动测量、波形统计以及降采样后的电压序列(time_s, volts)。",
			obj(map[string]any{"points": numP("返回的波形点数, 默认100, 最大400")}),
			func(a map[string]any) (any, error) {
				var f proto.ScopeFrame
				if err := c.Get("/api/scope?fresh=1", &f); err != nil {
					return nil, err
				}
				return summarizeScope(&f, int(getF(a, "points", 100))), nil
			}},
		{"dm40_scope_measure", "示波器全部自动测量 + 频谱分析(opendm40)。返回 Vpp/Vmax/Vmin/顶值/底值/幅度/均值/RMS/AC RMS/频率/周期/正负占空比/正负脉宽/上升下降时间/过冲/预冲，以及 FFT 主频、幅度(dBV)、THD 和前几个谐波。",
			obj(map[string]any{"harmonics": numP("返回的谐波个数, 默认 5")}),
			func(a map[string]any) (any, error) {
				var f proto.ScopeFrame
				if err := c.Get("/api/scope?fresh=1", &f); err != nil {
					return nil, err
				}
				return scopeMeasure(&f, int(getF(a, "harmonics", 5))), nil
			}},
		{"dm40_scope_configure", "设置示波器(opendm40): action=run/stop/single，timebase(s/div 100e-9..50)，vdiv(V/div 0.002..10)，coupling(AC/DC)，offset(V)，trig_level(V)，trig_slope(POS/NEG)，trig_sweep(AUTO/NORM/SING)，trig_source(CHAN1/GEN)。",
			obj(map[string]any{"action": strP("", "run", "stop", "single"), "timebase": numP("秒/格"), "vdiv": numP("伏/格"),
				"coupling": strP("", "AC", "DC"), "offset": numP("垂直偏移 V"), "trig_level": numP("触发电平 V"),
				"trig_slope": strP("", "POS", "NEG"), "trig_sweep": strP("", "AUTO", "NORM", "SING"), "trig_source": strP("", "CHAN1", "GEN")}),
			func(a map[string]any) (any, error) {
				return post("/api/scope", pick(a, "action", "timebase", "vdiv", "coupling", "offset", "trig_level", "trig_slope", "trig_sweep", "trig_source"))
			}},
		{"dm40_generator", "信号发生器(opendm40)。不带参数=读取当前设置；可设置 function(SIN/SQU/TRI/RAMP)、freq(Hz)、vpp(0..3)、offset(V 或 AUTO)、duty(0..100)、output(true/false)。",
			obj(map[string]any{"function": strP("", "SIN", "SQU", "TRI", "RAMP"), "freq": numP("频率 Hz"), "vpp": numP("峰峰值 V"),
				"offset": strP("偏置 V 或 AUTO"), "duty": numP("方波占空比 %"), "output": boolP("输出开关")}),
			func(a map[string]any) (any, error) {
				b := pick(a, "function", "freq", "vpp", "offset", "duty", "output")
				if len(b) == 0 {
					return get("/api/gen")
				}
				return post("/api/gen", b)
			}},
		{"dm40_scpi", "发送原始 SCPI 命令(opendm40)，含 ? 的为查询并返回应答。例如 *IDN?、MEAS:VOLT?、SYST:ERR?。",
			obj(map[string]any{"cmd": strP("SCPI 命令")}, "cmd"),
			func(a map[string]any) (any, error) {
				return post("/api/scpi", map[string]string{"cmd": getS(a, "cmd")})
			}},
	}
}

func summarizeScope(f *proto.ScopeFrame, n int) map[string]any {
	if n <= 0 {
		n = 100
	}
	n = min(n, 400)
	out := map[string]any{"status": f.Status, "settings": f.Settings, "meas": f.Meas, "points_total": len(f.Volts), "analysis": f.Analysis}
	if len(f.Volts) == 0 || f.Preamble == nil {
		return out
	}
	mn, mx, sum := f.Volts[0], f.Volts[0], 0.0
	for _, v := range f.Volts {
		mn, mx, sum = math.Min(mn, v), math.Max(mx, v), sum+v
	}
	out["wave_min"], out["wave_max"], out["wave_mean"] = mn, mx, sum/float64(len(f.Volts))
	p := f.Preamble
	out["x_increment_s"], out["span_s"] = p.XInc, p.XInc*float64(len(f.Volts))
	type pt struct {
		T float64 `json:"t"`
		V float64 `json:"v"`
	}
	step := math.Max(1, float64(len(f.Volts))/float64(n))
	var pts []pt
	for i := 0.0; int(i) < len(f.Volts); i += step {
		k := int(i)
		pts = append(pts, pt{p.Time(k), math.Round(f.Volts[k]*1e5) / 1e5})
	}
	out["samples"] = pts
	return out
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Serve runs the MCP server on stdin/stdout.
// Serve runs the MCP stdio loop. ensure, if non-nil, is called before each
// tool call to make sure the local API is up (e.g. start the app); its error
// is returned to the client as the tool result.
func Serve(c *apiclient.Client, version string, ensure func() error) error {
	var inflight sync.WaitGroup
	ts := tools(c)
	byName := map[string]tool{}
	for _, t := range ts {
		if t.InputSchema["properties"] == nil {
			t.InputSchema["properties"] = map[string]any{}
		}
		byName[t.Name] = t
	}
	var wmu sync.Mutex
	enc := json.NewEncoder(os.Stdout)
	reply := func(id json.RawMessage, result any, rerr *map[string]any) {
		m := map[string]any{"jsonrpc": "2.0", "id": id}
		if rerr != nil {
			m["error"] = *rerr
		} else {
			m["result"] = result
		}
		wmu.Lock()
		_ = enc.Encode(m)
		wmu.Unlock()
	}
	rd := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		line, err := rd.ReadBytes('\n')
		if len(line) > 0 {
			var r rpcReq
			if json.Unmarshal(line, &r) != nil {
				continue
			}
			if r.ID == nil { // notification
				continue
			}
			switch r.Method {
			case "initialize":
				var p struct {
					ProtocolVersion string `json:"protocolVersion"`
				}
				_ = json.Unmarshal(r.Params, &p)
				if p.ProtocolVersion == "" {
					p.ProtocolVersion = "2025-06-18"
				}
				reply(r.ID, map[string]any{"protocolVersion": p.ProtocolVersion,
					"capabilities": map[string]any{"tools": map[string]any{"listChanged": false}},
					"serverInfo":   map[string]any{"name": "hk-dm40-view", "version": version},
					"instructions": instructions}, nil)
			case "ping":
				reply(r.ID, map[string]any{}, nil)
			case "tools/list":
				reply(r.ID, map[string]any{"tools": ts}, nil)
			case "tools/call":
				var p struct {
					Name      string         `json:"name"`
					Arguments map[string]any `json:"arguments"`
				}
				_ = json.Unmarshal(r.Params, &p)
				t, ok := byName[p.Name]
				if !ok {
					e := map[string]any{"code": -32602, "message": "unknown tool " + p.Name}
					reply(r.ID, nil, &e)
					continue
				}
				inflight.Add(1)
				go func(id json.RawMessage, t tool, args map[string]any) {
					defer inflight.Done()
					if args == nil {
						args = map[string]any{}
					}
					var res any
					var err error
					if ensure != nil {
						err = ensure()
					}
					if err == nil {
						res, err = t.call(args)
					}
					if err != nil {
						reply(id, map[string]any{"content": []any{map[string]any{"type": "text", "text": "错误: " + err.Error()}}, "isError": true}, nil)
						return
					}
					b, _ := json.MarshalIndent(res, "", " ")
					reply(id, map[string]any{"content": []any{map[string]any{"type": "text", "text": string(b)}}}, nil)
				}(r.ID, t, p.Arguments)
			default:
				e := map[string]any{"code": -32601, "message": "method not found: " + r.Method}
				reply(r.ID, nil, &e)
			}
		}
		if err == io.EOF {
			inflight.Wait() // finish pending tool calls before exiting
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// scopeMeasure returns the host-side analysis plus the strongest spectral lines.
func scopeMeasure(f *proto.ScopeFrame, nh int) map[string]any {
	out := map[string]any{"status": f.Status, "settings": f.Settings, "device_meas": f.Meas, "analysis": f.Analysis}
	sp := f.Spectrum
	if sp == nil {
		return out
	}
	spec := map[string]any{"bin_hz": sp.DF, "span_hz": sp.DF * float64(len(sp.DBV)-1), "peak_hz": sp.PeakHz, "peak_dbv": sp.PeakDBV, "thd_percent": sp.THD}
	if sp.PeakHz != nil && nh > 0 {
		type h struct {
			N   int     `json:"n"`
			Hz  float64 `json:"hz"`
			DBV float64 `json:"dbv"`
			DBc float64 `json:"dbc"`
		}
		var hs []h
		for k := 1; k <= nh; k++ {
			c := int(math.Round(*sp.PeakHz * float64(k) / sp.DF))
			if c+1 >= len(sp.DBV) {
				break
			}
			best := c
			for j := max(1, c-2); j <= min(len(sp.DBV)-1, c+2); j++ {
				if sp.DBV[j] > sp.DBV[best] {
					best = j
				}
			}
			d := sp.DBV[best]
			hs = append(hs, h{k, float64(best) * sp.DF, math.Round(d*100) / 100, math.Round((d-*sp.PeakDBV)*100) / 100})
		}
		spec["harmonics"] = hs
	}
	out["spectrum"] = spec
	return out
}
