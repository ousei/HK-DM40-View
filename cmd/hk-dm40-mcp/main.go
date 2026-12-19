// Command hk-dm40-mcp is the MCP stdio server for AI clients.
//
// It is a separate binary from HK-DM40-View on purpose: it talks to the
// running app only through the local HTTP API and must never import the
// Bluetooth stack. Importing tinygo.org/x/bluetooth creates a CoreBluetooth
// manager at process start; on macOS that is charged to the *responsible*
// process (the AI client that spawned us), which has no Bluetooth usage
// description, so TCC kills the process with SIGABRT within a second.
//
// When no app instance is running, it starts one through the OS
// (open -a on macOS) so the app itself owns the Bluetooth permission.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"dm40studio/internal/apiclient"
	"dm40studio/internal/mcp"
)

const version = "0.1-mac"

func main() {
	port := flag.Int("port", apiclient.DefaultPort, "HK-DM40-View 本地 API 端口")
	app := flag.String("app", defaultApp, "未运行时用来启动的 HK-DM40-View（macOS: .app 路径或名称）")
	noLaunch := flag.Bool("no-launch", false, "不自动启动 HK-DM40-View")
	flag.Parse()

	c := apiclient.NewClient(*port)
	var mu sync.Mutex
	ensure := func() error {
		mu.Lock()
		defer mu.Unlock()
		if c.Alive() {
			return nil
		}
		if *noLaunch {
			return errors.New("HK-DM40-View 未运行（请先打开 App）")
		}
		if err := launch(*app, *port); err != nil {
			return fmt.Errorf("无法启动 HK-DM40-View: %w", err)
		}
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if c.Alive() {
				return nil
			}
			time.Sleep(300 * time.Millisecond)
		}
		return errors.New("已启动 HK-DM40-View，但本地 API 15 秒内没有响应")
	}

	if err := mcp.Serve(c, version, ensure); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
