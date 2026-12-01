"use strict";
const $ = (id) => document.getElementById(id);
const LS = {
  get(k, d) { try { const v = localStorage.getItem("hk." + k); return v === null ? d : JSON.parse(v); } catch (e) { return d; } },
  set(k, v) { try { localStorage.setItem("hk." + k, JSON.stringify(v)); } catch (e) {} },
};
const S = {
  status: {}, latest: null, trend: [], trendWin: 120, trendView: "trend", rec: null,
  scope: null, persist: [], fpsT: [], tab: "dmm", info: {}, gen: null,
  view: LS.get("view", "time"), ref: null, mstat: {}, cur: { mode: "off", x1: 0.3, x2: 0.7, y1: 0.3, y2: 0.7, drag: null },
  lim: LS.get("lim", { on: false, hi: "", lo: "", beep: false }), limCnt: { pass: 0, hi: 0, lo: 0 },
};

// ---------------- helpers ----------------
async function api(method, path, body) {
  const r = await fetch(path, { method, headers: body ? { "Content-Type": "application/json" } : {}, body: body ? JSON.stringify(body) : undefined });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
}
let toastT;
function toast(msg, info) {
  const t = $("toast");
  t.textContent = msg; t.className = "toast" + (info ? " info" : ""); t.hidden = false;
  clearTimeout(toastT); toastT = setTimeout(() => (t.hidden = true), Math.max(4000, msg.length * 90));
}
const run = (p) => p.catch((e) => { sndErr(); toast(e.message); });
// key click for every button; drop focus so Space never re-clicks a button
document.addEventListener("click", (e) => {
  const b = e.target.closest("button"); if (!b) return;
  if (b.id !== "btnSound" && !b.dataset.g) sndKey();
  b.blur();
}, true);
const ok = (v) => v !== null && v !== undefined && isFinite(v);
function eng(v, unit = "", digits = 4) {
  if (!ok(v)) return "--";
  if (unit === "%") return v.toFixed(1) + " %";
  if (v === 0) return "0 " + unit;
  const pf = [[1e9, "G"], [1e6, "M"], [1e3, "k"], [1, ""], [1e-3, "m"], [1e-6, "µ"], [1e-9, "n"], [1e-12, "p"]];
  for (const [f, s] of pf) { const r = +(v / f).toPrecision(digits); if (Math.abs(r) >= 1) return r.toString() + " " + s + unit; }
  return v.toExponential(2) + " " + unit;
}
const fmt = (v, d = 5) => (ok(v) ? (+v.toPrecision(d)).toString() : "--");
function setupCanvas(c) {
  const dpr = window.devicePixelRatio || 1, r = c.getBoundingClientRect();
  const w = Math.max(1, Math.round(r.width * dpr)), h = Math.max(1, Math.round(r.height * dpr));
  if (c.width !== w || c.height !== h) { c.width = w; c.height = h; }
  const g = c.getContext("2d"); g.setTransform(dpr, 0, 0, dpr, 0, 0);
  return [g, r.width, r.height];
}
function segSelect(el, v) { el.querySelectorAll("button").forEach((b) => b.classList.toggle("active", b.dataset.v === v)); }
function download(name, blob) {
  const a = document.createElement("a"); a.href = URL.createObjectURL(blob); a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 2000);
}
const stamp = () => new Date().toISOString().replace(/[-:]/g, "").replace("T", "_").slice(0, 15);
// ---- buzzer: square-wave tones like the meter's piezo (~2.7-4 kHz) ----
let audioCtx;
const SND = { on: LS.get("sound", true), vol: 0.035, cont: null };
function actx() { audioCtx = audioCtx || new AudioContext(); if (audioCtx.state === "suspended") audioCtx.resume(); return audioCtx; }
// seq: [[freq, ms], ...] played back to back (freq 0 = pause)
function tones(seq, force) {
  if (!SND.on && !force) return;
  try {
    const c = actx(); let t = c.currentTime + 0.005;
    for (const [f, ms] of seq) {
      if (f > 0) {
        const o = c.createOscillator(), g = c.createGain();
        o.type = "square"; o.frequency.value = f;
        g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(SND.vol, t + 0.002);
        g.gain.setValueAtTime(SND.vol, t + ms / 1000 - 0.003); g.gain.linearRampToValueAtTime(0, t + ms / 1000);
        o.connect(g).connect(c.destination); o.start(t); o.stop(t + ms / 1000 + 0.01);
      }
      t += ms / 1000;
    }
  } catch (e) {}
}
function beep(freq = 2700, ms = 90) { tones([[freq, ms]], true); } // limit alarm (has its own switch)
const sndKey = () => tones([[4000, 28]]);                          // key click
const sndGear = () => tones([[2700, 45], [0, 25], [3600, 60]]);    // function switched
const sndErr = () => tones([[2000, 120], [0, 60], [2000, 120]]);   // rejected / error
// continuity: steady tone while the probes are shorted
function contTone(on) {
  if (on === !!SND.cont) return;
  try {
    if (on && SND.on) {
      const c = actx(), o = c.createOscillator(), g = c.createGain();
      o.type = "square"; o.frequency.value = 2700; g.gain.value = SND.vol; o.connect(g).connect(c.destination); o.start();
      SND.cont = o;
    } else if (!on && SND.cont) { SND.cont.stop(); SND.cont = null; }
  } catch (e) { SND.cont = null; }
}
function setSound(on) {
  SND.on = on; LS.set("sound", on); if (!on) contTone(false);
  const b = $("btnSound");
  b.classList.toggle("muted-snd", !on); b.textContent = on ? "\u{1F50A}" : "\u{1F507}";
  b.title = on ? "按键音 / 蜂鸣：开（点击关闭，快捷键 M）" : "按键音 / 蜂鸣：关（点击打开，快捷键 M）";
}

// ---------------- theme ----------------
let COL = {};
function readColors() {
  const cs = getComputedStyle(document.documentElement);
  for (const k of ["scope-bg", "grid", "grid-axis", "trace", "trace-glow", "trig", "ref", "cur", "fft", "trend", "trend-fill", "chart-grid", "chart-text", "warn", "ok", "muted", "ch1", "text", "accent", "mono"])
    COL[k] = cs.getPropertyValue("--" + k).trim();
}
function applyTheme(t) {
  document.documentElement.dataset.theme = t; LS.set("theme", t); segSelect($("themeSeg"), t);
  readColors(); redrawAll();
}
$("themeSeg").onclick = (e) => { const b = e.target.closest("button"); if (b) applyTheme(b.dataset.v); };
function redrawAll() { drawTrend(); drawScope(); drawGenPreview(); }

// ---------------- tabs ----------------
function showTab(name) {
  const b = document.querySelector(`#tabs button[data-tab="${name}"]`); if (!b) return;
  document.querySelectorAll("#tabs button").forEach((x) => x.classList.toggle("active", x === b));
  document.querySelectorAll(".page").forEach((p) => p.classList.toggle("active", p.id === "page-" + name));
  const prev = S.tab; S.tab = name;
  if (name !== "dmm") contTone(false);
  if ((prev === "scope") !== (name === "scope") || !es) openEvents();
  if (name === "gen" && S.status.has_scope) run(loadGen());
  if (name === "fw") run(loadFw());
  if (name === "scope" && S.status.has_scope && !LS.get("scopeHint", false)) {
    LS.set("scopeHint", true);
    toast("提示：表上的画面不会跟着软件切换（固件不支持通过蓝牙切换页面）。上位机会让示波器在后台保持供电并持续采集，表停在万用表界面也能看波形。", true);
  }
  requestAnimationFrame(redrawAll);
}
document.querySelectorAll("#tabs button").forEach((b) => b.onclick = () => showTab(b.dataset.tab));
document.querySelectorAll("[data-goto]").forEach((b) => b.onclick = () => showTab(b.dataset.goto));

