package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "golang.org/x/image/bmp"  // registers the bmp decoder
	_ "golang.org/x/image/webp" // registers the webp decoder

	"github.com/egoist/mygo/ui"
)

// Settings persistence (D 2026-12-06 round 5): every field of the
// settings panel lives in ~/.config/gpu-hud-mygo/config.json. The view
// diffs the settings against the last saved copy each frame and, when
// anything changed, writes the file ~500 ms later — a debounce that
// survives slider drags and typed text alike. addRemote is a draft
// input and stays out of the file.

const saveDebounce = 500 * time.Millisecond

func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "gpu-hud-mygo"), nil
}

func configPath() (string, error) {
	d, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.json"), nil
}

// settingsJSON is the on-disk shape of settings: exported mirror with
// JSON tags, colours as "#rrggbbaa" strings.
type settingsJSON struct {
	DarkMode     bool               `json:"darkMode"`
	Language     string             `json:"language"`
	WinOpacity   float64            `json:"winOpacity"`
	BgOpacity    float64            `json:"bgOpacity"`
	BgColor      string             `json:"bgColor"`
	Accent       string             `json:"accent"`
	FontSize     float64            `json:"fontSize"`
	ImagePath    string             `json:"imagePath"`
	ImageMode    string             `json:"imageMode"`
	ImageScale   float64            `json:"imageScale"`
	ImageOpacity float64            `json:"imageOpacity"`
	AlwaysOnTop  bool               `json:"alwaysOnTop"`
	LockPos      bool               `json:"lockPos"`
	ShowHistory  bool               `json:"showHistory"`
	IntervalMS   float64            `json:"intervalMS"`
	Remotes      []remoteJSON       `json:"remotes"`
	PortLLM      string             `json:"portLLM"`
	PortWeb      string             `json:"portWeb"`
	PortProxy    string             `json:"portProxy"`
	ColWidths    map[string]float64 `json:"colWidths,omitempty"`
}

type remoteJSON struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

func colorHex(c ui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A)
}

// parseColor parses a "#rrggbbaa" string, falling back to fb when the
// stored value is missing or malformed (ui.Hex panics on bad input).
func parseColor(s string, fb ui.Color) (out ui.Color) {
	if s == "" {
		return fb
	}
	defer func() {
		if recover() != nil {
			out = fb
		}
	}()
	return ui.Hex(s)
}

func settingsToJSON(s settings) settingsJSON {
	j := settingsJSON{
		DarkMode: s.darkMode, Language: s.language,
		WinOpacity: s.winOpacity, BgOpacity: s.bgOpacity,
		BgColor: colorHex(s.bgColor), Accent: colorHex(s.accent),
		FontSize:  s.fontSize,
		ImagePath: s.imagePath, ImageMode: s.imageMode,
		ImageScale: s.imageScale, ImageOpacity: s.imageOpacity,
		AlwaysOnTop: s.alwaysOnTop, LockPos: s.lockPos, ShowHistory: s.showHistory,
		IntervalMS: s.intervalMS,
		PortLLM:    s.portLLM, PortWeb: s.portWeb, PortProxy: s.portProxy,
		ColWidths: s.colWidths,
	}
	for _, r := range s.remotes {
		j.Remotes = append(j.Remotes, remoteJSON{Name: r.name, Enabled: r.enabled})
	}
	return j
}

// loadSettings returns the defaults overlaid with the persisted file,
// when there is one. A broken file is logged and ignored: the app runs
// on defaults rather than refusing to start.
func loadSettings() settings {
	s := defaultSettings()
	path, err := configPath()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var j settingsJSON
	if err := json.Unmarshal(b, &j); err != nil {
		log.Printf("config: %s 解析失败，使用默认值: %s", path, err)
		return s
	}
	s.darkMode, s.language = j.DarkMode, j.Language
	s.bgOpacity = j.BgOpacity
	// winOpacity replaces the round-7 winAlpha + contentOpa pair (round
	// 8 item 8). A config that already carries the key loads directly;
	// an older one migrates once — the product of the two old alphas is
	// the closest single value to how they compounded on screen — and
	// every later save writes only the new field.
	if bytes.Contains(b, []byte(`"winOpacity"`)) {
		s.winOpacity = j.WinOpacity
	} else if bytes.Contains(b, []byte(`"winAlpha"`)) || bytes.Contains(b, []byte(`"contentOpa"`)) {
		var legacy struct {
			WinAlpha   float64 `json:"winAlpha"`
			ContentOpa float64 `json:"contentOpa"`
		}
		if json.Unmarshal(b, &legacy) == nil {
			s.winOpacity = clamp01(legacy.WinAlpha * legacy.ContentOpa)
		}
	}
	s.bgColor = parseColor(j.BgColor, s.bgColor)
	s.accent = parseColor(j.Accent, s.accent)
	s.fontSize = j.FontSize
	s.imagePath, s.imageMode = j.ImagePath, migrateImageMode(j.ImageMode)
	s.imageScale, s.imageOpacity = j.ImageScale, j.ImageOpacity
	s.alwaysOnTop, s.lockPos, s.showHistory = j.AlwaysOnTop, j.LockPos, j.ShowHistory
	s.intervalMS = j.IntervalMS
	s.portLLM, s.portWeb, s.portProxy = j.PortLLM, j.PortWeb, j.PortProxy
	if len(j.ColWidths) > 0 {
		s.colWidths = make(map[string]float64, len(j.ColWidths))
		for k, v := range j.ColWidths {
			s.colWidths[k] = v
		}
	}
	if j.Remotes != nil {
		s.remotes = s.remotes[:0]
		for _, r := range j.Remotes {
			s.remotes = append(s.remotes, remoteCfg{name: r.Name, enabled: r.Enabled})
		}
	}
	return s
}

