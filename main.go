package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

func main() {
	a := app.NewWithID("com.fyshos.fysheye")
	loadTheme(a)

	g := newGUI()
	w := g.makeWindow(a)
	g.selectStartTab()

	g.setupActions()
	w.ShowAndRun()
}

// here you can add some button / callbacks code using widget IDs
func (g *gui) setupActions() {
	a := fyne.CurrentApp()
	a.SetIcon(appIcon)
	g.win.SetIcon(appIcon)

	// use the bundled icon so the logo shows wherever the app is started from
	g.logo.File = ""
	g.logo.Resource = appIcon
	g.logo.Refresh()

	m := newMonitor(a)
	overview := g.setupOverview(m)
	processes := g.setupProcesses(m)
	resources := g.setupResources(m)
	storage := g.setupStorage(m)
	settings := g.setupSettings(m)

	// give the content of each tab some space from the edge of the window
	if tabs := findTabs(g.win.Content()); tabs != nil {
		for _, item := range tabs.Items {
			content := item.Content
			item.Content = container.New(layout.NewCustomPaddedLayout(8, 8, 8, 8), content)
			content.Show() // the tabs hid those not selected, now they hide the padded version
		}
		tabs.Refresh()
	}

	m.onSample = []func(){overview.update, processes.update, resources.update, storage.update, settings.update}
	m.start()
}

// selectStartTab reads the command line and opens the tab asked for with "-tab".
func (g *gui) selectStartTab() {
	tabs := findTabs(g.win.Content())
	if tabs == nil {
		return
	}
	names := make([]string, len(tabs.Items))
	for i, item := range tabs.Items {
		names[i] = strings.ToLower(item.Text)
	}

	name := flag.String("tab", "", "the tab to open, one of: "+strings.Join(names, ", "))
	flag.Parse()
	if *name == "" {
		return
	}

	for i, n := range names {
		if strings.EqualFold(n, *name) {
			tabs.SelectIndex(i)
			return
		}
	}
	fmt.Fprintf(flag.CommandLine.Output(), "unknown tab %q\n", *name)
	flag.Usage()
	os.Exit(2)
}
