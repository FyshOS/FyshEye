package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// resourcePane is one of the detailed graphs on the resources tab.
type resourcePane struct {
	summary *widget.Label
	graph   *chart
	footer  *fyne.Container
	box     *fyne.Container
}

func newResourcePane(title string, icon fyne.Resource, legend ...*legendItem) *resourcePane {
	p := &resourcePane{summary: widget.NewLabel(""), graph: newChart(50), footer: container.NewVBox()}
	p.summary.Alignment = fyne.TextAlignTrailing
	p.summary.Truncation = fyne.TextTruncateEllipsis
	p.graph.Grid = true

	header := container.NewBorder(nil, nil,
		container.NewHBox(sizedIcon(icon, 24), boldLabel(title)), nil, p.summary)
	if len(legend) > 0 {
		p.footer.Add(newLegend(legend...))
	}
	p.box = newCard(nil, container.NewBorder(header, p.footer, nil, nil, p.graph))
	return p
}

type resources struct {
	m *monitor

	cpu, memory, network *resourcePane
}

func (g *gui) setupResources(m *monitor) *resources {
	r := &resources{m: m}

	r.cpu = newResourcePane("CPU", iconCPU)
	r.cpu.graph.Max = 100
	r.cpu.graph.Format = formatPercent

	r.memory = newResourcePane("Memory", iconMemory,
		newLegendItem(colorMemory, "Memory"), newLegendItem(colorAlt, "Swap"))
	r.memory.graph.Max = 100
	r.memory.graph.Format = formatPercent

	r.network = newResourcePane("Network", iconNetwork,
		newLegendItem(colorCPU, "Download"), newLegendItem(colorNetwork, "Upload"))
	r.network.graph.Floor = 64 * 1024
	r.network.graph.Format = formatRate

	g.resourcesTab.Layout = layout.NewGridLayoutWithRows(3)
	g.resourcesTab.Objects = []fyne.CanvasObject{r.cpu.box, r.memory.box, r.network.box}
	return r
}

func (p *resourcePane) set(summary string, points int, series ...chartSeries) {
	p.summary.SetText(summary)
	p.graph.Series = series
	p.graph.Points = points
	p.graph.Refresh()
}

func (r *resources) update() {
	m, s := r.m, r.m.latest
	points := m.points()

	var cpu []chartSeries
	if m.perCore {
		faint := colorCPU
		faint.A = 0x50
		for _, core := range m.cores {
			cpu = append(cpu, chartSeries{Color: faint, Values: core.last(points), Width: 1})
		}
	}
	cpu = append(cpu, chartSeries{Color: colorCPU, Values: m.cpu.last(points), Fill: true})
	r.cpu.set(fmt.Sprintf("%s · %s · Load %.2f  %.2f  %.2f", formatPercent(s.CPU), formatCores(s.Cores),
		s.Load[0], s.Load[1], s.Load[2]), points, cpu...)

	memory := formatUsage(s.MemUsed, s.MemTotal)
	if s.SwapTotal > 0 {
		memory += " · Swap " + formatUsage(s.SwapUsed, s.SwapTotal)
	}
	r.memory.set(memory, points,
		chartSeries{Color: colorMemory, Values: m.mem.last(points), Fill: true},
		chartSeries{Color: colorAlt, Values: m.swap.last(points)})

	// each rate is followed by the total since the system started
	r.network.set(fmt.Sprintf("Down %s (%s) · Up %s (%s)",
		formatRate(s.NetDown), formatBytes(float64(s.NetRecv)),
		formatRate(s.NetUp), formatBytes(float64(s.NetSent))), points,
		chartSeries{Color: colorCPU, Values: m.netDown.last(points), Fill: true},
		chartSeries{Color: colorNetwork, Values: m.netUp.last(points)})
}
