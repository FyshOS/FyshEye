package main

import (
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

const (
	allInterfaces = "All interfaces"
)

type choice[T comparable] struct {
	label string
	value T
}

var (
	intervalChoices = []choice[time.Duration]{
		{"Half a second", 500 * time.Millisecond},
		{"1 second", time.Second},
		{"2 seconds", 2 * time.Second},
		{"5 seconds", 5 * time.Second},
		{"10 seconds", 10 * time.Second},
	}
	windowChoices = []choice[int]{
		{"30 seconds", 30},
		{"60 seconds", 60},
		{"2 minutes", 120},
		{"5 minutes", 300},
		{"10 minutes", 600},
	}
)

// newChoice makes a drop-down for a list of labelled values.
func newChoice[T comparable](choices []choice[T], current T, changed func(T)) *widget.Select {
	labels := make([]string, len(choices))
	selected := -1
	for i, c := range choices {
		labels[i] = c.label
		if c.value == current {
			selected = i
		}
	}

	s := widget.NewSelect(labels, nil)
	s.SetSelectedIndex(selected)
	s.OnChanged = func(string) {
		if i := s.SelectedIndex(); i >= 0 {
			changed(choices[i].value)
		}
	}
	return s
}

type settings struct {
	m             *monitor
	volume, iface *widget.Select
}

func (g *gui) setupSettings(m *monitor) *settings {
	s := &settings{m: m}

	interval := newChoice(intervalChoices, m.getInterval(), m.setInterval)

	window := newChoice(windowChoices, m.window, m.setWindow)

	perCore := widget.NewCheck("Show each core on the CPU graph", m.setPerCore)
	perCore.Checked = m.perCore

	s.volume = widget.NewSelect(nil, nil)
	s.volume.PlaceHolder = "/"
	s.volume.OnChanged = m.setVolume
	s.iface = widget.NewSelect([]string{allInterfaces}, nil)
	s.iface.OnChanged = func(name string) {
		if name == allInterfaces {
			name = ""
		}
		m.setInterface(name)
	}

	section := func(title string, items ...*widget.FormItem) fyne.CanvasObject {
		return newCard(nil, container.NewVBox(boldLabel(title), widget.NewForm(items...)))
	}
	item := func(label string, w fyne.CanvasObject, hint string) *widget.FormItem {
		i := widget.NewFormItem(label, w)
		i.HintText = hint
		return i
	}

	content := container.NewVBox(
		section("Refresh",
			item("Update every", interval, "Shorter intervals are smoother but use more CPU"),
			item("Graph history", window, "How far back the graphs go")),
		section("Monitoring",
			item("Storage volume", s.volume, "The volume shown on the overview"),
			item("Network", s.iface, "The interface to measure traffic on"),
			item("CPU cores", perCore, "")),
	)

	g.settingsTab.Layout = layout.NewBorderLayout(content, nil, nil, nil)
	g.settingsTab.Objects = []fyne.CanvasObject{content}
	return s
}

// update keeps the lists of volumes and network interfaces current.
func (s *settings) update() {
	latest := s.m.latest
	prefs := s.m.app.Preferences()

	mounts := make([]string, len(latest.Volumes))
	for i, v := range latest.Volumes {
		mounts[i] = v.Mount
	}
	setOptions(s.volume, mounts, latest.Volume.Mount)

	current := prefs.String(prefInterface)
	if current == "" {
		current = allInterfaces
	}
	names := append([]string{allInterfaces}, latest.Interfaces...)
	if !slices.Contains(names, current) {
		names = append(names, current)
	}
	setOptions(s.iface, names, current)
}

// setOptions updates a drop-down without reporting it as a change by the user.
func setOptions(s *widget.Select, options []string, selected string) {
	if slices.Equal(s.Options, options) && s.Selected == selected {
		return
	}

	changed := s.OnChanged
	s.OnChanged = nil
	s.SetOptions(options)
	s.SetSelected(selected)
	s.OnChanged = changed
}