// ---------------- connection ----------------
async function loadDevices() {
  const ds = await api("GET", "/api/devices");
  const sel = $("devSel"), cur = S.status.target;
  sel.innerHTML = "";
  const add = (v, t) => { const o = document.createElement("option"); o.value = v; o.textContent = t; sel.appendChild(o); };
  add("auto", "自动（第一个已配对 DM40）");
  for (const d of ds) add(d.target, (d.likely_dm40 ? "★ " : "") + d.name + (d.kind === "bt" && d.address ? "  " + d.address : ""));
  if (cur) sel.value = [...sel.options].some((o) => o.value === cur) ? cur : "auto";
}
$("btnRefresh").onclick = () => run(loadDevices());
$("btnConnect").onclick = () => {
  const st = S.status.state;
  if (st === "connected" || st === "connecting" || st === "reconnecting") run(api("POST", "/api/disconnect"));
  else run(api("POST", "/api/connect", { target: $("devSel").value }));
};
function renderStatus(s) {
  S.status = s;
  const pill = $("connPill"), map = { connected: "ok", connecting: "busy", reconnecting: "err", idle: "" };
  pill.className = "pill " + (map[s.state] || "");
  const label = { connected: "已连接", connecting: "连接中…", reconnecting: "重连中…", idle: "未连接" }[s.state] || s.state;
  $("connText").textContent = label + (s.model ? " · " + s.model : "") + (s.state !== "connected" && s.last_error ? " · " + s.last_error : "");
  pill.title = [s.last_error, s.version, s.idn, s.bt_name].filter(Boolean).join("\n");
  const fb = $("fwBadge");
  fb.hidden = !s.firmware || s.state !== "connected";
  fb.textContent = s.firmware === "opendm40" ? "opendm40" : "原厂固件";
  fb.className = "badge" + (s.firmware === "opendm40" ? " open" : "");
  $("btnConnect").textContent = s.state === "idle" ? "连接" : "断开";
  $("scopeOverlay").hidden = !!s.has_scope || s.state !== "connected";
  if (s.interval && document.activeElement !== $("pollSel")) {
    const v = String(+s.interval.toFixed(2));
    if ([...$("pollSel").options].some((o) => o.value === v)) $("pollSel").value = v;
  }
  if (S.tab === "fw") renderDevInfo();
}

// ---------------- events ----------------
let es;
function openEvents() {
  if (es) es.close();
  es = new EventSource("/api/events" + (S.tab === "scope" ? "?scope=1" : ""));
  es.onmessage = (m) => {
    const ev = JSON.parse(m.data);
    if (ev.type === "status") renderStatus(ev.data);
    else if (ev.type === "reading") onReading(ev.data);
    else if (ev.type === "scope") onScope(ev.data);
    else if (ev.type === "gen") renderGen(ev.data);
  };
  es.onerror = () => { $("connPill").className = "pill err"; $("connText").textContent = "本地服务未响应"; };
}

// ================= DMM =================
const GEARS = [
  ["vdc", "V⎓", "直流电压"], ["vac", "V~", "交流电压"], ["vacdc", "V≅", "交+直流"], ["ohm", "Ω", "电阻"],
  ["adc", "A⎓", "直流电流"], ["aac", "A~", "交流电流"], ["aacdc", "A≅", "交+直流"], ["cap", "F", "电容"],
  ["diode", "⊳|", "二极管"], ["cont", "•))", "通断"], ["freq", "Hz", "频率"], ["temp", "℃", "温度"],
];
function gearKey(r) {
  if (!r) return "";
  const c = r.coupling;
  switch (r.gear) {
    case 0: return c === "AC" ? "vac" : c === "AC+DC" ? "vacdc" : "vdc";
    case 1: return c === "AC" ? "aac" : c === "AC+DC" ? "aacdc" : "adc";
    case 2: return "ohm"; case 3: return "cap";
    case 4: return r.function === "二极管" ? "diode" : "cont";
    case 5: return r.function === "频率" ? "freq" : "temp";
  }
  return "";
}
for (const [k, sym, name] of GEARS) {
  const b = document.createElement("button");
  const key = "1234567890-="[GEARS.findIndex((g) => g[0] === k)];
  b.dataset.g = k; b.innerHTML = `<b>${sym}</b>${name}<kbd>${key}</kbd>`; b.title = `${name}（快捷键 ${key}）`;
  b.onclick = () => setGear(k);
  $("gearGrid").appendChild(b);
}
// gear switching (buttons, keyboard). Remember the requested gear for ~2 s so
// repeated Space presses step on from the target, not from the stale reading.
S.gearReq = null;
function setGear(k) {
  sndKey(); S.gearReq = { k, t: Date.now() };
  document.querySelectorAll("#gearGrid button").forEach((b) => b.classList.toggle("pending", b.dataset.g === k && b.dataset.g !== gearKey(S.latest)));
  run(api("POST", "/api/dmm", { action: "gear", gear: k }));
}
function stepGear(d) {
  const cur = S.gearReq && Date.now() - S.gearReq.t < 2000 ? S.gearReq.k : gearKey(S.latest);
  const i = GEARS.findIndex((g) => g[0] === cur);
  setGear(GEARS[((i < 0 ? -1 : i) + d + GEARS.length) % GEARS.length][0]);
}
$("btnHold").onclick = () => run(api("POST", "/api/dmm", { action: "hold" }));
$("btnRel").onclick = () => run(api("POST", "/api/dmm", { action: "rel" }));
$("btnReset").onclick = () => run(api("POST", "/api/dmm", { action: "reset" }));
$("btnClear").onclick = () => { S.trend = []; run(api("DELETE", "/api/history")); drawTrend(); renderStats(); };
$("btnRec").onclick = () => {
  const b = $("btnRec"), lbl = b.querySelector("span");
  if (!S.rec) { S.rec = []; b.classList.add("recording"); lbl.textContent = "停止 (0)"; return; }
  const rows = ["time,function,coupling,value,unit,value_si,si_unit,hold,rel,limit"];
  for (const r of S.rec) rows.push([new Date(r.t * 1000).toISOString(), r.function, r.coupling || "", r.value ?? "", r.unit, r.value_si ?? "", r.si_unit || "", r.hold, r.rel, r._v || ""].join(","));
  download(`hkdm40_${stamp()}.csv`, new Blob(["﻿" + rows.join("\n")], { type: "text/csv" }));
  S.rec = null; b.classList.remove("recording"); lbl.textContent = "记录";
};
$("trendWin").querySelectorAll("button").forEach((b) => b.onclick = () => {
  $("trendWin").querySelectorAll("button").forEach((x) => x.classList.toggle("active", x === b));
  S.trendWin = +b.dataset.s; drawTrend(); renderStats();
});
$("trendView").onclick = (e) => { const b = e.target.closest("button"); if (!b) return; S.trendView = b.dataset.v; segSelect($("trendView"), b.dataset.v); drawTrend(); };
$("pollSel").onchange = (e) => run(api("POST", "/api/interval", { seconds: +e.target.value }));

// --- limits ---
function limVals() {
  const hi = parseFloat($("limHi").value), lo = parseFloat($("limLo").value);
  return { hi: isFinite(hi) ? hi : null, lo: isFinite(lo) ? lo : null };
}
function saveLim() {
  S.lim = { on: $("limOn").checked, hi: $("limHi").value, lo: $("limLo").value, beep: $("limBeep").checked };
  LS.set("lim", S.lim); applyVerdict(S.latest, false); drawTrend();
}
$("limOn").checked = S.lim.on; $("limHi").value = S.lim.hi; $("limLo").value = S.lim.lo; $("limBeep").checked = S.lim.beep;
["limOn", "limHi", "limLo", "limBeep"].forEach((id) => ($(id).onchange = saveLim));
$("limReset").onclick = () => { S.limCnt = { pass: 0, hi: 0, lo: 0 }; renderLimCnt(); };
$("limFromStats").onclick = () => {
  const vals = windowed().map((p) => p.v).filter(ok);
  if (vals.length < 5) return toast("样本太少");
  const m = vals.reduce((a, b) => a + b, 0) / vals.length, sd = Math.sqrt(vals.reduce((a, v) => a + (v - m) ** 2, 0) / vals.length) || Math.abs(m) * 1e-3;
  $("limHi").value = +(m + 3 * sd).toPrecision(5); $("limLo").value = +(m - 3 * sd).toPrecision(5); $("limOn").checked = true; saveLim();
};
function renderLimCnt() { $("cPass").textContent = S.limCnt.pass; $("cHi").textContent = S.limCnt.hi; $("cLo").textContent = S.limCnt.lo; }
let lastBeep = 0;
function verdictOf(v) {
  if (!S.lim.on || !ok(v)) return "";
  const { hi, lo } = limVals();
  if (hi === null && lo === null) return "";
  if (hi !== null && v > hi) return "hi";
  if (lo !== null && v < lo) return "lo";
  return "pass";
}
function applyVerdict(r, count) {
  const card = $("readingCard"), vd = $("rVerdict");
  const v = r ? (r.overload ? (r.value_si ?? Infinity) : r.value_si ?? r.value) : null;
  const k = r && r.overload && S.lim.on ? "hi" : verdictOf(v);
  card.classList.toggle("fail", k === "hi" || k === "lo"); card.classList.toggle("pass", k === "pass");
  $("rValue").classList.toggle("fail", k === "hi" || k === "lo");
  vd.hidden = !k; vd.className = "verdict " + k; vd.textContent = { pass: "PASS", hi: "HI 超上限", lo: "LO 超下限" }[k] || "";
  const u = (r && r.si_unit) || "";
  if (count && k) {
    S.limCnt[k]++; renderLimCnt(); r._v = k;
    if (k !== "pass" && S.lim.beep && Date.now() - lastBeep > 600) { lastBeep = Date.now(); beep(); }
  }
  $("limHi").placeholder = "不限" + (u ? ` (${u})` : ""); $("limLo").placeholder = "不限" + (u ? ` (${u})` : "");
}