// modeKeys are the internal image-mode keys; legacy configs stored the
// Chinese labels, which migrateImageMode maps onto them once at load.
var modeKeys = []string{"tile", "fill", "fit", "center"}

var legacyImageMode = map[string]string{
	"平铺": "tile",
	"填充": "fill",
	"适应": "fit",
	"居中": "center",
}

// migrateImageMode normalises a stored image mode to its key.
func migrateImageMode(m string) string {
	if k, ok := legacyImageMode[m]; ok {
		return k
	}
	for _, k := range modeKeys {
		if m == k {
			return m
		}
	}
	return "tile"
}

// cfgJSON is the settings' canonical text; the view compares it to the
// last saved copy to notice changes.
func (a *app) cfgJSON() string {
	b, err := json.Marshal(settingsToJSON(a.cfg))
	if err != nil {
		return ""
	}
	return string(b)
}

// watchCfg notices any settings change (slider, checkbox, text input,
// remote list edit, 恢复默认) and writes config.json half a second
// after the last change.
func (a *app) watchCfg() {
	cur := a.cfgJSON()
	if cur == "" || cur == a.savedCfg {
		return
	}
	a.savedCfg = cur
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(saveDebounce, func() {
		path, err := configPath()
		if err != nil {
			log.Printf("config: %s", err)
			return
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			log.Printf("config: %s", err)
			return
		}
		b, err := json.MarshalIndent(settingsToJSON(a.cfg), "", "  ")
		if err != nil {
			log.Printf("config: %s", err)
			return
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err == nil {
			err = os.Rename(tmp, path)
		}
		if err != nil {
			log.Printf("config: 写入 %s 失败: %s", path, err)
			return
		}
		log.Printf("config: 已保存 %s", path)
	})
}

// bgCache holds the decoded background image bitmap.
type bgCache struct {
	path string
	mod  time.Time
	img  *ui.Bitmap
}

// backgroundImage returns the bitmap to paint, loading it when the path
// or the file's mtime changed. The combined 背景/图片 opacity is applied
// at draw time through ImageOptions.Tint (the renderer ignores baked-in
// per-pixel alpha), so the cache holds the untouched original. Returns
// nil when no image is set or it cannot be read; the error is logged
// once per path.
func (a *app) backgroundImage() *ui.Bitmap {
	path := a.cfg.imagePath
	if path == "" {
		a.bgc = nil
		return nil
	}
	now := time.Now()
	if now.Sub(a.bgStatAt) > time.Second || a.bgc == nil || a.bgc.path != path {
		a.bgStatAt = now
		fi, err := os.Stat(path)
		if err != nil {
			if a.bgc == nil || a.bgc.path != path || a.bgErr == "" {
				a.bgErr = err.Error()
				log.Printf("背景图: %s", a.bgErr)
			}
			a.bgc = nil
			return nil
		}
		if a.bgc == nil || a.bgc.path != path || !fi.ModTime().Equal(a.bgc.mod) {
			b := decodeBackground(path, fi.ModTime())
			if b == nil {
				return nil
			}
			a.bgc = b
		}
	}
	return a.bgc.img
}

// decodeBackground reads and decodes an image file (png, jpeg, webp or
// bmp) into a cache entry.
func decodeBackground(path string, mod time.Time) *bgCache {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Printf("背景图: %s", err)
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		log.Printf("背景图: %s 无法解码 (%s)", path, err)
		return nil
	}
	return &bgCache{path: path, mod: mod, img: ui.NewBitmap(img)}
}
