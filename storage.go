package main

import (
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const pieSize = 120

// volumePie shows how full a volume is as a pie chart with its details below.
type volumePie struct {
	widget.BaseWidget
	volume volumeInfo
}

func newVolumePie() *volumePie {
	p := &volumePie{}
	p.ExtendBaseWidget(p)
	return p
}

func (p *volumePie) set(v volumeInfo) {
	if p.volume == v {
		return
	}
	p.volume = v
	p.Refresh()
}

func (p *volumePie) CreateRenderer() fyne.WidgetRenderer {
	r := &pieRenderer{pie: p,
		free:  canvas.NewCircle(color.Transparent),
		used:  canvas.NewPieArc(0, 0, colorStorage),
		name:  widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		usage: widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{}),
	}
	r.name.Truncation = fyne.TextTruncateEllipsis
	r.update()
	return r
}

type pieRenderer struct {
	pie         *volumePie
	free        *canvas.Circle
	used        *canvas.Arc
	name, usage *widget.Label
}

func (r *pieRenderer) update() {
	v := r.pie.volume
	r.free.FillColor = mix(theme.Color(theme.ColorNameInputBackground), colorStorage, 0.25)
	r.used.EndAngle = float32(clamp(v.Percent, 0, 100)) * 3.6
	r.name.SetText(v.Mount)
	r.usage.SetText(formatPercent(v.Percent) + " · " + formatUsage(v.Used, v.Total))
}

func (r *pieRenderer) Destroy() {}

func (r *pieRenderer) Layout(size fyne.Size) {
	text := r.name.MinSize().Height
	gap := text - theme.Padding()*2 // the labels carry padding, so sit them closer
	side := fyne.Min(size.Width, size.Height-gap*2)
	pos := fyne.NewPos((size.Width-side)/2, 0)
	for _, o := range []fyne.CanvasObject{r.free, r.used} {
		o.Move(pos)
		o.Resize(fyne.NewSize(side, side))
	}

	r.name.Move(fyne.NewPos(0, side))
	r.name.Resize(fyne.NewSize(size.Width, text))
	r.usage.Move(fyne.NewPos(0, side+gap))
	r.usage.Resize(fyne.NewSize(size.Width, text))
}

func (r *pieRenderer) MinSize() fyne.Size {
	text := r.name.MinSize().Height
	return fyne.NewSize(pieSize+theme.Padding()*12, pieSize+(text-theme.Padding()*2)*2+theme.Padding()*2)
}

func (r *pieRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.free, r.used, r.name, r.usage}
}

func (r *pieRenderer) Refresh() {
	r.update()
	r.free.Refresh()
	r.used.Refresh()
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

	s.activity = newResourcePane("Activity", iconStorage,
		newLegendItem(colorStorage, "Read"), newLegendItem(colorAlt, "Write"))
	s.activity.graph.Floor = 1024 * 1024
	s.activity.graph.Format = formatRate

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
		chartSeries{Color: colorStorage, Values: m.diskRead.last(points), Fill: true},
		chartSeries{Color: colorAlt, Values: m.diskWrit.last(points)})

	// one pie for each volume found
	if len(latest.Volumes) != len(s.pies) {
		s.pies = s.pies[:0]
		s.row.Objects = nil
		for range latest.Volumes {
			pie := newVolumePie()
			s.pies = append(s.pies, pie)
			s.row.Objects = append(s.row.Objects, pie)
		}
		s.row.Refresh()
	}
	for i, v := range latest.Volumes {
		s.pies[i].set(v)
	}
}