const CONT_OHM = 50; // continuity beeper threshold, ohm
function onReading(r) {
  S.latest = r;
  const v = $("rValue");
  v.textContent = r.value === null ? "OL" : r.display.split(" ")[0];
  v.className = r.overload ? "ol" : r.hold ? "hold" : "";
  $("rUnit").textContent = r.unit;
  $("rFunc").textContent = r.function || "--";
  $("rCoup").textContent = r.coupling || "";
  $("rRange").textContent = r.range_auto ? "" : "手动量程";
  $("iAuto").classList.toggle("on", r.range_auto);
  $("iHold").classList.toggle("on", r.hold);
  $("iRel").classList.toggle("on", r.rel);
  $("btnHold").classList.toggle("on", r.hold);
  $("btnRel").classList.toggle("on", r.rel);
  const bt = $("rBatt"); bt.querySelector("i").style.width = Math.min(100, (r.battery / 5) * 100) * 0.9 + "%"; bt.classList.toggle("chg", r.charging);
  bt.title = `电量 ${r.battery}/5` + (r.charging ? " 充电中" : "");
  const sec = [r.sec1, r.sec2].filter((s) => s && s.value !== null && s.raw !== 0).map((s) => `${fmt(s.value)} ${s.unit}`);
  $("rSec").textContent = sec.join("   ");
  const gk = gearKey(r);
  if (S.lastGear && gk && gk !== S.lastGear) sndGear();
  if (gk) S.lastGear = gk;
  document.querySelectorAll("#gearGrid button").forEach((b) => { b.classList.toggle("active", b.dataset.g === gk); if (b.dataset.g === gk) b.classList.remove("pending"); });
  contTone(S.tab === "dmm" && gk === "cont" && !r.overload && ok(r.value_si) && r.value_si < CONT_OHM);
  // trend in SI units so auto-ranging (mV <-> V) does not break the series
  const unit = r.si_unit || r.unit, val = r.value === null ? null : (r.value_si ?? r.value);
  const last = S.trend[S.trend.length - 1];
  if (last && last.unit !== unit) S.trend = [];
  S.trend.push({ t: r.t, v: val, unit });
  if (S.trend.length > 72000) S.trend.splice(0, S.trend.length - 72000);
  applyVerdict(r, true);
  if (S.rec) { S.rec.push(r); $("btnRec").querySelector("span").textContent = `停止 (${S.rec.length})`; }
  scheduleTrend(); renderStats();
}
setInterval(() => {
  if (!S.latest) return;
  const age = Date.now() / 1000 - S.latest.t;
  $("rAge").textContent = age > 2 && S.status.state === "connected" ? `数据已 ${age.toFixed(0)} 秒未更新` : "";
}, 1000);

function windowed() {
  if (!S.trendWin) return S.trend;
  const cut = Date.now() / 1000 - S.trendWin;
  let i = S.trend.length; while (i > 0 && S.trend[i - 1].t >= cut) i--;
  return S.trend.slice(i);
}
function stats(vals) {
  let mn = Infinity, mx = -Infinity, sum = 0;
  for (const v of vals) { mn = Math.min(mn, v); mx = Math.max(mx, v); sum += v; }
  const mean = sum / vals.length, sd = Math.sqrt(vals.reduce((a, v) => a + (v - mean) ** 2, 0) / vals.length);
  return { mn, mx, mean, sd };
}
function renderStats() {
  const pts = windowed(), vals = pts.map((p) => p.v).filter(ok);
  const u = pts.length ? pts[pts.length - 1].unit : "";
  const span = pts.length > 1 ? pts[pts.length - 1].t - pts[0].t : 0;
  $("sN").textContent = pts.length + (span > 0 ? ` · ${((pts.length - 1) / span).toFixed(1)}/s` : "");
  $("sSpan").textContent = S.trendWin ? `· 最近 ${S.trendWin >= 3600 ? S.trendWin / 3600 + " 小时" : S.trendWin >= 60 ? S.trendWin / 60 + " 分钟" : S.trendWin + " 秒"}` : "· 全部";
  if (!vals.length) { ["sMin", "sMax", "sAvg", "sStd", "sPP"].forEach((k) => ($(k).textContent = "--")); return; }
  const { mn, mx, mean, sd } = stats(vals), cur = vals[vals.length - 1];
  $("rBar").style.width = (mx - mn > 0 ? ((cur - mn) / (mx - mn)) * 100 : 100) + "%";
  $("rBarLo").textContent = eng(mn, u, 5); $("rBarHi").textContent = eng(mx, u, 5);
  $("sMin").textContent = eng(mn, u, 5); $("sMax").textContent = eng(mx, u, 5); $("sAvg").textContent = eng(mean, u, 5);
  $("sStd").textContent = eng(sd, u, 3); $("sPP").textContent = eng(mx - mn, u, 4);
}

