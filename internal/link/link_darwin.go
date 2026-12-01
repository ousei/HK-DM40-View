//go:build darwin

// Package link (macOS): a paired classic-Bluetooth SPP device shows up as a
// serial port /dev/cu.<name> (e.g. /dev/cu.C-1-ATK-DM40-CALI), so the meter
// is opened through go.bug.st/serial instead of a Winsock RFCOMM socket.
package link

import (
	"errors"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.bug.st/serial"
)

type Device struct {
	Target  string `json:"target"` // what Open() accepts
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Kind    string `json:"kind"` // ble | bt | serial
	Likely  bool   `json:"likely_dm40"`
}

func isDM40(name string) bool {
	up := strings.ToUpper(name)
	return strings.Contains(up, "DM40") || strings.Contains(up, "ATK")
}

// List returns /dev/cu.* ports; Bluetooth SPP ports of a paired DM40 come first.
func List() []Device {
	// BLE is listed first: on stock firmware the SPP port may open but stay silent.
	out := []Device{{Target: "ble", Name: "DM40 (蓝牙 BLE，自动搜索)", Kind: "ble", Likely: true}}
	ports, _ := serial.GetPortsList()
	for _, p := range ports {
		if !strings.HasPrefix(p, "/dev/cu.") { // tty.* blocks on carrier detect
			continue
		}
		name := strings.TrimPrefix(filepath.Base(p), "cu.")
		if name == "Bluetooth-Incoming-Port" || name == "debug-console" {
			continue
		}
		kind := "serial"
		if !strings.HasPrefix(name, "usb") {
			kind = "bt"
		}
		out = append(out, Device{Target: p, Name: name, Kind: kind, Likely: isDM40(name)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Likely != out[j].Likely {
			return out[i].Likely
		}
		rank := map[string]int{"ble": 0, "bt": 1, "serial": 2}
		return rank[out[i].Kind] < rank[out[j].Kind]
	})
	return out
}

// Resolve turns "auto" / "" into a concrete target.
func Resolve(target string) (string, error) {
	if target != "" && target != "auto" {
		return target, nil
	}
	for _, d := range List() {
		if d.Likely {
			return d.Target, nil
		}
	}
	return "", errors.New("没有找到已配对的 DM40：请在「系统设置 → 蓝牙」里配对 C-1-ATK-DM40-CALI，配对后会出现 /dev/cu.C-1-ATK-DM40-CALI")
}

// Open connects to "sim", a /dev/cu.* path, or a bare port name.
func Open(target string, timeout time.Duration) (io.ReadWriteCloser, error) {
	t := strings.TrimSpace(target)
	if t == "sim" {
		return openSim(), nil
	}
	if t == "ble" || strings.HasPrefix(t, "ble:") {
		return openBLE(strings.TrimPrefix(strings.TrimPrefix(t, "ble"), ":"), timeout)
	}
	if !strings.HasPrefix(t, "/dev/") {
		t = "/dev/cu." + strings.TrimPrefix(t, "cu.")
	}
	type res struct {
		p   serial.Port
		err error
	}
	ch := make(chan res, 1)
	go func() { // opening an SPP port blocks while macOS connects the device
		p, err := serial.Open(t, &serial.Mode{BaudRate: 115200})
		ch <- res{p, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			return nil, r.err
		}
		_ = r.p.SetReadTimeout(serial.NoTimeout)
		return r.p, nil
	case <-time.After(timeout):
		go func() {
			if r := <-ch; r.p != nil {
				r.p.Close()
			}
		}()
		return nil, errors.New("连接 " + t + " 超时：请确认 DM40 已开机、蓝牙已打开，且没有被手机或其他程序占用")
	}
}
