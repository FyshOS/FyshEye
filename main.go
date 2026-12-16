package main

import (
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