let trendPending = false;
function scheduleTrend() { if (!trendPending) { trendPending = true; requestAnimationFrame(() => { trendPending = false; drawTrend(); }); } }
let trendGeom = null;
function hline(g, y, x0, x1, color, dash, label, align) {
  g.save(); g.strokeStyle = color; g.setLineDash(dash || []); g.lineWidth = 1;
  g.beginPath(); g.moveTo(x0, y); g.lineTo(x1, y); g.stroke(); g.restore();
  if (label) { g.fillStyle = color; g.textAlign = align || "right"; g.fillText(label, align === "left" ? x0 + 4 : x1 - 4, y - 4); }
}
function drawTrend() {
  if (S.tab !== "dmm") return;
  const [g, W, H] = setupCanvas($("trend"));
  g.clearRect(0, 0, W, H);
  const pts = windowed(), vals = pts.filter((p) => ok(p.v));
  const L = 78, R = 14, T = 10, B = 26;
  g.font = "11px Consolas, monospace"; g.fillStyle = COL["chart-text"]; g.lineWidth = 1;
  trendGeom = null;
  if (vals.length < 2) { g.textAlign = "center"; g.fillText("等待数据…", W / 2, H / 2); return; }
  const unit = pts[pts.length - 1].unit, st = stats(vals.map((p) => p.v)), { hi, lo } = limVals();
  if (S.trendView === "hist") return drawHist(g, W, H, vals.map((p) => p.v), st, unit, hi, lo);
  let mn = st.mn, mx = st.mx;
  if (S.lim.on) { if (hi !== null && hi < mx + (mx - mn) * 2) mx = Math.max(mx, hi); if (lo !== null && lo > mn - (mx - mn) * 2) mn = Math.min(mn, lo); }
  if (mx - mn < 1e-15) { const d = Math.abs(mx) * 0.01 || 1e-3; mn -= d; mx += d; }
  const pad = (mx - mn) * 0.08; mn -= pad; mx += pad;
  const t1 = pts[pts.length - 1].t, t0 = S.trendWin ? t1 - S.trendWin : pts[0].t;
  const X = (t) => L + ((t - t0) / Math.max(1e-9, t1 - t0)) * (W - L - R), Y = (v) => T + ((mx - v) / (mx - mn)) * (H - T - B);
  g.strokeStyle = COL["chart-grid"]; g.textAlign = "right";
  for (let i = 0; i <= 5; i++) {
    const v = mx - ((mx - mn) * i) / 5, y = Y(v);
    g.beginPath(); g.moveTo(L, y); g.lineTo(W - R, y); g.stroke();
    g.fillText(eng(v, unit, 5), L - 8, y + 4);
  }
  for (let i = 0; i <= 6; i++) {
    const t = t0 + ((t1 - t0) * i) / 6, x = X(t);
    g.textAlign = i === 0 ? "left" : i === 6 ? "right" : "center";
    g.beginPath(); g.moveTo(x, T); g.lineTo(x, H - B); g.stroke();
    g.fillText(new Date(t * 1000).toTimeString().slice(0, 8), x, H - 8);
  }
  const grad = g.createLinearGradient(0, T, 0, H - B);
  grad.addColorStop(0, COL["trend-fill"]); grad.addColorStop(1, "rgba(0,0,0,0)");
  g.beginPath(); let started = false;
  for (const p of pts) { if (!ok(p.v)) { started = false; continue; } const x = X(p.t), y = Y(p.v); started ? g.lineTo(x, y) : g.moveTo(x, y); started = true; }
  g.strokeStyle = COL.trend; g.lineWidth = 1.8; g.stroke();
  g.lineTo(X(vals[vals.length - 1].t), H - B); g.lineTo(X(vals[0].t), H - B); g.closePath(); g.fillStyle = grad; g.fill();
  hline(g, Y(st.mean), L, W - R, COL.muted, [4, 4], "平均 " + eng(st.mean, unit, 5));
  if (S.lim.on) {
    if (hi !== null) hline(g, Y(hi), L, W - R, COL.warn, [6, 3], "上限 " + eng(hi, unit, 5), "left");
    if (lo !== null) hline(g, Y(lo), L, W - R, COL.warn, [6, 3], "下限 " + eng(lo, unit, 5), "left");
  }
  trendGeom = { pts, X, Y, unit };
}
function drawHist(g, W, H, vals, st, unit, hi, lo) {
  const L = 50, R = 14, T = 18, B = 26, nb = 40;
  let mn = st.mn, mx = st.mx; if (mx - mn < 1e-15) { const d = Math.abs(mx) * 0.001 || 1e-4; mn -= d; mx += d; }
  const bins = new Array(nb).fill(0);
  for (const v of vals) bins[Math.min(nb - 1, Math.floor(((v - mn) / (mx - mn)) * nb))]++;
  const top = Math.max(...bins), X = (v) => L + ((v - mn) / (mx - mn)) * (W - L - R), bw = (W - L - R) / nb;
  g.strokeStyle = COL["chart-grid"]; g.textAlign = "right";
  for (let i = 0; i <= 4; i++) { const y = T + ((H - T - B) * i) / 4; g.beginPath(); g.moveTo(L, y); g.lineTo(W - R, y); g.stroke(); g.fillText(Math.round(top * (1 - i / 4)), L - 8, y + 4); }
  g.fillStyle = COL.trend; g.globalAlpha = 0.85;
  bins.forEach((c, i) => { const h = (c / top) * (H - T - B); g.fillRect(L + i * bw + 1, H - B - h, bw - 2, h); });
  g.globalAlpha = 1; g.fillStyle = COL["chart-text"];
  for (let i = 0; i <= 4; i++) { const v = mn + ((mx - mn) * i) / 4; g.textAlign = i === 0 ? "left" : i === 4 ? "right" : "center"; g.fillText(eng(v, unit, 5), X(v), H - 8); }
  const vl = (v, c, label) => { if (v === null || v < mn || v > mx) return; g.save(); g.strokeStyle = c; g.setLineDash([5, 4]); g.beginPath(); g.moveTo(X(v), T); g.lineTo(X(v), H - B); g.stroke(); g.restore(); g.fillStyle = c; g.textAlign = "center"; g.fillText(label, X(v), T - 5); };
  vl(st.mean, COL.text, "μ"); vl(st.mean - st.sd, COL.muted, "−σ"); vl(st.mean + st.sd, COL.muted, "+σ");
  if (S.lim.on) { vl(hi, COL.warn, "上限"); vl(lo, COL.warn, "下限"); }
  g.fillStyle = COL.text; g.textAlign = "left";
  g.fillText(`n=${vals.length}  μ=${eng(st.mean, unit, 5)}  σ=${eng(st.sd, unit, 3)}`, L + 6, T + 14);
}
$("trend").addEventListener("mousemove", (e) => {
  const tip = $("trendTip");
  if (!trendGeom || S.trendView !== "trend") { tip.hidden = true; return; }
  const r = e.target.getBoundingClientRect(), x = e.clientX - r.left;
  let best = null, bd = 1e9;
  for (const p of trendGeom.pts) { if (!ok(p.v)) continue; const d = Math.abs(trendGeom.X(p.t) - x); if (d < bd) { bd = d; best = p; } }
  if (!best || bd > 30) { tip.hidden = true; return; }
  tip.hidden = false; tip.textContent = `${new Date(best.t * 1000).toTimeString().slice(0, 8)}  ${eng(best.v, trendGeom.unit, 6)}`;
  tip.style.left = Math.min(r.width - 170, Math.max(0, trendGeom.X(best.t) + 10)) + "px"; tip.style.top = Math.max(0, trendGeom.Y(best.v) - 30) + "px";
});
$("trend").addEventListener("mouseleave", () => ($("trendTip").hidden = true));

// ================= SCOPE =================
const TB = [], VD = [];
for (let e = -7; e <= 1; e++) for (const m of [1, 2, 5]) { const v = +(m * 10 ** e).toPrecision(3); if (v >= 1e-7 && v <= 50) TB.push(v); }
for (let e = -3; e <= 1; e++) for (const m of [1, 2, 5]) { const v = +(m * 10 ** e).toPrecision(3); if (v >= 0.002 && v <= 10) VD.push(v); }
const near = (list, v) => list.reduce((bi, x, i) => (Math.abs(Math.log(x / v)) < Math.abs(Math.log(list[bi] / v)) ? i : bi), 0);
const scopeSet = (body) => run(api("POST", "/api/scope", body));
const A = (k) => (f) => f.analysis && f.analysis[k];
const MEAS = [
  ["freq", "频率", A("freq"), "Hz"], ["period", "周期", A("period"), "s"], ["vpp", "峰峰值", A("vpp"), "V"],
  ["max", "最大值", A("max"), "V"], ["min", "最小值", A("min"), "V"], ["top", "顶值", A("top"), "V"], ["base", "底值", A("base"), "V"],
  ["amp", "幅值", A("amp"), "V"], ["mean", "平均值", A("mean"), "V"], ["rms", "有效值", A("rms"), "V"], ["ac_rms", "AC 有效值", A("ac_rms"), "V"],
  ["duty_pos", "正占空比", A("duty_pos"), "%"], ["duty_neg", "负占空比", A("duty_neg"), "%"], ["width_pos", "正脉宽", A("width_pos"), "s"],
  ["width_neg", "负脉宽", A("width_neg"), "s"], ["rise", "上升时间", A("rise"), "s"], ["fall", "下降时间", A("fall"), "s"],
  ["overshoot", "过冲", A("overshoot"), "%"], ["preshoot", "预冲", A("preshoot"), "%"],
  ["fft", "FFT 主频", (f) => f.spectrum && f.spectrum.peak_hz, "Hz"], ["thd", "THD", (f) => f.spectrum && f.spectrum.thd, "%"],
];
S.msel = LS.get("meas", ["freq", "period", "vpp", "rms", "mean", "duty_pos", "rise", "max"]);
function buildMeasPick() {
  const box = $("measPick"); box.innerHTML = "";
  for (const [k, name] of MEAS) {
    const b = document.createElement("button"); b.textContent = name; b.dataset.k = k;
    b.classList.toggle("active", S.msel.includes(k));
    b.onclick = () => {
      S.msel = S.msel.includes(k) ? S.msel.filter((x) => x !== k) : [...S.msel, k].slice(-12);
      LS.set("meas", S.msel); buildMeasPick(); renderMeas();
    };
    box.appendChild(b);
  }
  $("measCount").textContent = `(${S.msel.length}/${MEAS.length})`;
}
$("measReset").onclick = () => { S.mstat = {}; renderMeas(); };
$("measStats").onchange = () => { S.mstat = {}; renderMeas(); };
function renderMeas() {
  const f = S.scope, bar = $("measBar"), statsOn = $("measStats").checked;
  bar.innerHTML = "";
  for (const k of S.msel) {
    const m = MEAS.find((x) => x[0] === k); if (!m) continue;
    const v = f ? m[2](f) : null, st = S.mstat[k], d = document.createElement("div");
    d.innerHTML = `<label>${m[1]}</label><b>${eng(v, m[3])}</b>` +
      (statsOn && st && st.n ? `<small>μ ${eng(st.sum / st.n, m[3], 3)} · ${eng(st.min, m[3], 3)}~${eng(st.max, m[3], 3)}</small>` : "");
    bar.appendChild(d);
  }
}
function accumulateMeas(f) {
  if (!$("measStats").checked) return;
  for (const [k, , get] of MEAS) {
    const v = get(f); if (!ok(v)) continue;
    const s = S.mstat[k] || (S.mstat[k] = { n: 0, sum: 0, min: Infinity, max: -Infinity });
    s.n++; s.sum += v; s.min = Math.min(s.min, v); s.max = Math.max(s.max, v);
  }
}

