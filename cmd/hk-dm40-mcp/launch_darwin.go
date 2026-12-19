//go:build darwin

package main

import (
	"os/exec"
	"strconv"
)

const defaultApp = "HK-DM40-View"

// launch starts a headless app instance through LaunchServices, so the app
// (not the AI client) is the responsible process for Bluetooth access.
// -g: don't bring to front; -n: new instance (only called when none is serving).
func launch(app string, port int) error {
	return exec.Command("open", "-g", "-n", "-a", app, "--args",
		"-port", strconv.Itoa(port), "serve").Run()
}
