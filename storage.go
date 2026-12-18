package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"fyne.io/x/fyne/widget/charts"
)

const pieSize = 120

// volumePie shows how full a volume is as a pie chart, its name below.
type volumePie struct {
	pie    *charts.Chart
	name   *widget.Label
	box    *fyne.Container
	legend float32 // the width that the pie gives over to its legend
}

func newVolumePie() *volumePie {
	p := &volumePie{
		pie:  charts.NewPieChart(charts.WithLineWidth(0)),
		name: widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
	}
	p.name.Truncation = fyne.TextTruncateEllipsis
	p.box = container.New(pieLayout{p}, p.pie, p.name)
	return p
}

func (p *volumePie) set(v volumeInfo) {
	percent := clamp(v.Percent, 0, 100)
	free := float64(v.Total) - float64(v.Used)
	// a slice that is the whole pie is not drawn, so stop just short of that
	share := clamp(percent, 0.01, 99.99)

	// the legend of the pie, to its right, has how much space is used and free
	used := fmt.Sprintf("Used %s (%s)", formatBytes(float64(v.Used)), formatPercent(percent))
	left := "Free " + formatBytes(max(free, 0))
	p.name.SetText(v.Mount)
	p.pie.SetSlices(
		charts.Slice{Name: used, Value: share, Color: colorStorage},
		charts.Slice{Name: left, Value: 100 - share,
			Color: mix(theme.Color(theme.ColorNameInputBackground), colorStorage, 0.25)})

	// the legend is as wide as its longest line, with a marker and some space
	legend := float32(0)
	for _, text := range []string{used, left} {
		legend = fyne.Max(legend, fyne.MeasureText(text, chartTextSize(), fyne.TextStyle{}).Width)
	}
	if legend += 32; legend != p.legend {
		p.legend = legend
		p.box.Layout.Layout(p.box.Objects, p.box.Size())
	}
}

// pieLayout puts the name of a volume beneath its pie, which is in the middle
// of the space that the chart has left beside its legend.
type pieLayout struct {
	p *volumePie
}

func (l pieLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(pieSize+theme.Padding()*40, pieSize+l.p.name.MinSize().Height)
}

func (l pieLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	text := l.p.name.MinSize().Height
	l.p.pie.Move(fyne.NewPos(0, 0))
	l.p.pie.Resize(fyne.NewSize(size.Width, size.Height-text))
	l.p.name.Move(fyne.NewPos(0, size.Height-text))
	l.p.name.Resize(fyne.NewSize(size.Width-l.p.legend, text))
}

// storage is the tab showing disk activity and how full each volume is.
type storage struct {
	m *monitor

	activity *resourcePane
	pies     []*volumePie
	row      *fyne.Container
}

func (g *gui) setupStorage(m *monitor) *storage {
	s := &storage{m: m, row: container.NewHBox()}

	s.activity = newResourcePane("Activity", iconStorage, formatRate,
		newLegendItem(colorStorage, "Read"), newLegendItem(colorAlt, "Write"))
	s.activity.graph.Floor = 1024 * 1024
	s.activity.graph.Binary = true

	volumes := newCard(nil, container.NewBorder(boldLabel("Volumes"), nil, nil, nil,
		container.NewHScroll(container.New(layout.NewCustomPaddedLayout(0, 12, 0, 0), s.row))))

	g.storageTab.Layout = layout.NewBorderLayout(nil, volumes, nil, nil)
	g.storageTab.Objects = []fyne.CanvasObject{s.activity.box, volumes}
	return s
}

func (s *storage) update() {
	m, latest := s.m, s.m.latest
	points := m.points()

	s.activity.set(fmt.Sprintf("Read %s · Write %s", formatRate(latest.DiskRead), formatRate(latest.DiskWrit)), points,
		chartSeries{Name: "Read", Color: colorStorage, Values: m.diskRead.last(points), Fill: true},
		chartSeries{Name: "Write", Color: colorAlt, Values: m.diskWrit.last(points)})

	// one pie for each volume found
	if len(latest.Volumes) != len(s.pies) {
		s.pies = s.pies[:0]
		s.row.Objects = nil
		for range latest.Volumes {
			pie := newVolumePie()
			s.pies = append(s.pies, pie)
			s.row.Objects = append(s.row.Objects, pie.box)
		}
		s.row.Refresh()
	}
	for i, v := range latest.Volumes {
		s.pies[i].set(v)
	}
}