let scopePending = false;
function onScope(f) {
  S.scope = f;
  const now = performance.now(); S.fpsT.push(now); while (S.fpsT.length && now - S.fpsT[0] > 3000) S.fpsT.shift();
  if ($("optPersist").checked) { S.persist.push(f.volts); if (S.persist.length > 16) S.persist.shift(); } else S.persist = [];
  accumulateMeas(f);
  renderScopeInfo(f); renderMeas();
  if (!scopePending) { scopePending = true; requestAnimationFrame(() => { scopePending = false; drawScope(); }); }
}
function renderScopeInfo(f) {
  const s = f.settings || {};
  const st = (f.status || "--").toUpperCase(), el = $("scState");
  el.textContent = st; el.className = "state " + st.toLowerCase();
  $("scTb").textContent = "H " + eng(s.timebase, "s") + "/div";
  $("scVd").textContent = "CH1 " + eng(s.vdiv, "V") + "/div";
  $("scCoup").textContent = s.coupling || "--";
  $("scTrig").textContent = `T ${s.trig_source || ""} ${s.trig_slope === "NEG" ? "↓" : "↑"} ${eng(s.trig_level, "V")} ${s.trig_sweep || ""}`;
  $("scSr").textContent = s.srate ? eng(s.srate, "Sa/s") : "";
  $("scFps").textContent = S.fpsT.length > 1 ? ((S.fpsT.length - 1) / ((S.fpsT[S.fpsT.length - 1] - S.fpsT[0]) / 1000)).toFixed(1) + " fps" : "";
  $("ctTb").textContent = eng(s.timebase, "s");
  $("ctVd").textContent = eng(s.vdiv, "V");
  segSelect($("ctCoup"), s.coupling); segSelect($("ctSlope"), s.trig_slope); segSelect($("ctSweep"), s.trig_sweep); segSelect($("ctSrc"), s.trig_source);
  if (document.activeElement !== $("ctOff")) $("ctOff").value = s.offset ?? "";
  if (document.activeElement !== $("ctTl")) $("ctTl").value = s.trig_level ?? "";
  $("scRun").classList.toggle("on", ["RUN", "AUTO", "TD", "WAIT"].includes(st));
  $("scStop").classList.toggle("on", st === "STOP");
}

// geometry of the time-domain plot (for cursors)
let TG = null;
function drawScope() {
  if (S.tab !== "scope") return;
  const [g, W, H] = setupCanvas($("scope"));
  g.fillStyle = COL["scope-bg"]; g.fillRect(0, 0, W, H);
  TG = null;
  if (S.view === "fft") drawFft(g, 0, 0, W, H);
  else if (S.view === "dual") { const h1 = Math.round(H * 0.58); drawTime(g, 0, 0, W, h1); g.fillStyle = COL["grid-axis"]; g.fillRect(0, h1, W, 1); drawFft(g, 0, h1 + 1, W, H - h1 - 1); }
  else drawTime(g, 0, 0, W, H);
  renderCursorBox();
}
function grid(g, x0, y0, w, h, nx, ny) {
  g.strokeStyle = COL.grid; g.lineWidth = 1;
  if (document.documentElement.dataset.theme === "device") g.setLineDash([2, 3]);
  for (let i = 0; i <= nx; i++) { const x = Math.round(x0 + (i * w) / nx) + 0.5; g.beginPath(); g.moveTo(x, y0); g.lineTo(x, y0 + h); g.stroke(); }
  for (let j = 0; j <= ny; j++) { const y = Math.round(y0 + (j * h) / ny) + 0.5; g.beginPath(); g.moveTo(x0, y); g.lineTo(x0 + w, y); g.stroke(); }
  g.setLineDash([]);
}
function drawTime(g, ax, ay, AW, AH) {
  const P = 18, x0 = ax + P, y0 = ay + P, w = AW - 2 * P, h = AH - 2 * P, dy = h / 8;
  grid(g, x0, y0, w, h, 10, 8);
  g.strokeStyle = COL["grid-axis"];
  g.beginPath(); g.moveTo(x0 + w / 2, y0); g.lineTo(x0 + w / 2, y0 + h); g.moveTo(x0, y0 + h / 2); g.lineTo(x0 + w, y0 + h / 2); g.stroke();
  for (let i = 0; i <= 50; i++) { const x = x0 + (i * w) / 50; g.beginPath(); g.moveTo(x, y0 + h / 2 - 3); g.lineTo(x, y0 + h / 2 + 3); g.stroke(); }
  for (let j = 0; j <= 40; j++) { const y = y0 + (j * h) / 40; g.beginPath(); g.moveTo(x0 + w / 2 - 3, y); g.lineTo(x0 + w / 2 + 3, y); g.stroke(); }
  const f = S.scope;
  if (!f || !f.volts || !f.volts.length) {
    g.fillStyle = COL.muted; g.font = "14px Segoe UI, sans-serif"; g.textAlign = "center";
    g.fillText(S.status.has_scope ? "等待波形…" : "", ax + AW / 2, ay + AH / 2 - 12);
    return;
  }
  const s = f.settings || {}, off = s.offset || 0;
  let vdiv = s.vdiv;
  if (!vdiv) { const a = Math.max(...f.volts.map(Math.abs)) || 1; vdiv = a / 3.5; }
  const Y = (v) => y0 + h / 2 - ((v + off) / vdiv) * dy;
  const n = f.volts.length, X = (i, nn = n) => x0 + (i / (nn - 1)) * w;
  TG = { x0, y0, w, h, n, vdiv, off, pre: f.preamble, s };
  const dots = $("optDots").checked;
  const trace = (arr, color, alpha, width) => {
    g.globalAlpha = alpha; g.lineWidth = width; g.strokeStyle = color; g.fillStyle = color;
    if (dots) for (let i = 0; i < arr.length; i++) g.fillRect(X(i, arr.length) - 1, Y(arr[i]) - 1, 2, 2);
    else { g.beginPath(); for (let i = 0; i < arr.length; i++) { const x = X(i, arr.length), y = Y(arr[i]); i ? g.lineTo(x, y) : g.moveTo(x, y); } g.stroke(); }
    g.globalAlpha = 1;
  };
  g.save(); g.beginPath(); g.rect(x0, y0, w, h); g.clip();
  if (S.ref && S.ref.volts.length > 1) trace(S.ref.volts, COL.ref, 0.9, 1.4);
  S.persist.slice(0, -1).forEach((arr, i, a) => trace(arr, COL.trace, 0.08 + (0.25 * i) / Math.max(1, a.length), 1.2));
  g.shadowColor = COL["trace-glow"]; g.shadowBlur = 6;
  trace(f.volts, COL.trace, 1, 1.8);
  g.restore();
  const mark = (x, y, color, dir, label) => {
    g.fillStyle = color; g.beginPath();
    if (dir === "r") { g.moveTo(x, y - 6); g.lineTo(x + 10, y); g.lineTo(x, y + 6); }
    else if (dir === "l") { g.moveTo(x, y - 6); g.lineTo(x - 10, y); g.lineTo(x, y + 6); }
    else { g.moveTo(x - 6, y); g.lineTo(x + 6, y); g.lineTo(x, y + 10); }
    g.fill();
    if (label) { g.font = "bold 10px Consolas"; g.fillStyle = "#000"; g.textAlign = "center"; g.fillText(label, dir === "t" ? x : x + (dir === "r" ? 4 : -4), y + (dir === "t" ? 7 : 3.5)); }
  };
  const clampY = (y) => Math.min(y0 + h, Math.max(y0, y));
  mark(x0 - 13, clampY(Y(0)), COL.trace, "r", "1");
  if (s.trig_source !== "GEN") mark(x0 + w + 13, clampY(Y(s.trig_level || 0)), COL.trig, "l", "T");
  const pre = f.preamble;
  if (pre && pre.xinc) { const i0 = pre.xref - pre.xorig / pre.xinc; if (i0 >= 0 && i0 <= n - 1) mark(X(i0), y0 - 13, COL.trig, "t", ""); }
  if (S.ref) { g.fillStyle = COL.ref; g.font = "bold 11px Consolas"; g.textAlign = "left"; g.fillText("REF", x0 + 6, y0 + 14); }
  drawCursors(g);
}
function drawFft(g, ax, ay, AW, AH) {
  const L = 52, R = 16, T = 22, B = 24, x0 = ax + L, y0 = ay + T, w = AW - L - R, h = AH - T - B;
  grid(g, x0, y0, w, h, 10, 8);
  g.font = "11px Consolas, monospace"; g.fillStyle = COL["chart-text"];
  const sp = S.scope && S.scope.spectrum;
  if (!sp || !sp.dbv || sp.dbv.length < 4) { g.textAlign = "center"; g.fillText("等待频谱…", ax + AW / 2, ay + AH / 2); return; }
  const logx = $("optFftLog").checked, nb = sp.dbv.length, fmax = sp.df * (nb - 1), fmin = sp.df;
  const peak = Math.max(...sp.dbv.slice(1)), top = Math.ceil((peak + 5) / 10) * 10, bot = top - 80;
  const X = (f) => logx ? x0 + (Math.log10(Math.max(f, fmin) / fmin) / Math.log10(fmax / fmin)) * w : x0 + (f / fmax) * w;
  const Y = (d) => y0 + ((top - Math.max(bot, Math.min(top, d))) / (top - bot)) * h;
  g.textAlign = "right";
  for (let j = 0; j <= 8; j += 2) g.fillText(top - j * 10 + "", x0 - 6, y0 + (j * h) / 8 + 4);
  g.save(); g.translate(ax + 12, y0 + h / 2); g.rotate(-Math.PI / 2); g.textAlign = "center"; g.fillText("dBV · 10 dB/div", 0, 0); g.restore();
  const ticks = logx ? (() => { const t = []; for (let e = Math.floor(Math.log10(fmin)); e <= Math.log10(fmax); e++) t.push(10 ** e); return t.filter((f) => f >= fmin && f <= fmax); })() : [0, 0.25, 0.5, 0.75, 1].map((k) => k * fmax);
  ticks.forEach((f) => { const x = X(f); g.textAlign = x < x0 + 20 ? "left" : x > x0 + w - 20 ? "right" : "center"; g.fillText(eng(f, "Hz", 3), x, y0 + h + 16); });
  const grad = g.createLinearGradient(0, y0, 0, y0 + h);
  grad.addColorStop(0, COL.fft + "88"); grad.addColorStop(1, COL.fft + "08");
  g.beginPath(); g.moveTo(X(fmin), y0 + h);
  for (let k = 1; k < nb; k++) g.lineTo(X(k * sp.df), Y(sp.dbv[k]));
  g.lineTo(X(fmax), y0 + h); g.closePath(); g.fillStyle = grad; g.fill();
  g.beginPath(); for (let k = 1; k < nb; k++) { const x = X(k * sp.df), y = Y(sp.dbv[k]); k > 1 ? g.lineTo(x, y) : g.moveTo(x, y); }
  g.strokeStyle = COL.fft; g.lineWidth = 1.4; g.stroke();
  if (ok(sp.peak_hz)) {
    const x = X(sp.peak_hz), y = Y(sp.peak_dbv);
    g.fillStyle = COL.trig; g.beginPath(); g.moveTo(x, y - 4); g.lineTo(x - 5, y - 13); g.lineTo(x + 5, y - 13); g.fill();
    g.textAlign = x > x0 + w - 120 ? "right" : "left"; g.fillText(`${eng(sp.peak_hz, "Hz")}  ${sp.peak_dbv.toFixed(1)} dBV`, x + (g.textAlign === "left" ? 8 : -8), y - 14);
  }
  g.fillStyle = COL.text; g.textAlign = "left";
  g.fillText(`FFT · Hann · ${nb - 1} 点 · RBW ${eng(sp.df, "Hz", 3)}${ok(sp.thd) ? "  ·  THD " + sp.thd.toFixed(2) + " %" : ""}`, x0, ay + 15);
}

