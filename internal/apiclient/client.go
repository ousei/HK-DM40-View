// Package apiclient is the HTTP client for the local HK-DM40-View API.
// It must stay free of the engine/link packages so that tools built on it
// (the standalone MCP server) never link CoreBluetooth.
package apiclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultPort is the local API port.
const DefaultPort = 8740

type Client struct {
	Base string
	HTTP *http.Client
}

func NewClient(port int) *Client {
	return &Client{Base: fmt.Sprintf("http://127.0.0.1:%d", port), HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) Alive() bool {
	hc := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := hc.Get(c.Base + "/api/status")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func (c *Client) do(method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.Base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out == nil {
		return nil
	}
	if raw, ok := out.(*json.RawMessage); ok {
		*raw = data
		return nil
	}
	return json.Unmarshal(data, out)
}

func (c *Client) Get(path string, out any) error        { return c.do("GET", path, nil, out) }
func (c *Client) Post(path string, body, out any) error { return c.do("POST", path, body, out) }
func (c *Client) Delete(path string, out any) error     { return c.do("DELETE", path, nil, out) }

// Events streams SSE events (type, raw json data) until ctx ends.
func (c *Client) Events(ctx context.Context, scope bool, fn func(typ string, data json.RawMessage) bool) error {
	u := c.Base + "/api/events"
	if scope {
		u += "?scope=1"
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal([]byte(line[6:]), &ev) == nil && !fn(ev.Type, ev.Data) {
			return nil
		}
	}
	return sc.Err()
}
