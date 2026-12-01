//go:build darwin

package link

// BLE transport for macOS. The DM40's BLE side (name "DM40A/B/C", service
// 0xFFF0, notify 0xFFF1, write 0xFFF3) carries the same AF/DF binary frames as
// the classic-Bluetooth SPP link, so the engine can use it unchanged.

import (
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

var (
	bleEnableMu sync.Mutex
	bleEnabled  bool
	uuidSvc     = bluetooth.New16BitUUID(0xFFF0)
	uuidNotify  = bluetooth.New16BitUUID(0xFFF1)
	uuidWrite   = bluetooth.New16BitUUID(0xFFF3)
)

type bleConn struct {
	dev   bluetooth.Device
	write bluetooth.DeviceCharacteristic
	pr    *io.PipeReader
	pw    *io.PipeWriter
	rx    chan []byte
	once  sync.Once
}

func (c *bleConn) Read(p []byte) (int, error) { return c.pr.Read(p) }

func (c *bleConn) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 { // stay under the default 20-byte ATT payload
		n := len(p)
		if n > 20 {
			n = 20
		}
		if _, err := c.write.WriteWithoutResponse(p[:n]); err != nil {
			if _, err2 := c.write.Write(p[:n]); err2 != nil {
				return 0, err
			}
		}
		p = p[n:]
	}
	return total, nil
}

func (c *bleConn) Close() error {
	c.once.Do(func() {
		close(c.rx)
		done := make(chan struct{})
		go func() { _ = c.dev.Disconnect(); close(done) }()
		select { // CoreBluetooth may never call back; don't hang shutdown
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})
	return nil
}

// openBLE scans for a DM40 (or the given CoreBluetooth identifier) and connects.
func openBLE(want string, timeout time.Duration) (io.ReadWriteCloser, error) {
	adapter := bluetooth.DefaultAdapter
	// Retry Enable on every attempt: the first one can time out while macOS
	// is still showing the Bluetooth permission prompt.
	bleEnableMu.Lock()
	if !bleEnabled {
		if err := adapter.Enable(); err != nil {
			bleEnableMu.Unlock()
			return nil, err
		}
		bleEnabled = true
	}
	bleEnableMu.Unlock()
	want = strings.ToUpper(strings.TrimSpace(want))
	found := make(chan bluetooth.ScanResult, 1)
	go func() {
		_ = adapter.Scan(func(a *bluetooth.Adapter, r bluetooth.ScanResult) {
			name := strings.ToUpper(r.LocalName())
			id := strings.ToUpper(r.Address.String())
			if (want != "" && id == want) || (want == "" && strings.Contains(name, "DM40")) {
				select {
				case found <- r:
				default:
				}
				_ = a.StopScan()
			}
		})
	}()
	var r bluetooth.ScanResult
	select {
	case r = <-found:
	case <-time.After(timeout):
		_ = adapter.StopScan()
		return nil, errors.New("蓝牙(BLE)扫描超时：没有找到 DM40，请确认表已开机、蓝牙已打开，且手机 App 等已断开")
	}
	dev, err := adapter.Connect(r.Address, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, err
	}
	svcs, err := dev.DiscoverServices([]bluetooth.UUID{uuidSvc})
	if err != nil || len(svcs) == 0 {
		_ = dev.Disconnect()
		return nil, errors.New("DM40 BLE 服务 FFF0 未找到")
	}
	chars, err := svcs[0].DiscoverCharacteristics([]bluetooth.UUID{uuidNotify, uuidWrite})
	if err != nil {
		_ = dev.Disconnect()
		return nil, err
	}
	c := &bleConn{dev: dev}
	c.pr, c.pw = io.Pipe()
	c.rx = make(chan []byte, 1024)
	go func() { // single writer keeps notification order
		for b := range c.rx {
			if _, err := c.pw.Write(b); err != nil {
				break
			}
		}
		_ = c.pw.Close()
	}()
	var notify *bluetooth.DeviceCharacteristic
	for i := range chars {
		switch chars[i].UUID() {
		case uuidNotify:
			notify = &chars[i]
		case uuidWrite:
			c.write = chars[i]
		}
	}
	if notify == nil || c.write.UUID() != uuidWrite {
		_ = dev.Disconnect()
		return nil, errors.New("DM40 BLE 特征 FFF1/FFF3 未找到")
	}
	if err := notify.EnableNotifications(func(buf []byte) {
		b := append([]byte(nil), buf...)
		defer func() { _ = recover() }() // rx may be closed during shutdown
		select {
		case c.rx <- b:
		default: // reader stalled: drop rather than block CoreBluetooth
		}
	}); err != nil {
		_ = dev.Disconnect()
		return nil, err
	}
	return c, nil
}