// ---------------- cursors ----------------
function tAt(fx) {
  if (!TG) return null;
  const p = TG.pre, i = fx * (TG.n - 1);
  if (p && p.xinc) return (i - p.xref) * p.xinc + p.xorig;
  return ((fx - 0.5) * 10 * (TG.s.timebase || 0)) || null;
}
const vAt = (fy) => (TG ? (0.5 - fy) * 8 * TG.vdiv - TG.off : null);
function waveAt(fx) { const f = S.scope; if (!f || !f.volts || !TG) return null; return f.volts[Math.round(fx * (TG.n - 1))]; }
function drawCursors(g) {
  const c = S.cur; if (c.mode === "off" || !TG) return;
  g.save(); g.strokeStyle = COL.cur; g.fillStyle = COL.cur; g.setLineDash([6, 4]); g.lineWidth = 1.2; g.font = "bold 11px Consolas";
  if (c.mode.includes("x")) for (const [k, l] of [["x1", "X1"], ["x2", "X2"]]) {
    const x = TG.x0 + c[k] * TG.w; g.beginPath(); g.moveTo(x, TG.y0); g.lineTo(x, TG.y0 + TG.h); g.stroke();
    g.textAlign = "center"; g.fillText(l, x, TG.y0 + TG.h - 4);
  }
  if (c.mode.includes("y")) for (const [k, l] of [["y1", "Y1"], ["y2", "Y2"]]) {
    const y = TG.y0 + c[k] * TG.h; g.beginPath(); g.moveTo(TG.x0, y); g.lineTo(TG.x0 + TG.w, y); g.stroke();
    g.textAlign = "left"; g.fillText(l, TG.x0 + 4, y - 4);
  }
  g.restore();
}
function renderCursorBox() {
  const c = S.cur, box = $("curBox");
  if (c.mode === "off" || !TG || S.view === "fft") { box.hidden = true; return; }
  const rows = [];
  if (c.mode.includes("x")) {
    const t1 = tAt(c.x1), t2 = tAt(c.x2), dt = ok(t1) && ok(t2) ? t2 - t1 : null;
    rows.push(`X1 <b>${eng(t1, "s")}</b>  ${eng(waveAt(c.x1), "V")}`, `X2 <b>${eng(t2, "s")}</b>  ${eng(waveAt(c.x2), "V")}`,
      `ΔX <b>${eng(dt, "s")}</b>  1/ΔX <b>${ok(dt) && dt !== 0 ? eng(1 / Math.abs(dt), "Hz") : "--"}</b>`);
  }
  if (c.mode.includes("y")) {
    const v1 = vAt(c.y1), v2 = vAt(c.y2);
    rows.push(`Y1 <b>${eng(v1, "V")}</b>  Y2 <b>${eng(v2, "V")}</b>`, `ΔY <b>${eng(ok(v1) ? v1 - v2 : null, "V")}</b>`);
  }
  box.innerHTML = rows.join("<br>"); box.hidden = false;
}
$("curSeg").onclick = (e) => { const b = e.target.closest("button"); if (!b) return; S.cur.mode = b.dataset.v; segSelect($("curSeg"), b.dataset.v); drawScope(); };
function cursorHit(e) {
  if (!TG || S.cur.mode === "off") return null;
  const r = $("scope").getBoundingClientRect(), x = e.clientX - r.left, y = e.clientY - r.top, c = S.cur;
  let best = null, bd = 8;
  if (c.mode.includes("x")) for (const k of ["x1", "x2"]) { const d = Math.abs(TG.x0 + c[k] * TG.w - x); if (d < bd) { bd = d; best = k; } }
  if (c.mode.includes("y")) for (const k of ["y1", "y2"]) { const d = Math.abs(TG.y0 + c[k] * TG.h - y); if (d < bd) { bd = d; best = k; } }
  return best;
}
$("scope").addEventListener("mousedown", (e) => { S.cur.drag = cursorHit(e); });
window.addEventListener("mouseup", () => (S.cur.drag = null));
$("scope").addEventListener("mousemove", (e) => {
  const c = S.cur;
  if (!c.drag) { $("scope").style.cursor = cursorHit(e) ? (cursorHit(e)[0] === "x" ? "ew-resize" : "ns-resize") : "crosshair"; return; }
  const r = $("scope").getBoundingClientRect();
  if (c.drag[0] === "x") c[c.drag] = Math.min(1, Math.max(0, (e.clientX - r.left - TG.x0) / TG.w));
  else c[c.drag] = Math.min(1, Math.max(0, (e.clientY - r.top - TG.y0) / TG.h));
  drawScope();
});

