# HK-DM40-View

正点原子（Alientek）DM40 万用表的电脑端上位机：经典蓝牙连接，提供万用表 + 示波器 + 信号源界面、命令行，以及给 AI 用的 MCP 接口。
Go 编写，单个 exe，免安装。

![示波器（经典主题，双视图 + 光标）](docs/scope-classic.png)

| 万用表（经典主题，限值比较） | 万用表（DM40 主题，直方图） |
|---|---|
| ![](docs/dmm-classic.png) | ![](docs/dmm-dm40.png) |

## 下载

到 [Releases](../../releases) 下载最新的 `HK-DM40-View-vX.Y.Z-windows-x64.zip`，解压即可使用。需要 Windows 10/11 和 WebView2 运行库（Win11 自带）。

| 文件 | 用途 |
|---|---|
| `HK-DM40-View.exe` | 图形界面，双击运行 |
| `hkdm40.exe` | 命令行和 MCP 服务器（同一份代码，控制台版本） |
| `hk-dm40-mcp.exe` | 独立的轻量 MCP 服务器（不含蓝牙，只通过本机 API 访问，需要时自动启动 `hkdm40 serve`） |
| `firmware\` | opendm40 固件包（含 SHA256 校验值）和刷机说明 |

## 功能

- **万用表**
  - 大字读数、量程条、HOLD / REL，12 个档位一键切换
  - 统计（最小、最大、平均、σ、峰峰值），趋势图，直方图
  - 限值比较：PASS / HI / LO 判定和计数，可设 ±3σ
  - CSV 记录，采样间隔 0.1–10 s
  - **仿原机蜂鸣**：按键音、档位切换音、通断蜂鸣、超限报警，可静音
  - **键盘操作**：空格切换下一档，Shift+空格切换上一档，`1`–`0` `-` `=` 直接选档，`H` 保持，`R` 相对值，`Esc` 清除，`M` 静音
- **示波器**（需要 opendm40 固件）
  - 实时波形：RUN / STOP / SINGLE / AUTO，时基、档位、耦合、偏移、触发全部可调
  - 21 项自动测量（含上升/下降时间、过冲、占空比、FFT 主频、THD），可开测量统计
  - FFT 频谱和双视图，时间/电压光标，参考波形 REF，导出 CSV / PNG
- **信号源**：正弦、方波、三角波、锯齿波，带波形预览和输出开关
- **固件页**：显示设备信息，校验固件包，附刷机步骤
- **两套主题**："经典"和仿 OpenDM40 机身界面的"DM40"
- **AI 接入**：MCP 服务器，提供 12 个工具，可读取读数、统计、波形、测量和频谱，也能控制档位、示波器和信号源

## 连接方式

DM40 的蓝牙是双模的：手机 APP 用 BLE（`DM40A`），电脑用经典蓝牙 SPP（`C-1-ATK-DM40-CALI`）。

1. 在 Windows「蓝牙和其他设备」里配对 `C-1-ATK-DM40-CALI`。程序直接用 RFCOMM 连接，不需要 COM 口。
2. 断开手机 APP，同一时间只能有一个连接。
3. 运行 `HK-DM40-View.exe`。默认是"自动"模式，会连接第一个已配对的 DM40。

## 固件

| 固件 | 万用表 | 示波器 / 信号源 |
|---|---|---|
| 原厂 V2.6 | ✓ | ✗（蓝牙协议里没有波形数据） |
| [opendm40](https://github.com/opendm40/opendm40) | ✓ | ✓ |
| [OpenDM40 中文版](https://github.com/xingyan4117-sketch/OpenDM40-Chinese) | ✓ | ✓ |

- 程序连接后会自动识别固件。
- 表上的界面不会跟着软件切换。opendm40 出于安全考虑，禁止通过蓝牙模拟按键，所以做不到。但示波器在后台照常采集；打开示波器页时，程序会把供电切到 `SYST:RAIL BOTH`，保证示波器前端有电。
- 刷机步骤见软件的"固件"页。刷第三方固件的风险请自行承担。原厂固件请到正点原子官方渠道获取。

## 命令行

```bat
hkdm40 devices | status | read | watch -seconds 60 -csv log.csv | stats -seconds 30
hkdm40 hold on | rel off | reset | gear vac
hkdm40 scope                         :: 设置、测量、频谱，并用字符画出波形
hkdm40 scope-set timebase=1e-3 vdiv=0.5 coupling=AC trig_level=0.3 action=single
hkdm40 gen function=SQU freq=1000 vpp=2 duty=30 output=on
hkdm40 scpi "MEAS:VOLT:AC?"
hkdm40 -target sim serve             :: 内置模拟设备，没有表也能试用
```

## AI / MCP

```bat
claude mcp add dm40 -- "C:\path\to\hkdm40.exe" mcp
```

macOS 请改用独立的 `hk-dm40-mcp`，不要直接用 App 里的 `HK-DM40-View mcp`：

```bash
go build -trimpath -ldflags "-s -w" -o ~/.local/bin/hk-dm40-mcp ./cmd/hk-dm40-mcp
claude mcp add -s user dm40 -- ~/.local/bin/hk-dm40-mcp
```

原因：主程序链接了蓝牙库，进程一启动就会创建 CoreBluetooth 管理器。macOS 把蓝牙权限算在“负责进程”（启动它的 AI 客户端）头上，而客户端没有蓝牙用途说明，系统会在 1 秒内以 SIGABRT 杀掉进程并弹出崩溃报告。`hk-dm40-mcp` 不链接蓝牙，只通过 `127.0.0.1:8740` 调用；App 没在运行时用 `open -a HK-DM40-View --args serve` 在后台启动它，蓝牙权限由 App 自己承担。参数：`-port`、`-app`（App 名称或路径）、`-no-launch`。

提供 12 个工具：

- 万用表：`dm40_read`、`dm40_sample`、`dm40_stats`、`dm40_history`、`dm40_dmm_control`
- 示波器：`dm40_scope_capture`、`dm40_scope_measure`、`dm40_scope_configure`
- 其他：`dm40_generator`、`dm40_scpi`、`dm40_status`、`dm40_connect`

图形界面、`serve` 和 `mcp` 共用同一个蓝牙连接。本机 API 地址是 `127.0.0.1:8740`，只允许本机访问。

## 从源码编译

需要 Go 1.27 及以上版本（不需要 cgo）。

```bat
go install github.com/tc-hib/go-winres@v0.3.3   :: 可选，用来嵌入图标和版本信息
build.bat
```

代码结构：

| 目录 | 内容 |
|---|---|
| `internal/link` | Winsock RFCOMM、串口、模拟设备 |
| `internal/meter` | 在一条字节流上同时解析二进制帧和 SCPI |
| `internal/proto` | 原厂协议和 SCPI 的编解码 |
| `internal/analysis` | 波形测量和 FFT |
| `internal/engine` | 连接管理、轮询、历史数据 |
| `internal/api` | HTTP、SSE 和内嵌网页界面 |
| `internal/apiclient` | 本机 API 的 HTTP 客户端（不依赖蓝牙） |
| `internal/mcp` | MCP 服务器 |
| `cmd/hk-dm40-mcp` | 独立 MCP 可执行文件 |

## 致谢与声明

- [opendm40](https://github.com/opendm40/opendm40)：开源 DM40 固件（MIT），提供了 SCPI 和波形接口。
- [OpenDM40-Chinese](https://github.com/xingyan4117-sketch/OpenDM40-Chinese)：opendm40 的简体中文版本（MIT）。"DM40"主题的配色参考了它的界面。
- 本项目与正点原子（Alientek）没有关联。"DM40"是正点原子的产品名。

## 许可证

[MIT](LICENSE)
