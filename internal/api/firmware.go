package api

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type fwFile struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Expected string `json:"expected"`
	OK       bool   `json:"ok"`
	Title    string `json:"title"`
	Desc     string `json:"desc"`
	Scope    bool   `json:"scope"` // enables oscilloscope over Bluetooth
}

var fwInfo = []struct {
	prefix, title, desc string
	scope               bool
}{
	{"opendm40-v", "OpenDM40 中文版", "xingyan4117-sketch/OpenDM40-Chinese，基于 opendm40 上游固件的简体中文版本。支持蓝牙 SCPI，示波器、信号发生器都能用。", true},
	{"dm40_opendm40_v", "opendm40 上游英文版", "opendm40/opendm40 官方发布的英文版本，蓝牙协议和中文版相同。", true},
	{"dm40_v_2_6", "正点原子原厂 V2.6", "用来刷回原厂固件。原厂固件的蓝牙只能读万用表。", false},
}

// firmwareDir is <exe dir>/firmware.
func firmwareDir() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "firmware")
}

func sha256File(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func listFirmware() map[string]any {
	dir := firmwareDir()
	want := map[string]string{}
	if f, err := os.Open(filepath.Join(dir, "SHA256SUMS.txt")); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if fs := strings.Fields(sc.Text()); len(fs) == 2 {
				want[strings.TrimPrefix(fs[1], "*")] = strings.ToLower(fs[0])
			}
		}
		f.Close()
	}
	files := []fwFile{}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
			continue
		}
		sum, n, err := sha256File(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		ff := fwFile{Name: e.Name(), Size: n, SHA256: sum, Expected: want[e.Name()]}
		ff.OK = ff.Expected != "" && ff.Expected == sum
		for _, i := range fwInfo {
			if strings.HasPrefix(e.Name(), i.prefix) {
				ff.Title, ff.Desc, ff.Scope = i.title, i.desc, i.scope
				break
			}
		}
		files = append(files, ff)
	}
	order := func(f fwFile) int {
		for i, x := range fwInfo {
			if strings.HasPrefix(f.Name, x.prefix) {
				return i
			}
		}
		return 99
	}
	sort.SliceStable(files, func(a, b int) bool { return order(files[a]) < order(files[b]) })
	return map[string]any{"dir": dir, "files": files}
}

func openFolder(p string) error { return exec.Command("explorer.exe", p).Start() }
