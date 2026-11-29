package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"dm40studio/internal/api"
)

func fatalBox(msg string) {
	t, _ := windows.UTF16PtrFromString("HK-DM40-View")
	m, _ := windows.UTF16PtrFromString(msg)
	windows.MessageBox(0, m, t, windows.MB_ICONERROR|windows.MB_OK)
}

func runGUI(ctx context.Context, o *opts) error {
	c := api.NewClient(o.port)
	if !c.Alive() { // otherwise reuse the running instance (serve / another window)
		if _, _, err := startLocal(ctx, o); err != nil {
			return err
		}
	}
	data := ""
	if d, err := os.UserCacheDir(); err == nil {
		data = filepath.Join(d, "HK-DM40-View", "webview")
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  data,
		WindowOptions: webview2.WindowOptions{
			Title: "HK-DM40-View", Width: 1440, Height: 900, Center: true, IconId: 1,
		},
	})
	if w == nil {
		return fmt.Errorf("无法创建 WebView2 窗口，请安装 Microsoft Edge WebView2 Runtime；也可以用浏览器打开 http://127.0.0.1:%d", o.port)
	}
	defer w.Destroy()
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d/#%s", o.port, o.tab))
	w.Run()
	return nil
}