window.addEventListener("resize", redrawAll);
$("viewSeg").onclick = (e) => { const b = e.target.closest("button"); if (!b) return; S.view = b.dataset.v; LS.set("view", S.view); segSelect($("viewSeg"), S.view); drawScope(); };
segSelect($("viewSeg"), S.view);

// ---------------- scope controls ----------------
document.querySelectorAll(".stepper button").forEach((b) => b.onclick = () => {
  const [k, d] = b.dataset.step.split(":"), s = (S.scope && S.scope.settings) || {};
  if (k === "tb") { const i = near(TB, s.timebase || 1e-3) + +d; if (TB[i]) scopeSet({ timebase: TB[i] }); }
  else { const i = near(VD, s.vdiv || 1) + +d; if (VD[i]) scopeSet({ vdiv: VD[i] }); }
});
$("scopeOverlay").addEventListener("wheel", (e) => e.stopPropagation());
$("scope").addEventListener("wheel", (e) => {
  e.preventDefault(); const s = (S.scope && S.scope.settings) || {}, d = e.deltaY > 0 ? 1 : -1;
  if (e.shiftKey) { const i = near(VD, s.vdiv || 1) + d; if (VD[i]) scopeSet({ vdiv: VD[i] }); }
  else { const i = near(TB, s.timebase || 1e-3) + d; if (TB[i]) scopeSet({ timebase: TB[i] }); }
}, { passive: false });
$("scRun").onclick = () => scopeSet({ action: "run" });
$("scStop").onclick = () => scopeSet({ action: "stop" });
$("scSingle").onclick = () => scopeSet({ action: "single" });
$("scAuto").onclick = autoSet;
$("ctCoup").onclick = (e) => e.target.dataset.v && scopeSet({ coupling: e.target.dataset.v });
$("ctSlope").onclick = (e) => e.target.dataset.v && scopeSet({ trig_slope: e.target.dataset.v });
$("ctSweep").onclick = (e) => e.target.dataset.v && scopeSet({ trig_sweep: e.target.dataset.v });
$("ctSrc").onclick = (e) => e.target.closest("button") && scopeSet({ trig_source: e.target.closest("button").dataset.v });
$("ctOff").onchange = (e) => scopeSet({ offset: +e.target.value });
$("ctOff0").onclick = () => scopeSet({ offset: 0 });
$("ctTl").onchange = (e) => scopeSet({ trig_level: +e.target.value });
$("ctTl50").onclick = () => {
  const a = S.scope && S.scope.analysis; if (!a) return;
  scopeSet({ trig_level: +((a.top + a.base) / 2).toPrecision(3) });
};
// AUTO: fit ~6 div vertically, ~2.5 periods horizontally, trigger at 50 %
function autoSet() {
  const f = S.scope, a = f && f.analysis, s = (f && f.settings) || {};
  if (!a) return toast("还没有波形");
  const body = { trig_sweep: "AUTO", trig_source: "CHAN1" };
  const vd = s.vdiv || 1, off = s.offset || 0;
  const clipped = Math.abs(a.max + off) / vd > 3.9 || Math.abs(a.min + off) / vd > 3.9;
  if (clipped) body.vdiv = VD[Math.min(VD.length - 1, near(VD, vd) + 2)];
  else if (a.vpp > 1e-4) body.vdiv = VD.find((x) => x >= a.vpp / 6) || VD[VD.length - 1];
  const center = (a.max + a.min) / 2;
  if (!clipped) body.offset = +(-center).toPrecision(3);
  body.trig_level = +center.toPrecision(3);
  if (ok(a.freq) && a.freq > 0) body.timebase = TB[near(TB, 2.5 / a.freq / 10)];
  scopeSet(body);
  toast(clipped ? "波形超出屏幕，已放大档位，可再按一次 AUTO" : "已自动设置", true);
}
// keyboard shortcuts on the multimeter page (like the meter's buttons)
const GEAR_KEYS = "1234567890-=";
window.addEventListener("keydown", (e) => {
  if (S.tab !== "dmm" || e.ctrlKey || e.altKey || e.metaKey || /INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName)) return;
  if (e.code === "Space") { e.preventDefault(); if (!e.repeat) stepGear(e.shiftKey ? -1 : 1); }
  else if (e.key === "ArrowRight" || e.key === "ArrowDown") { e.preventDefault(); stepGear(1); }
  else if (e.key === "ArrowLeft" || e.key === "ArrowUp") { e.preventDefault(); stepGear(-1); }
  else if (GEAR_KEYS.includes(e.key) && !e.repeat) setGear(GEARS[GEAR_KEYS.indexOf(e.key)][0]);
  else if (e.key === "h" || e.key === "H") { sndKey(); run(api("POST", "/api/dmm", { action: "hold" })); }
  else if (e.key === "r" || e.key === "R") { sndKey(); run(api("POST", "/api/dmm", { action: "rel" })); }
  else if (e.key === "Escape") { sndKey(); run(api("POST", "/api/dmm", { action: "reset" })); }
  else if (e.key === "m" || e.key === "M") setSound(!SND.on);
});
window.addEventListener("keyup", (e) => { if (e.code === "Space" && (S.tab === "dmm" || S.tab === "scope")) e.preventDefault(); });
// keyboard shortcuts on the scope page
window.addEventListener("keydown", (e) => {
  if (S.tab !== "scope" || /INPUT|SELECT|TEXTAREA/.test(document.activeElement.tagName)) return;
  if (e.code === "Space") { e.preventDefault(); sndKey(); scopeSet({ action: $("scStop").classList.contains("on") ? "run" : "stop" }); }
  else if (e.key === "s" || e.key === "S") scopeSet({ action: "single" });
  else if (e.key === "a" || e.key === "A") autoSet();
});
$("optPersist").onchange = () => (S.persist = []);
$("optDots").onchange = drawScope; $("optFftLog").onchange = drawScope;
// reference waveform
$("refSave").onclick = () => { const f = S.scope; if (!f || !f.volts) return toast("还没有波形"); S.ref = { volts: f.volts.slice(), t: Date.now() }; drawScope(); toast("已保存为参考波形 REF", true); };
$("refClear").onclick = () => { S.ref = null; drawScope(); };
$("refLoad").onclick = () => $("refFile").click();
$("refFile").onchange = async (e) => {
  const file = e.target.files[0]; if (!file) return;
  const volts = (await file.text()).split(/\r?\n/).slice(1).map((l) => parseFloat(l.split(",")[1])).filter(isFinite);
  if (volts.length < 2) return toast("CSV 里没有找到电压列 (time_s,volts)");
  S.ref = { volts, t: Date.now() }; drawScope(); toast(`已载入参考波形 (${volts.length} 点)`, true); e.target.value = "";
};
$("scCsv").onclick = () => {
  const f = S.scope; if (!f || !f.volts) return toast("还没有波形");
  const p = f.preamble, rows = ["time_s,volts"];
  f.volts.forEach((v, i) => rows.push(`${p ? (i - p.xref) * p.xinc + p.xorig : i},${v}`));
  download(`hkdm40_scope_${stamp()}.csv`, new Blob([rows.join("\n")], { type: "text/csv" }));
};
$("scPng").onclick = () => $("scope").toBlob((b) => download(`hkdm40_scope_${stamp()}.png`, b));
$("scCopy").onclick = () => {
  const f = S.scope; if (!f) return toast("还没有波形");
  const s = f.settings || {}, lines = [`时基 ${eng(s.timebase, "s")}/div  档位 ${eng(s.vdiv, "V")}/div  ${s.coupling || ""}`];
  for (const [, name, get, u] of MEAS) lines.push(`${name}\t${eng(get(f), u, 5)}`);
  navigator.clipboard.writeText(lines.join("\n")).then(() => toast("测量结果已复制", true));
};

