// Package meter speaks both protocols over one stream: stock binary frames
// (0xAF/0xDF) and opendm40 SCPI text lines / IEEE "#" blocks.
package meter

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"dm40studio/internal/proto"
)

var ErrClosed = errors.New("连接已断开")

// Reply is one SCPI response: a text line or a definite-length block.
type Reply struct {
	Text  string
	Block []byte
	IsBlk bool
}

type Client struct {
	rw     io.ReadWriteCloser
	mu     sync.Mutex // one request in flight
	frames chan proto.Frame
	texts  chan Reply
	done   chan struct{}
	err    error
	DevID  uint16
}

func New(rw io.ReadWriteCloser) *Client {
	c := &Client{rw: rw, frames: make(chan proto.Frame, 16), texts: make(chan Reply, 16),
		done: make(chan struct{}), DevID: proto.DevDM40}
	go c.readLoop()
	return c
}

func (c *Client) Done() <-chan struct{} { return c.done }
func (c *Client) Err() error            { return c.err }
func (c *Client) Close() error          { return c.rw.Close() }

func push[T any](ch chan T, v T) {
	select {
	case ch <- v:
	default: // nobody waiting: drop the oldest
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- v:
		default:
		}
	}
}

func (c *Client) readLoop() {
	defer close(c.done)
	r := bufio.NewReaderSize(c.rw, 8192)
	var line []byte
	fail := func(err error) { c.err = err; c.rw.Close() }
	for {
		b, err := r.ReadByte()
		if err != nil {
			fail(err)
			return
		}
		if len(line) == 0 {
			switch {
			case b == proto.FlagRX:
				hdr := make([]byte, 4)
				if _, err := io.ReadFull(r, hdr); err != nil {
					fail(err)
					return
				}
				body := make([]byte, int(hdr[3])+1)
				if _, err := io.ReadFull(r, body); err != nil {
					fail(err)
					return
				}
				raw := append(append([]byte{b}, hdr...), body...)
				if proto.Checksum(raw[:len(raw)-1]) != raw[len(raw)-1] {
					continue // corrupted frame
				}
				push(c.frames, proto.Frame{Dev: uint16(hdr[0]) | uint16(hdr[1])<<8, Func: hdr[2], Data: body[:len(body)-1]})
				continue
			case b == 0 || b == '\r' || b == '\n':
				continue
			case b == '#':
				nd, err := r.ReadByte()
				if err != nil {
					fail(err)
					return
				}
				n := int(nd - '0')
				if n < 0 || n > 9 {
					continue
				}
				ln := make([]byte, n)
				if _, err := io.ReadFull(r, ln); err != nil {
					fail(err)
					return
				}
				size, _ := strconv.Atoi(string(ln))
				blk := make([]byte, size)
				if _, err := io.ReadFull(r, blk); err != nil {
					fail(err)
					return
				}
				push(c.texts, Reply{Block: blk, IsBlk: true})
				continue
			}
		}
		if b == '\n' {
			push(c.texts, Reply{Text: strings.TrimRight(string(line), "\r")})
			line = line[:0]
			continue
		}
		if len(line) < 4096 {
			line = append(line, b)
		}
	}
}

func drain[T any](ch chan T) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

// Binary sends a stock frame and waits for the reply with the same function code.
func (c *Client) Binary(fn byte, data []byte, dev *uint16, timeout time.Duration) (proto.Frame, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	drain(c.frames)
	d := c.DevID
	if dev != nil {
		d = *dev
	}
	if _, err := c.rw.Write(proto.BuildFrame(d, fn, data)); err != nil {
		return proto.Frame{}, err
	}
	deadline := time.After(timeout)
	for {
		select {
		case f := <-c.frames:
			if f.Func == fn {
				return f, nil
			}
		case <-deadline:
			return proto.Frame{}, fmt.Errorf("命令 0x%02x 无应答", fn)
		case <-c.done:
			return proto.Frame{}, ErrClosed
		}
	}
}

// Query sends one SCPI line and returns its reply.
func (c *Client) Query(cmd string, timeout time.Duration) (Reply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queryLocked(cmd, timeout)
}

func (c *Client) queryLocked(cmd string, timeout time.Duration) (Reply, error) {
	if err := c.sendLocked(cmd); err != nil {
		return Reply{}, err
	}
	select {
	case r := <-c.texts:
		return r, nil
	case <-time.After(timeout):
		return Reply{}, fmt.Errorf("%q 无应答", cmd)
	case <-c.done:
		return Reply{}, ErrClosed
	}
}

func (c *Client) sendLocked(cmd string) error {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" || cmd[0] == proto.FlagTX {
		return errors.New("empty/invalid command")
	}
	drain(c.texts)
	_, err := c.rw.Write([]byte(cmd + "\n"))
	return err
}

// Command sends a non-query SCPI command and checks SYST:ERR?.
func (c *Client) Command(cmd string, timeout time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.sendLocked(cmd); err != nil {
		return err
	}
	time.Sleep(20 * time.Millisecond)
	r, err := c.queryLocked("SYST:ERR?", timeout)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(strings.TrimSpace(r.Text), "0") && !strings.HasPrefix(strings.TrimSpace(r.Text), "+0") {
		return fmt.Errorf("%s: %s", cmd, r.Text)
	}
	return nil
}

// DrainBanner discards whatever the BT module prints right after connecting.
func (c *Client) DrainBanner(d time.Duration) {
	time.Sleep(d)
	drain(c.texts)
	drain(c.frames)
}
