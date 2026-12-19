//go:build !darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

const defaultApp = "hkdm40"

// launch starts "<app> serve" detached; a bare name is looked up next to
// this executable first, then on PATH.
func launch(app string, port int) error {
	if !filepath.IsAbs(app) {
		if exe, err := os.Executable(); err == nil {
			for _, n := range []string{app, app + ".exe"} {
				p := filepath.Join(filepath.Dir(exe), n)
				if _, err := os.Stat(p); err == nil {
					app = p
					break
				}
			}
		}
	}
	cmd := exec.Command(app, "-port", strconv.Itoa(port), "serve")
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
