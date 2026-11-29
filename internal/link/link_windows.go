// Package link opens the byte stream to the meter: a classic-Bluetooth RFCOMM
// socket (Winsock AF_BTH, no virtual COM port needed) or a serial port.
package link

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"go.bug.st/serial"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	afBTH          = 32
	bthprotoRFCOMM = 3
)

var (
	ws2      = windows.NewLazySystemDLL("ws2_32.dll")
	pConnect = ws2.NewProc("connect")
	pSend    = ws2.NewProc("send")
	pRecv    = ws2.NewProc("recv")
	wsaOnce  sync.Once
	sppGUID  = windows.GUID{Data1: 0x00001101, Data2: 0, Data3: 0x1000, Data4: [8]byte{0x80, 0, 0, 0x80, 0x5f, 0x9b, 0x34, 0xfb}}
)

type Device struct {
	Target  string `json:"target"` // what Open() accepts
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Kind    string `json:"kind"` // bt | serial
	Likely  bool   `json:"likely_dm40"`
}

// List returns paired classic-BT devices (from the registry) and serial ports.
func List() []Device {
	var out []Device
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\BTHPORT\Parameters\Devices`, registry.READ)
	if err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		seen := map[string]bool{} // phones/tablets leave dozens of random-address entries
		for _, mac := range names {
			sk, err := registry.OpenKey(k, mac, registry.READ)
			if err != nil {
				continue
			}
			b, _, err := sk.GetBinaryValue("Name")
			sk.Close()
			if err != nil {
				continue
			}
			name := strings.TrimRight(string(b), "\x00")
			up := strings.ToUpper(name)
			if seen[name] && !strings.Contains(up, "DM40") {
				continue
			}
			seen[name] = true
			out = append(out, Device{Target: "bt:" + mac, Name: name, Address: fmtMAC(mac), Kind: "bt",
				Likely: strings.Contains(up, "DM40")})
		}
		k.Close()
	}
	if ports, err := serial.GetPortsList(); err == nil {
		for _, p := range ports {
			out = append(out, Device{Target: p, Name: p, Kind: "serial"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Likely != out[j].Likely {
			return out[i].Likely
		}
		return out[i].Kind == "bt" && out[j].Kind != "bt"
	})
	return out
}

func fmtMAC(h string) string {
	var p []string
	for i := 0; i+1 < len(h); i += 2 {
		p = append(p, strings.ToUpper(h[i:i+2]))
	}
	return strings.Join(p, ":")
}

// Resolve turns "auto" / "" into a concrete target.
func Resolve(target string) (string, error) {
	if target != "" && target != "auto" {
		return target, nil
	}
	for _, d := range List() {
		if d.Kind == "bt" && d.Likely {
			return d.Target, nil
		}
	}
	return "", errors.New("没有找到已配对的 DM40 (经典蓝牙 SPP 名称一般为 C-1-ATK-DM40-CALI)，请先在 Windows 蓝牙设置里配对")
}

// Open connects to "bt:<mac>", "<mac>", or "COMx".
func Open(target string, timeout time.Duration) (io.ReadWriteCloser, error) {
	t := strings.TrimSpace(target)
	if t == "sim" {
		return openSim(), nil
	}
	if strings.HasPrefix(strings.ToUpper(t), "COM") {
		p, err := serial.Open(t, &serial.Mode{BaudRate: 115200})
		if err != nil {
			return nil, err
		}
		_ = p.SetReadTimeout(serial.NoTimeout)
		return p, nil
	}
	t = strings.TrimPrefix(t, "bt:")
	t = strings.NewReplacer(":", "", "-", "").Replace(t)
	addr, err := strconv.ParseUint(t, 16, 64)
	if err != nil || len(t) != 12 {
		return nil, fmt.Errorf("无效的蓝牙地址 %q", target)
	}
	c, err := dialRFCOMM(addr, 0, timeout) // SDP lookup of the SPP service
	if err != nil {
		var e2 error
		if c, e2 = dialRFCOMM(addr, 1, timeout); e2 != nil { // fall back to channel 1
			return nil, err
		}
	}
	return c, nil
}

type rfcomm struct {
	s    windows.Handle
	once sync.Once
}

func dialRFCOMM(addr uint64, port uint32, timeout time.Duration) (*rfcomm, error) {
	var werr error
	wsaOnce.Do(func() {
		var d windows.WSAData
		werr = windows.WSAStartup(uint32(0x0202), &d)
	})
	if werr != nil {
		return nil, werr
	}
	s, err := windows.Socket(afBTH, windows.SOCK_STREAM, bthprotoRFCOMM)
	if err != nil {
		return nil, fmt.Errorf("创建蓝牙套接字失败 (电脑蓝牙是否已打开?): %w", err)
	}
	var sa [30]byte // SOCKADDR_BTH, packed
	binary.LittleEndian.PutUint16(sa[0:], afBTH)
	binary.LittleEndian.PutUint64(sa[2:], addr)
	binary.LittleEndian.PutUint32(sa[10:], sppGUID.Data1)
	binary.LittleEndian.PutUint16(sa[14:], sppGUID.Data2)
	binary.LittleEndian.PutUint16(sa[16:], sppGUID.Data3)
	copy(sa[18:26], sppGUID.Data4[:])
	binary.LittleEndian.PutUint32(sa[26:], port)

	done := make(chan error, 1)
	go func() {
		r, _, e := pConnect.Call(uintptr(s), uintptr(unsafe.Pointer(&sa[0])), uintptr(len(sa)))
		if int32(r) != 0 {
			done <- fmt.Errorf("蓝牙连接失败 (表是否开机、蓝牙是否开启、手机APP是否已断开): %v", e)
			return
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			windows.Closesocket(s)
			return nil, err
		}
	case <-time.After(timeout):
		windows.Closesocket(s)
		return nil, errors.New("蓝牙连接超时 (表是否开机、蓝牙是否开启、手机APP是否已断开)")
	}
	return &rfcomm{s: s}, nil
}

func (c *rfcomm) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	r, _, e := pRecv.Call(uintptr(c.s), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), 0)
	n := int32(r)
	if n == 0 {
		return 0, io.EOF
	}
	if n < 0 {
		return 0, fmt.Errorf("蓝牙读取失败: %v", e)
	}
	return int(n), nil
}

func (c *rfcomm) Write(p []byte) (int, error) {
	total := 0
	for total < len(p) {
		r, _, e := pSend.Call(uintptr(c.s), uintptr(unsafe.Pointer(&p[total])), uintptr(len(p)-total), 0)
		n := int32(r)
		if n <= 0 {
			return total, fmt.Errorf("蓝牙发送失败: %v", e)
		}
		total += int(n)
	}
	return total, nil
}

func (c *rfcomm) Close() error {
	var err error
	c.once.Do(func() { err = windows.Closesocket(c.s) })
	return err
}
