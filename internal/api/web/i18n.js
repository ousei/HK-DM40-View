// i18n.js — UI language (中文 / English / 日本語), remembered in localStorage "hk.lang".
// The UI is written in Chinese; every Chinese run in text nodes, attributes,
// canvas labels and dialogs is looked up in DICT and replaced. New text written
// by app.js is caught by a MutationObserver, so app.js needs no changes.
(function () {
  "use strict";
  const DICT = {"提示：表上的画面不会跟着软件切换（固件不支持通过蓝牙切换页面）。上位机会让示波器在后台保持供电并持续采集，表停在万用表界面也能看波形。":["Note: the meter's own screen does not follow the app (the firmware cannot switch pages over Bluetooth). The app keeps the scope powered and capturing in the background, so you can see waveforms while the meter stays on the multimeter page.","注意：本体の画面はアプリに合わせて切り替わりません（ファームウェアが Bluetooth でのページ切替に未対応）。アプリはオシロスコープを裏で給電・取得し続けるので、本体がマルチメーター画面のままでも波形を見られます。"],"打开输出前，请先确认外部电路能承受这个电压。正弦波、三角波、锯齿波的上限是 50 kHz，方波上限 10 MHz。":["Before turning the output on, make sure the external circuit can take this voltage. Sine, triangle and sawtooth go up to 50 kHz; square up to 10 MHz.","出力をオンにする前に、外部回路がこの電圧に耐えられるか確認してください。正弦波・三角波・のこぎり波は最大 50 kHz、方形波は最大 10 MHz です。"],"空格 下一档 · Shift+空格 上一档 · 数字键直选 · H 保持 · R 相对 · M 静音":["Space next range · Shift+Space previous · number keys select · H hold · R relative · M mute","Space 次のレンジ · Shift+Space 前へ · 数字キーで直接選択 · H ホールド · R 相対 · M ミュート"],"文件夹整个复制到电脑上备份（里面有 CALIB.BIN 等校准数据，丢失后无法重建）。":["folder to your computer as a backup (it holds calibration data such as CALIB.BIN that cannot be rebuilt if lost).","フォルダごとパソコンにバックアップしてください（CALIB.BIN などの校正データが入っており、失うと復元できません）。"],"中文版作者的说明：v0.4.1-zh11 在 DM40A 实机上日常使用，":["Note from the Chinese edition's author: v0.4.1-zh11 is in daily use on a real DM40A,","中国語版作者の説明：v0.4.1-zh11 は DM40A 実機で日常使用中、"],"第三方固件可能影响保修，刷机有变砖风险，请自行决定。本软件不会自动刷机。":["Third-party firmware may void the warranty and flashing can brick the meter; decide for yourself. This app never flashes automatically.","サードパーティ製ファームウェアは保証に影響する可能性があり、書き込みには文鎮化のリスクがあります。ご自身で判断してください。本ソフトは自動で書き込みません。"],"，然后拔插 USB。原厂固件直接用 USB 线连接即可出现 U 盘。":[", then unplug and replug USB. With the stock firmware the USB drive appears as soon as the cable is connected.","にして、USB を挿し直します。純正ファームウェアは USB ケーブルを挿すだけで USB ドライブが表示されます。"],"原厂固件（V2.6）的蓝牙协议只能读万用表数据，不能传输波形。":["The stock firmware (V2.6) Bluetooth protocol only carries multimeter readings, not waveforms.","純正ファームウェア（V2.6）の Bluetooth プロトコルはマルチメーターの値のみで、波形は送れません。"],"秒后自动重启。60 秒内不操作会自动取消，原固件不受影响。":["seconds. If you do nothing for 60 seconds it cancels and the current firmware is untouched.","秒後に自動で再起動します。60 秒間操作しないと自動でキャンセルされ、元のファームウェアはそのままです。"],"复制进去即可。刷机不会动校准区（0x080C0000）。":["onto it. Flashing never touches the calibration area (0x080C0000).","をコピーするだけです。書き込みで校正領域（0x080C0000）は変更されません。"],"蓝牙同一时间只能连一个设备，用电脑时请断开手机 APP。":["Bluetooth allows one connection at a time; disconnect the phone app while using the computer.","Bluetooth は同時に 1 台しか接続できません。パソコンで使うときはスマホアプリを切断してください。"],"上提供本机接口；MCP 服务器会自动复用这个连接。":["for local access; the MCP server reuses this connection automatically.","でローカル API を提供します。MCP サーバーはこの接続を自動で共用します。"],"固件后，本软件会自动识别，并通过蓝牙实时显示波形。":["firmware, the app detects it automatically and shows live waveforms over Bluetooth.","ファームウェアを書き込むと、本ソフトが自動で認識し、Bluetooth でリアルタイムに波形を表示します。"],"如果万用表正在运行 opendm40 / 中文版：":["If the meter is running opendm40 / the Chinese edition:","テスターが opendm40 / 中国語版で動いている場合："],"（以 DM40 开头即可）。U 盘里只能有一个":["(any name starting with DM40). The USB drive may hold only one","（DM40 で始まる名前なら可）。USB ドライブに置けるのは 1 つだけ："],"按键音 / 蜂鸣：关（点击打开，快捷键 M）":["Key & alarm sounds: off (click to turn on, shortcut M)","操作音 / ブザー：オフ（クリックでオン、ショートカット M）"],"按键音 / 蜂鸣：开（点击关闭，快捷键 M）":["Key & alarm sounds: on (click to turn off, shortcut M)","操作音 / ブザー：オン（クリックでオフ、ショートカット M）"],"当前值在统计窗口最小值和最大值之间的位置":["Where the current value sits between the window's min and max","統計期間の最小値と最大値の間での現在値の位置"],"重启后在本软件里重新连接，顶部徽章显示":["After the restart, reconnect in this app; when the badge at the top shows","再起動後、本ソフトで再接続し、上部のバッジに"],"（20 项测量 + FFT/THD）、":["(20 measurements + FFT/THD), ","（20 項目の測定 + FFT/THD）、"],"；DM40B/C 只在模拟器上测试过。":["; DM40B/C were only tested in the emulator.","。DM40B/C はエミュレーターでのみテスト済みです。"],"根据当前波形自动设置时基、档位和触发":["Set timebase, scale and trigger from the current waveform","現在の波形から時間軸・レンジ・トリガーを自動設定"],"波形超出屏幕，已放大档位，可再按一次":["Waveform went off screen; scale enlarged, press again if needed","波形が画面外に出たためレンジを拡大しました。必要ならもう一度押してください"],"蓝牙配对和校准精度还没有经过作者验证":["Bluetooth pairing and calibration accuracy are not yet verified by the author","Bluetooth ペアリングと校正精度は作者による検証が未完了です"],"示波器需要 opendm40 固件":["The oscilloscope needs opendm40 firmware","オシロスコープには opendm40 ファームウェアが必要です"],"本程序运行时会占用蓝牙连接，并在":["While running, this app holds the Bluetooth connection and serves on","実行中、本ソフトは Bluetooth 接続を占有し、"],"复制到 U 盘根目录，重命名为":["to the root of the USB drive and rename it to","を USB ドライブのルートにコピーし、名前を次に変更："],"就说明示波器和信号源已经可用。":[", the scope and signal generator are ready."," と表示されれば、オシロスコープと信号源が使えます。"],"文件夹里没有 .bin 文件。":["folder contains no .bin file.","フォルダに .bin ファイルがありません。"],"用当前平均值 ±3σ 作为限值":["Use current mean ±3σ as limits","現在の平均値 ±3σ を上下限にする"],"自动（第一个已配对 DM40）":["Auto (first paired DM40)","自動（最初にペアリングした DM40）"],"（支持示波器 / 信号源）":["(scope / generator supported)","（オシロ / 信号源 対応）"],"固件已接收 / 现在安装":["Firmware received / Install now","ファームウェア受信 / 今すぐインストール"],"刷机步骤（U 盘方式）":["Flashing steps (USB drive)","書き込み手順（USB ドライブ方式）"],"在 Windows 里":["In Finder / Windows,","Finder / Windows で"],"提供给 AI 的工具：":["Tools offered to AI:","AI に提供するツール："],"原厂固件（仅万用表）":["Stock firmware (multimeter only)","純正ファームウェア（テスターのみ）"],"在屏幕上拖动光标线。":["Drag the cursor lines on the screen.","画面上でカーソル線をドラッグします。"],"查看固件包和刷机步骤":["Firmware packages and flashing steps","ファームウェアと書き込み手順を見る"],"记录读数，停止时导出":["Record readings, export when stopped","測定値を記録し、停止時に書き出す"],"参考波形 / 显示":["Reference / display","リファレンス / 表示"],"盘，确保文件写完。":["the drive so the file is fully written.","ドライブを取り出し、書き込みを完了させます。"],"先把 U 盘里的":["First copy the USB drive's","まず USB ドライブ内の"],"均值/最小/最大":["Mean/Min/Max","平均/最小/最大"],"已保存为参考波形":["Saved as reference waveform","リファレンス波形として保存しました"],"按键音 / 蜂鸣":["Key & alarm sounds","操作音 / ブザー"],"里没有找到电压列":["has no voltage column","に電圧の列が見つかりません"],"已载入参考波形":["Reference waveform loaded","リファレンス波形を読み込みました"],"打开固件文件夹":["Open firmware folder","ファームウェアフォルダを開く"],"本地服务未响应":["Local service not responding","ローカルサービスが応答しません"],"样本 / 速率":["Samples / rate","サンプル / レート"],"水平 / 垂直":["Horizontal / vertical","水平 / 垂直"],"测量结果已复制":["Measurements copied","測定結果をコピーしました"],"清空趋势和统计":["Clear trend and statistics","トレンドと統計をクリア"],"用同样的方法把":["Copy","同じ方法で"],"超出限值时蜂鸣":["Beep when out of limits","上下限を超えたらブザー"],"预览 / 输出":["Preview / output","プレビュー / 出力"],"频谱对数频率轴":["Log frequency axis","スペクトルの対数周波数軸"],"万用表上出现":["When the meter shows","本体に"],"刷新设备列表":["Refresh device list","デバイス一覧を更新"],"未登记校验值":["No checksum on record","チェックサム未登録"],"已自动设置":["Auto-set done","自動設定しました"],"方波占空比":["Square duty cycle","方形波デューティ比"],"等待数据…":["Waiting for data…","データ待ち…"],"等待波形…":["Waiting for waveform…","波形待ち…"],"等待频谱…":["Waiting for spectrum…","スペクトル待ち…"],"还没有波形":["No waveform yet","まだ波形がありません"],"键盘快捷键":["Keyboard shortcuts","キーボードショートカット"],"· 全部":["· all","· すべて"],"· 最近":["· last","· 直近"],"上升时间":["Rise time","立ち上がり時間"],"下降时间":["Fall time","立ち下がり時間"],"交+直流":["AC+DC","AC+DC"],"交流电压":["AC voltage","交流電圧"],"交流电流":["AC current","交流電流"],"仅万用表":["Multimeter only","テスターのみ"],"原厂固件":["Stock firmware","純正ファームウェア"],"回刷原厂":["Back to stock","純正に戻す"],"垂直档位":["Vertical scale","垂直レンジ"],"复制测量":["Copy measurements","測定値をコピー"],"应用设置":["Apply","設定を適用"],"当前设备":["Current device","現在のデバイス"],"手动量程":["Manual range","手動レンジ"],"把要刷的":["Copy the","書き込む"],"时点红色":[", tap the red","と出たら赤い"],"校验通过":["Checksum OK","チェックサム OK"],"样本太少":["Too few samples","サンプルが少なすぎます"],"正占空比":["+Duty","正デューティ"],"测量功能":["Function","測定機能"],"界面主题":["Theme","テーマ"],"直流偏置":["DC offset","DC オフセット"],"直流电压":["DC voltage","直流電圧"],"直流电流":["DC current","直流電流"],"秒未更新":["s without update","秒間更新なし"],"负占空比":["−Duty","負デューティ"],"连接中…":["Connecting…","接続中…"],"采样间隔":["Interval","サンプリング間隔"],"重新校验":["Re-check","再検証"],"重连中…":["Reconnecting…","再接続中…"],"限值比较":["Limit test","上下限判定"],"（快捷键":["(shortcut","（ショートカット"],"万用表":["Multimeter","テスター"],"不匹配":["Mismatch","不一致"],"中文版":["Chinese edition","中国語版"],"二极管":["Diode","ダイオード"],"信号源":["Generator","信号源"],"充电中":["charging","充電中"],"双视图":["Dual view","デュアル表示"],"命令行":["Command line","コマンドライン"],"固件包":["Firmware package","ファームウェア"],"峰峰值":["Peak-to-peak","ピークtoピーク"],"已复制":["Copied","コピーしました"],"已应用":["Applied","適用しました"],"已连接":["Connected","接続済み"],"平均值":["Mean","平均値"],"提示音":["Beep","通知音"],"数据已":["Data","データが"],"文件。":["file.","ファイルです。"],"最大值":["Max","最大値"],"最小值":["Min","最小値"],"有效值":["RMS","実効値"],"未连接":["Not connected","未接続"],"标准差":["Std dev","標準偏差"],"正脉宽":["+Width","正パルス幅"],"点显示":["Dots","点表示"],"直方图":["Histogram","ヒストグラム"],"示波器":["Oscilloscope","オシロスコープ"],"蓝牙名":["Bluetooth name","Bluetooth 名"],"负脉宽":["−Width","負パルス幅"],"超上限":["High","上限超え"],"超下限":["Low","下限割れ"],"三角":["Triangle","三角波"],"上升":["Rise","立ち上がり"],"上限":["Upper","上限"],"下降":["Fall","立ち下がり"],"下限":["Lower","下限"],"不限":["None","なし"],"主频":["Fundamental","基本周波数"],"余辉":["Persistence","残光"],"偏移":["Offset","オフセット"],"偏置":["Offset","オフセット"],"停止":["Stop","停止"],"光标":["Cursors","カーソル"],"全部":["All","すべて"],"其他":["Other","その他"],"分钟":["min","分"],"最近":["last","直近"],"刷入":["Flash","書き込む："],"单次":["Single","シングル"],"双轴":["Both","両方"],"可写":["Writable","書き込み可"],"合格":["Pass","合格"],"周期":["Period","周期"],"固件":["Firmware","ファームウェア"],"型号":["Model","型番"],"复位":["Reset","リセット"],"存为":["Save as","保存："],"导出":["Export","書き出し"],"小时":["h","時間"],"峰峰":["Pk-Pk","Pk-Pk"],"幅值":["Amplitude","振幅"],"幅度":["Amplitude","振幅"],"平均":["Mean","平均"],"底值":["Base","ベース"],"弹出":["eject","取り出し"],"截图":["Screenshot","スクリーンショット"],"接入":["Link","連携"],"推荐":["Recommended","おすすめ"],"改成":["set to","を"],"断开":["Disconnect","切断"],"方波":["Square","方形波"],"时基":["Timebase","時間軸"],"时间":["Time","時間"],"最大":["Max","最大"],"最小":["Min","最小"],"档位":["Range","レンジ"],"正常":["Normal","ノーマル"],"正弦":["Sine","正弦波"],"波形":["Waveform","波形"],"注意":["Caution","注意"],"测量":["Measure","測定"],"清空":["Clear","クリア"],"清除":["Clear","クリア"],"温度":["Temperature","温度"],"滚轮":["wheel","ホイール"],"版本":["Version","バージョン"],"电压":["Voltage","電圧"],"电容":["Capacitance","静電容量"],"电平":["Level","レベル"],"电量":["Battery","電池残量"],"电阻":["Resistance","抵抗"],"目标":["Target","ターゲット"],"磁盘":["Disk","ディスク"],"空格":["Space","Space"],"经典":["Classic","クラシック"],"统计":["Statistics","統計"],"自动":["Auto","自動"],"触发":["Trigger","トリガー"],"记录":["Record","記録"],"设备":["Device","デバイス"],"设置":["Settings","設定"],"读取":["Read","読み込み"],"趋势":["Trend","トレンド"],"载入":["Load","読み込み"],"过冲":["Overshoot","オーバーシュート"],"连接":["Connect","接続"],"通断":["Continuity","導通"],"配置":["config","設定"],"锯齿":["Sawtooth","のこぎり波"],"顶值":["Top","トップ"],"预冲":["Preshoot","プリシュート"],"频率":["Frequency","周波数"],"频谱":["Spectrum","スペクトル"],"，约":[", in about","、約"],"关":["Off","オフ"],"或":["or","または"],"是":["Yes","はい"],"点":["pts","点"],"秒":["s","秒"]};
  const LANGS = [["zh", "中文"], ["en", "English"], ["ja", "日本語"]];
  const RE = /[　-〿一-鿿＀-￯·…—「」（）]+(?:[ A-Za-z0-9.%/+\-:·…×±σ°µΩ]*[　-〿一-鿿＀-￯（）「」]+)*/g;
  const HAN = /[一-鿿]/;
  const ATTRS = ["title", "placeholder", "aria-label"];

  function loadLang() {
    try { const v = JSON.parse(localStorage.getItem("hk.lang")); if (LANGS.some((l) => l[0] === v)) return v; } catch (e) {}
    const n = (navigator.language || "").toLowerCase();
    return n.startsWith("zh") ? "zh" : n.startsWith("ja") ? "ja" : "en";
  }
  let lang = loadLang();

  function tr(s) {
    if (lang === "zh" || typeof s !== "string" || !HAN.test(s)) return s;
    const i = lang === "en" ? 0 : 1;
    return s.replace(RE, (m) => {
      const k = m.trim(), v = DICT[k];
      if (!HAN.test(k)) return m;
      if (v) return m.slice(0, m.indexOf(k)) + v[i] + m.slice(m.indexOf(k) + k.length);
      // Composed text such as "最近 2 分钟": translate each Chinese piece on its own.
      return m.replace(/[\u4e00-\u9fff\uff00-\uffef（）]+/g, (p) => (DICT[p] ? DICT[p][i] : p));
    });
  }
  window.hkT = tr;

  // node -> {orig, shown}; attrs: el -> {attr: {orig, shown}}
  const textState = new WeakMap(), attrState = new WeakMap();
  let busy = false;

  function doText(n) {
    const cur = n.nodeValue, st = textState.get(n);
    let orig = cur;
    if (st && cur === st.shown) orig = st.orig;           // our own write: keep original
    if (!HAN.test(orig) && !st) return;
    const shown = tr(orig);
    textState.set(n, { orig, shown });
    if (cur !== shown) n.nodeValue = shown;
  }
  function doAttrs(el) {
    let m = attrState.get(el);
    for (const a of ATTRS) {
      if (!el.hasAttribute || !el.hasAttribute(a)) continue;
      const cur = el.getAttribute(a), st = m && m[a];
      let orig = cur;
      if (st && cur === st.shown) orig = st.orig;
      if (!HAN.test(orig) && !st) continue;
      const shown = tr(orig);
      if (!m) { m = {}; attrState.set(el, m); }
      m[a] = { orig, shown };
      if (cur !== shown) el.setAttribute(a, shown);
    }
  }
  function walk(root) {
    if (!root) return;
    if (root.nodeType === 3) { doText(root); return; }
    if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
    if (root.nodeType === 1) {
      if (root.tagName === "SCRIPT" || root.tagName === "STYLE") return;
      doAttrs(root);
    }
    const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
    let n;
    while ((n = w.nextNode())) {
      if (n.nodeType === 3) {
        const p = n.parentNode;
        if (p && (p.tagName === "SCRIPT" || p.tagName === "STYLE")) continue;
        doText(n);
      } else doAttrs(n);
    }
  }
  function applyAll() {
    busy = true;
    try { walk(document.body); } finally { busy = false; }
    document.documentElement.lang = lang === "zh" ? "zh-CN" : lang;
    const sel = document.getElementById("langSel");
    if (sel) sel.value = lang;
  }
  new MutationObserver((muts) => {
    if (busy) return;
    busy = true;
    try {
      for (const m of muts) {
        if (m.type === "characterData") doText(m.target);
        else if (m.type === "attributes") doAttrs(m.target);
        else m.addedNodes.forEach(walk);
      }
    } finally { busy = false; }
  }).observe(document.documentElement, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ATTRS });

  // Canvas labels and browser dialogs are not DOM text.
  const ft = CanvasRenderingContext2D.prototype.fillText;
  CanvasRenderingContext2D.prototype.fillText = function (t, ...a) { return ft.call(this, tr(String(t)), ...a); };
  for (const f of ["alert", "confirm", "prompt"]) {
    const o = window[f];
    if (o) window[f] = (msg, ...a) => o.call(window, tr(String(msg)), ...a);
  }

  function setLang(l) {
    lang = l;
    try { localStorage.setItem("hk.lang", JSON.stringify(l)); } catch (e) {}
    fetch("/api/prefs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ lang: l }) }).catch(() => {});
    applyAll();
    window.dispatchEvent(new Event("resize")); // redraw canvases with new labels
  }
  window.hkSetLang = setLang;

  function buildSelector() {
    const conn = document.querySelector(".topbar .conn");
    if (!conn || document.getElementById("langSel")) return;
    const sel = document.createElement("select");
    sel.id = "langSel";
    sel.title = "Language / 语言 / 言語";
    for (const [v, label] of LANGS) { const o = document.createElement("option"); o.value = v; o.textContent = label; sel.appendChild(o); }
    sel.value = lang;
    sel.onchange = () => setLang(sel.value);
    conn.insertBefore(sel, conn.firstChild);
  }
  function start() {
    buildSelector();
    applyAll();
    // The server copy survives a reset WebView store; it wins if localStorage is empty.
    let hasLocal = false;
    try { hasLocal = localStorage.getItem("hk.lang") !== null; } catch (e) {}
    fetch("/api/prefs").then((r) => (r.ok ? r.json() : null)).then((p) => {
      if (!p || !p.lang || !LANGS.some((l) => l[0] === p.lang)) {
        if (hasLocal) fetch("/api/prefs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ lang }) }).catch(() => {});
        return;
      }
      if (!hasLocal && p.lang !== lang) setLang(p.lang);
      else if (hasLocal && p.lang !== lang) fetch("/api/prefs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ lang }) }).catch(() => {});
    }).catch(() => {});
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start); else start();
})();