// ================= GENERATOR =================
function renderGen(g) {
  segSelect($("genFunc"), (g.function || "").slice(0, 4).toUpperCase().replace("SINU", "SIN").replace("SQUA", "SQU").replace("TRIA", "TRI").replace(/^RAM.*/, "RAMP"));
  const f = g.freq || 0, u = f >= 1e6 ? 1e6 : f >= 1e3 ? 1e3 : 1;
  $("gFreqU").value = String(u); $("gFreq").value = +(f / u).toPrecision(6);
  $("gVpp").value = g.vpp ?? ""; $("gOff").value = g.offset ?? ""; $("gDuty").value = g.duty ?? "";
  const o = $("gOut"); o.classList.toggle("on", !!g.output); o.firstChild.textContent = g.output ? "ON" : "OFF";
  $("gSummary").textContent = `${g.function || "--"}  ${eng(g.freq, "Hz")}  ${g.vpp ?? "--"} Vpp  偏置 ${g.offset || "--"}`;
  S.gen = g; drawGenPreview();
}
function genForm() {
  const fn = ($("genFunc").querySelector(".active") || {}).dataset;
  return { fn: (fn && fn.v) || "SIN", vpp: +$("gVpp").value || 0, duty: +$("gDuty").value || 50, freq: +$("gFreq").value * +$("gFreqU").value, off: $("gOff").value };
}
function drawGenPreview() {
  if (S.tab !== "gen") return;
  const [g, W, H] = setupCanvas($("genPrev"));
  g.fillStyle = COL["scope-bg"]; g.fillRect(0, 0, W, H);
  grid(g, 10, 10, W - 20, H - 20, 8, 4);
  const p = genForm(), a = Math.max(0.05, p.vpp / 2), sc = (H - 30) / 2 / Math.max(a, 1.5);
  const wave = (ph) => {
    ph -= Math.floor(ph);
    if (p.fn === "SQU") return ph < p.duty / 100 ? a : -a;
    if (p.fn === "TRI") return ph < 0.5 ? -a + 4 * a * ph : 3 * a - 4 * a * ph;
    if (p.fn === "RAMP") return -a + 2 * a * ph;
    return a * Math.sin(2 * Math.PI * ph);
  };
  g.beginPath();
  for (let x = 0; x <= W - 20; x++) { const y = H / 2 - wave((x / (W - 20)) * 2) * sc; x ? g.lineTo(10 + x, y) : g.moveTo(10, y); }
  g.strokeStyle = S.gen && S.gen.output ? COL.ok : COL.muted; g.lineWidth = 2; g.stroke();
  g.fillStyle = COL["chart-text"]; g.font = "11px Consolas"; g.textAlign = "left";
  g.fillText(`${p.fn}  ${eng(p.freq, "Hz")}  ${p.vpp} Vpp${p.fn === "SQU" ? "  " + p.duty + "%" : ""}`, 16, 24);
}
async function loadGen() { renderGen(await api("GET", "/api/gen")); }
$("genFunc").onclick = (e) => { const b = e.target.closest("button"); if (b) { segSelect($("genFunc"), b.dataset.v); drawGenPreview(); } };
["gFreq", "gFreqU", "gVpp", "gDuty"].forEach((id) => $(id).addEventListener("input", drawGenPreview));
$("gRead").onclick = () => run(loadGen());
$("gApply").onclick = () => {
  const body = {}, fn = $("genFunc").querySelector(".active");
  if (fn) body.function = fn.dataset.v;
  if ($("gFreq").value !== "") body.freq = +$("gFreq").value * +$("gFreqU").value;
  if ($("gVpp").value !== "") body.vpp = +$("gVpp").value;
  if ($("gOff").value.trim()) body.offset = $("gOff").value.trim();
  if ($("gDuty").value !== "") body.duty = +$("gDuty").value;
  run(api("POST", "/api/gen", body).then((g) => { renderGen(g); toast("已应用", true); }));
};
$("gOut").onclick = () => run(api("POST", "/api/gen", { output: !(S.gen && S.gen.output) }).then(renderGen));

// ================= FIRMWARE =================
const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
function renderDevInfo() {
  const s = S.status, rows = [["连接", s.state || "--"], ["目标", s.target || "--"], ["型号", s.model || "--"],
    ["固件", s.firmware === "opendm40" ? "opendm40（支持示波器 / 信号源）" : s.firmware ? "原厂固件（仅万用表）" : "--"],
    ["*IDN?", s.idn || "--"], ["版本", s.version || "--"], ["蓝牙名", s.bt_name || "--"]];
  $("devInfo").innerHTML = rows.map(([k, v]) => `<span>${k}</span><span>${esc(v)}</span>`).join("");
}
async function loadFw() {
  renderDevInfo();
  const r = await api("GET", "/api/firmware");
  $("fwDir").textContent = r.dir;
  $("fwList").innerHTML = r.files.length ? r.files.map((f, i) => `
    <div class="fw">
      <h4>${esc(f.title || f.name)} ${i === 0 && f.scope ? '<span class="pillmini best">推荐</span>' : ""}
        ${f.scope ? '<span class="pillmini good">示波器 ✓</span>' : '<span class="pillmini">仅万用表</span>'}
        ${f.ok ? '<span class="pillmini good">SHA256 校验通过</span>' : f.expected ? '<span class="pillmini bad">SHA256 不匹配</span>' : '<span class="pillmini">未登记校验值</span>'}</h4>
      <p>${esc(f.desc)}</p>
      <p><b>${esc(f.name)}</b> · ${(f.size / 1024).toFixed(1)} KB</p>
      <code>${esc(f.sha256)}</code>
    </div>`).join("") : '<p class="muted">firmware 文件夹里没有 .bin 文件。</p>';
}
$("fwOpen").onclick = () => run(api("POST", "/api/firmware/open"));
$("fwRefresh").onclick = () => run(loadFw());

// ================= AI =================
async function loadInfo() {
  const i = await api("GET", "/api/info"); S.info = i;
  document.querySelectorAll(".port").forEach((e) => (e.textContent = i.port));
  $("mcpCmd").textContent = `claude mcp add dm40 -- "${i.exe}" mcp`;
  $("mcpJson").textContent = JSON.stringify({ mcpServers: { dm40: { command: i.exe, args: ["mcp"] } } }, null, 2);
  $("httpEx").textContent = `curl http://127.0.0.1:${i.port}/api/reading\ncurl "http://127.0.0.1:${i.port}/api/stats?seconds=30"\ncurl "http://127.0.0.1:${i.port}/api/scope?fresh=1"\ncurl -X POST http://127.0.0.1:${i.port}/api/scpi -d "{\\"cmd\\":\\"*IDN?\\"}"`;
}
document.querySelectorAll("pre.copy").forEach((p) => p.onclick = () => navigator.clipboard.writeText(p.textContent).then(() => toast("已复制", true)));

// ================= boot =================
(async () => {
  readColors(); segSelect($("themeSeg"), document.documentElement.dataset.theme);
  setSound(SND.on); $("btnSound").onclick = () => { setSound(!SND.on); if (SND.on) sndGear(); };
  buildMeasPick(); renderMeas(); renderLimCnt();
  try {
    renderStatus(await api("GET", "/api/status"));
    const h = (await api("GET", "/api/history?seconds=3600&limit=36000")) || []; // null when empty
    for (const r of h.slice(0, -1)) S.trend.push({ t: r.t, v: r.value === null ? null : (r.value_si ?? r.value), unit: r.si_unit || r.unit });
    if (h.length) onReading(h[h.length - 1]);
    await loadDevices();
    await loadInfo();
  } catch (e) { toast(e.message); }
  // hash: #<tab>[,studio|device][,time|fft|dual][,cur]  e.g. HK-DM40-View.exe -tab scope,device,dual
  const [tab, ...opt] = location.hash.slice(1).split(",");
  for (const o of opt) {
    if (o === "studio" || o === "device") applyTheme(o);
    else if (["time", "fft", "dual"].includes(o)) { S.view = o; segSelect($("viewSeg"), o); }
    else if (o === "cur") { S.cur.mode = "xy"; segSelect($("curSeg"), "xy"); }
    else if (o === "hist") { S.trendView = "hist"; segSelect($("trendView"), "hist"); }
    else if (o === "lim") { $("limOn").checked = true; $("limHi").value = 3.35; $("limLo").value = 3.27; $("limBeep").checked = false; saveLim(); }
  }
  showTab(tab || "dmm");
})();
