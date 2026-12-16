package main

import (
	"bufio"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"github.com/jackmordaunt/icns/v3"
	"golang.org/x/image/draw"
	"howett.net/plist"
)

const iconPixels = 64 // plenty for a table row, even on a high density screen

// iconCache finds the icon of the application a process belongs to. Looking
// one up means reading files so it happens in the background, the icon being
// available to a later request.
type iconCache struct {
	mu      sync.Mutex
	icons   map[string]fyne.Resource // by executable, nil if it has no icon
	files   map[string]fyne.Resource // by icon file, as many executables share one
	queue   []string
	working bool
	desktop map[string]string // icon names by command, from desktop entries

	onLoad func() // called once the icons asked for have been loaded
}

func newIconCache() *iconCache {
	return &iconCache{icons: make(map[string]fyne.Resource), files: make(map[string]fyne.Resource)}
}

// get returns the icon for an executable, or nil if there is none or it has
// not been loaded yet.
func (c *iconCache) get(exe string) fyne.Resource {
	if exe == "" {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if res, known := c.icons[exe]; known {
		return res
	}

	c.icons[exe] = nil
	c.queue = append(c.queue, exe)
	if !c.working {
		c.working = true
		go c.work()
	}
	return nil
}

func (c *iconCache) work() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.working = false
			c.mu.Unlock()
			break
		}
		exe := c.queue[0]
		c.queue = c.queue[1:]
		c.mu.Unlock()

		res := c.load(exe)

		c.mu.Lock()
		c.icons[exe] = res
		c.mu.Unlock()
	}

	if c.onLoad != nil {
		fyne.Do(c.onLoad)
	}
}

func (c *iconCache) load(exe string) fyne.Resource {
	var candidates []string
	if runtime.GOOS == "darwin" {
		candidates = bundleIcons(exe)
	} else {
		candidates = c.desktopIcons(exe)
	}

	for _, path := range candidates {
		c.mu.Lock()
		res, known := c.files[path]
		c.mu.Unlock()
		if !known {
			res = readIcon(path)
			c.mu.Lock()
			c.files[path] = res
			c.mu.Unlock()
		}
		if res != nil {
			return res
		}
	}
	return nil
}

// readIcon loads an icon file, scaling down large images to save memory.
func readIcon(path string) fyne.Resource {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		return fyne.NewStaticResource(filepath.Base(path), data)
	}

	var img image.Image
	if strings.EqualFold(filepath.Ext(path), ".icns") {
		img, err = icns.Decode(bytes.NewReader(data))
	} else {
		img, err = png.Decode(bytes.NewReader(data))
	}
	if err != nil || img == nil {
		return nil
	}

	if img.Bounds().Dx() > iconPixels {
		small := image.NewRGBA(image.Rect(0, 0, iconPixels, iconPixels))
		draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = small
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil
	}
	return fyne.NewStaticResource(path+".png", out.Bytes())
}

// bundleIcons lists the icon files of the macOS application bundles that an
// executable is inside, the closest first. A helper inside an application
// often has no icon of its own, so the application's is next in line.
func bundleIcons(exe string) []string {
	var found []string
	for dir := filepath.Dir(exe); dir != "/" && dir != "."; dir = filepath.Dir(dir) {
		if !strings.HasSuffix(dir, ".app") {
			continue
		}
		if icon := bundleIcon(dir); icon != "" {
			found = append(found, icon)
		}
	}
	return found
}

func bundleIcon(bundle string) string {
	data, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	var info struct {
		Icon string `plist:"CFBundleIconFile"`
	}
	if _, err := plist.Unmarshal(data, &info); err != nil || info.Icon == "" {
		return ""
	}

	name := info.Icon
	if filepath.Ext(name) == "" {
		name += ".icns"
	}
	path := filepath.Join(bundle, "Contents", "Resources", name)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// dataDirs lists where applications and icons are installed on a freedesktop
// system such as FyshOS.
func dataDirs() []string {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		if dir, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(dir, ".local", "share")
		}
	}

	system := os.Getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	return append([]string{home}, filepath.SplitList(system)...)
}

// desktopIcons lists the files that could be the icon of an executable,
// going by the desktop entry that launches it or failing that its name.
func (c *iconCache) desktopIcons(exe string) []string {
	return c.desktopIconsIn(exe, dataDirs())
}

func (c *iconCache) desktopIconsIn(exe string, dirs []string) []string {
	c.mu.Lock()
	if c.desktop == nil {
		c.desktop = readDesktopEntries(dirs)
	}
	command := filepath.Base(exe)
	name, listed := c.desktop[command]
	c.mu.Unlock()
	if !listed {
		name = command
	}

	if filepath.IsAbs(name) {
		return []string{name}
	}

	var found []string
	for _, dir := range dirs {
		for _, size := range []string{"scalable", "256x256", "128x128", "96x96", "64x64", "48x48", "32x32"} {
			for _, ext := range []string{".svg", ".png"} {
				found = append(found, filepath.Join(dir, "icons", "hicolor", size, "apps", name+ext))
			}
		}
		found = append(found, filepath.Join(dir, "pixmaps", name+".svg"), filepath.Join(dir, "pixmaps", name+".png"))
	}

	exists := found[:0]
	for _, path := range found {
		if _, err := os.Stat(path); err == nil {
			exists = append(exists, path)
		}
	}
	return exists
}

// readDesktopEntries maps the command of each installed application to the
// name of its icon.
func readDesktopEntries(dirs []string) map[string]string {
	entries := make(map[string]string)
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "applications", "*.desktop"))
		for _, file := range files {
			command, icon := readDesktopEntry(file)
			if command == "" || icon == "" {
				continue
			}
			if _, exists := entries[command]; !exists {
				entries[command] = icon
			}
		}
	}
	return entries
}

func readDesktopEntry(file string) (command, icon string) {
	f, err := os.Open(file)
	if err != nil {
		return "", ""
	}
	defer f.Close()

	main := false
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") {
			main = line == "[Desktop Entry]"
			continue
		}
		if !main {
			continue
		}

		key, value, _ := strings.Cut(line, "=")
		switch strings.TrimSpace(key) {
		case "Icon":
			icon = strings.TrimSpace(value)
		case "Exec":
			// the command may follow "env" and some variables being set
			for _, word := range strings.Fields(value) {
				word = strings.Trim(word, `"'`)
				if word == "env" || strings.Contains(word, "=") {
					continue
				}
				command = filepath.Base(word)
				break
			}
		}
	}
	return command, icon
}
