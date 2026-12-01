//go:build darwin

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	webview "github.com/webview/webview_go"

	"dm40studio/internal/api"
)

func fatalBox(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	_ = exec.Command("osascript", "-e",
		fmt.Sprintf("display alert %q message %q as critical", "HK-DM40-View", msg)).Run()
}

func runGUI(ctx context.Context, o *opts) error {
	c := api.NewClient(o.port)
	if !c.Alive() { // otherwise reuse the running instance (serve / another window)
		if _, _, err := startLocal(ctx, o); err != nil {
			return err
		}
	}
	w := webview.New(false)
	if w == nil {
		return fmt.Errorf("无法创建窗口；也可以用浏览器打开 http://127.0.0.1:%d", o.port)
	}
	defer w.Destroy()
	w.SetTitle("HK-DM40-View")
	w.SetSize(1440, 900, webview.HintNone)
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d/#%s", o.port, o.tab))
	w.Run()
	return nil
}
