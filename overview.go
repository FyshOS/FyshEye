package main

import (
	"fmt"
	"image/color"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// statCard is one of the summary cards along the top of the overview.
type statCard struct {
	value, detail *widget.Label
	graph         *chart
	box           *fyne.Container
}

func newStatFrame(title string, icon fyne.Resource, accent color.NRGBA, middle fyne.CanvasObject, graph *chart) *fyne.Container {
	header := container.NewHBox(sizedIcon(icon, 24), boldLabel(title))
	top := container.New(layout.NewCustomPaddedVBoxLayout(-4), header, middle)
	return newCard(&accent, container.NewBorder(top, nil, nil, nil, graph))
}

func newStatCard(title string, icon fyne.Resource, accent color.NRGBA) *statCard {
	c := &statCard{value: boldLabel("–"), detail: widget.NewLabel(""), graph: newChart(40)}
	c.value.SizeName = theme.SizeNameHeadingText
	c.detail.Alignment = fyne.TextAlignTrailing
	c.detail.Truncation = fyne.TextTruncateEllipsis

	middle := container.NewBorder(nil, nil, c.value, nil, c.detail)
	c.box = newStatFrame(title, icon, accent, middle, c.graph)
	return c
}

func (c *statCard) set(value, detail string, points int, series ...chartSeries) {
	c.value.SetText(value)
	c.detail.SetText(detail)
	c.graph.Series = series
	c.graph.Points = points
	c.graph.Refresh()
}

// infoItem is an entry in the bar along the bottom of the overview.
type infoItem struct {
	title, value *widget.Label
	box          fyne.CanvasObject
}

func newInfoItem(icon fyne.Resource, title, value string, divider bool) *infoItem {
	i := &infoItem{title: boldLabel(title), value: widget.NewLabel(value)}
	i.title.Truncation = fyne.TextTruncateEllipsis
	i.value.Truncation = fyne.TextTruncateEllipsis

	text := container.New(layout.NewCustomPaddedVBoxLayout(-8), i.title, i.value)
	row := container.NewBorder(nil, nil, container.NewPadded(sizedIcon(icon, 32)), nil, text)
	i.box = row
	if divider {
		i.box = container.NewBorder(nil, nil, widget.NewSeparator(), nil, row)
	}
	return i
}

type overview struct {
	m *monitor

	cpu, memory, storage *statCard
	netDown, netUp       *widget.Label
	netGraph             *chart

	usage                *chart
	legend               *fyne.Container
	cpuLegend, memLegend *legendItem

	busiest []procInfo // every process, the one using most CPU first
	top     []procInfo // as many of those as the table has room for
	rows    int
	table   *widget.Table
	uptime  *infoItem
}

// setupOverview fills in the placeholders of the designed overview tab.
func (g *gui) setupOverview(m *monitor) *overview {
	o := &overview{m: m}

	// summary cards
	o.cpu = newStatCard("CPU", iconCPU, colorCPU)
	o.cpu.graph.Max = 100
	o.memory = newStatCard("Memory", iconMemory, colorMemory)
	o.memory.graph.Max = 100
	o.storage = newStatCard("Storage", iconStorage, colorStorage)
	o.storage.graph.Floor = 256 * 1024

	o.netDown, o.netUp = boldLabel("–"), boldLabel("–")
	o.netGraph = newChart(40)
	o.netGraph.Floor = 16 * 1024
	rates := container.New(layout.NewCustomPaddedVBoxLayout(-12),
		container.NewHBox(sizedIcon(iconDown, 16), o.netDown),
		container.NewHBox(sizedIcon(iconUp, 16), o.netUp))
	network := newStatFrame("Network", iconNetwork, colorNetwork, rates, o.netGraph)

	g.stats.Objects = []fyne.CanvasObject{o.cpu.box, o.memory.box, o.storage.box, network}

	// the main graph
	o.usage = newChart(60)
	o.usage.Max = 100
	o.usage.Grid = true
	o.usage.Format = formatPercent
	o.cpuLegend = newLegendItem(colorCPU, "CPU")
	o.memLegend = newLegendItem(colorMemory, "Memory")
	o.legend = newLegend(o.cpuLegend, o.memLegend)
	graph := container.NewBorder(nil, o.legend, nil, nil, o.usage)
	replaceObject(g.resourcePanel, g.resourceGraph, graph)
	wrapCard(g.resourcePanel)

	// the busiest processes
	o.setupTable()
	// show as many as there is room for, needing space for just the first
	fit := &tableFit{table: o.table, rows: 2, widths: []float32{0, 70, 90}}
	fit.onResize = func(rows int) {
		o.rows = rows - 1 // one is the header
		o.showTop()
	}
	replaceObject(g.processPanel, g.topProcesses, container.New(fit, o.table))
	wrapCard(g.processPanel)

	// system details
	name, version := systemName()
	o.uptime = newInfoItem(theme.HistoryIcon(), "Uptime", "–", true)
	g.infoBar.Objects = []fyne.CanvasObject{
		newInfoItem(theme.NewPrimaryThemedResource(theme.InfoIcon()), name, version, false).box,
		newInfoItem(theme.ComputerIcon(), "Host", hostName(), true).box,
		o.uptime.box,
	}
	wrapCard(g.infoBar)

	return o
}

// setupTable makes the table that takes the place of the designed one, as its
// rows need an icon as well as the text that one was set up to show.
func (o *overview) setupTable() {
	t := widget.NewTable(
		func() (int, int) {
			return len(o.top), 3
		},
		newProcessCell,
		func(id widget.TableCellID, cell fyne.CanvasObject) {
			if id.Row >= len(o.top) {
				return
			}
			p := o.top[id.Row]
			switch id.Col {
			case 0:
				setProcessCell(cell, p.Name, fyne.TextAlignLeading, o.m.icon(p))
			case 1:
				setProcessCell(cell, fmt.Sprintf("%.1f%%", p.CPU), fyne.TextAlignTrailing, nil)
			case 2:
				setProcessCell(cell, formatBytes(float64(p.Memory)), fyne.TextAlignTrailing, nil)
			}
		})
	o.table = t

	t.ShowHeaderRow = true
	t.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabel("")
	}
	t.UpdateHeader = func(id widget.TableCellID, cell fyne.CanvasObject) {
		l := cell.(*widget.Label)
		l.Alignment = fyne.TextAlignTrailing
		if id.Col == 0 {
			l.Alignment = fyne.TextAlignLeading
		}
		l.SetText([]string{"Process", "CPU", "Memory"}[id.Col])
	}
	t.OnSelected = func(widget.TableCellID) {
		t.UnselectAll() // the rows move as usage changes, so a selection means little
	}
}

func (o *overview) update() {
	m, s := o.m, o.m.latest
	points := m.points()

	o.cpu.set(formatPercent(s.CPU), formatCores(s.Cores), points,
		chartSeries{Color: colorCPU, Values: m.cpu.last(points), Fill: true})
	o.memory.set(formatPercent(s.MemPercent), formatUsage(s.MemUsed, s.MemTotal), points,
		chartSeries{Color: colorMemory, Values: m.mem.last(points), Fill: true})
	o.storage.set(formatPercent(s.Volume.Percent), formatUsage(s.Volume.Used, s.Volume.Total), points,
		chartSeries{Color: colorStorage, Values: m.diskBoth.last(points), Fill: true})

	o.netDown.SetText(formatRate(s.NetDown))
	o.netUp.SetText(formatRate(s.NetUp))
	o.netGraph.Series = []chartSeries{
		{Color: colorCPU, Values: m.netDown.last(points)},
		{Color: colorNetwork, Values: m.netUp.last(points)},
	}
	o.netGraph.Points = points
	o.netGraph.Refresh()

	o.usage.Series = []chartSeries{
		{Color: colorMemory, Values: m.mem.last(points), Fill: true},
		{Color: colorCPU, Values: m.cpu.last(points), Fill: true},
	}
	o.usage.Points = points
	o.usage.Refresh()
	setLegend(o.legend, map[*legendItem]string{
		o.cpuLegend: fmt.Sprintf("CPU (%s)", formatPercent(s.CPU)),
		o.memLegend: fmt.Sprintf("Memory (%s)", formatPercent(s.MemPercent)),
	})

	top := append([]procInfo(nil), s.Procs...)
	sort.SliceStable(top, func(i, j int) bool {
		if top[i].CPU != top[j].CPU {
			return top[i].CPU > top[j].CPU
		}
		return top[i].Memory > top[j].Memory
	})
	o.busiest = top
	o.showTop()

	o.uptime.value.SetText(formatUptime(s.Uptime))
}

// showTop lists the busiest processes that fit in the table.
func (o *overview) showTop() {
	count := min(max(o.rows, 1), len(o.busiest))
	o.top = o.busiest[:count]
	o.table.Refresh()
}
