package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"fyne.io/x/fyne/widget/charts"
)

var (
	colorCPU     = color.NRGBA{R: 0x2f, G: 0xe0, B: 0x6a, A: 0xff}
	colorMemory  = color.NRGBA{R: 0xb4, G: 0x5c, B: 0xf5, A: 0xff}
	colorStorage = color.NRGBA{R: 0x1e, G: 0xa7, B: 0xf5, A: 0xff}
	colorNetwork = color.NRGBA{R: 0x22, G: 0xd3, B: 0xee, A: 0xff}
	colorAlt     = color.NRGBA{R: 0xff, G: 0x9f, B: 0x43, A: 0xff}
)

// history keeps the most recent values of a statistic.
type history struct {
	values []float64
}

const historyLimit = 1200

func (h *history) add(v float64) {
	h.values = append(h.values, v)
	if len(h.values) > historyLimit {
		h.values = append(h.values[:0], h.values[len(h.values)-historyLimit:]...)
	}
}

func (h *history) reset() {
	h.values = h.values[:0]
}

// last returns up to n of the most recent values, oldest first.
func (h *history) last(n int) []float64 {
	if n > len(h.values) {
		n = len(h.values)
	}
	return h.values[len(h.values)-n:]
}

type chartSeries struct {
	Name   string // shown when the pointer is over the line
	Color  color.NRGBA
	Values []float64
	Fill   bool // shade the area under the line
}

// The chart widget keeps these margins around its plot whether or not there is
// anything to show in them, and draws its scale this far from the plot.
const (
	chartMarginLeft   = 46
	chartMarginRight  = 12
	chartMarginTop    = 10
	chartMarginBottom = 24
	chartLabelGap     = 8
)

// chart is a line graph of one or more series, the newest value at the right.
// It fits a fyne-x line chart to the space, which is a plain sparkline unless
// it was made with a format for its scale.
type chart struct {
	widget.BaseWidget

	Max    float64 // top of the scale, 0 to fit the data
	Floor  float64 // smallest scale to use when fitting the data
	Binary bool    // the values are sizes, so the scale steps in multiples of 1024
	Height float32 // minimum height

	line   *charts.Chart
	box    *fyne.Container
	format func(float64) string
	unit   float64       // what each unit of the scale stands for
	pin    charts.Sample // the corner of the plot furthest from the latest value

	widest, gutter float32 // the room the scale labels want, and what they have
}

// newChart makes a sparkline, with no grid or scale.
func newChart(height float32) *chart {
	return (&chart{}).setup(height, nil,
		charts.WithGrid(false), charts.WithLabels(false), charts.WithLegend(false))
}

// newGraph makes a graph with a grid, a scale labelled using format and a
// tooltip for the value under the pointer.
func newGraph(height float32, format func(float64) string) *chart {
	c := &chart{}
	return c.setup(height, format,
		charts.WithLegend(false), charts.WithYFormat(c.label), charts.WithTooltipFormatter(c.tip))
}

func (c *chart) setup(height float32, format func(float64) string, opts ...charts.Option) *chart {
	c.Height = height
	c.format = format
	c.unit = 1
	c.line = charts.NewLineChart(opts...)
	c.box = container.New(chartLayout{c}, c.line)
	c.ExtendBaseWidget(c)
	return c
}

func (c *chart) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.box)
}

// set shows the latest values of each series, with room for points of them.
func (c *chart) set(points int, series ...chartSeries) {
	if points < 2 {
		points = 2
	}

	top := c.Max
	if top <= 0 {
		top = c.Floor
	}
	peak := top
	lines := make([]charts.Series, len(series))
	for i, s := range series {
		values := lastValues(s.Values, points)
		for _, v := range values {
			peak = max(peak, v)
		}
		lines[i] = charts.Series{Name: s.Name, Color: s.Color, Fill: s.Fill,
			Samples: make([]charts.Sample, len(values))}
	}

	// the scale steps in tens, so sizes are plotted in the unit they will be
	// shown in for the labels to come out as round numbers
	c.unit = 1
	for c.Binary && peak/c.unit >= 1000 {
		c.unit *= 1024
	}
	for i, s := range series {
		values := lastValues(s.Values, points)
		for j, v := range values {
			// the newest value is at zero, older ones step back from it
			lines[i].Samples[j] = charts.Sample{X: float64(j - len(values) + 1), Y: v / c.unit}
		}
	}

	// The chart fits its axes to the data. An overlay counts towards that but
	// is not drawn without a second point, so one sets the extent of the plot.
	pin := charts.Sample{X: float64(1 - points), Y: top / c.unit}
	if pin != c.pin {
		c.pin = pin
		c.line.SetOverlay(charts.Series{Samples: []charts.Sample{pin}})
	}

	c.widest = 0
	c.line.SetSeries(lines...)
	if c.widest != c.gutter {
		c.box.Layout.Layout(c.box.Objects, c.box.Size())
	}
}

// label formats a value of the scale, noting how much room it needs.
func (c *chart) label(v float64) string {
	text := c.format(v * c.unit)
	c.widest = fyne.Max(c.widest, fyne.MeasureText(text, chartTextSize(), fyne.TextStyle{}).Width)
	return text
}

// tip describes the value under the pointer.
func (c *chart) tip(info charts.HoverInfo) string {
	text := c.format(info.Value * c.unit)
	if all := c.line.Series(); info.Series >= 0 && info.Series < len(all) && all[info.Series].Name != "" {
		text = all[info.Series].Name + ": " + text
	}
	return text
}

func chartTextSize() float32 {
	return theme.TextSize() - 3
}

func lastValues(v []float64, n int) []float64 {
	if len(v) > n {
		return v[len(v)-n:]
	}
	return v
}

// chartLayout sizes the line chart so that its plot fills the space, less the
// room that the scale needs, rather than being inset by its fixed margins.
type chartLayout struct {
	c *chart
}

func (l chartLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(chartMarginLeft+60, l.c.Height)
}

func (l chartLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	c := l.c
	c.place(size)
	if c.widest != c.gutter { // the labels are measured as the chart is laid out
		c.gutter = c.widest
		c.place(size)
	}
}

func (c *chart) place(size fyne.Size) {
	// leave a little room so that a line along the edge is not cut in half
	left, top, bottom := float32(0), float32(1), float32(1)
	if c.format != nil {
		// the labels are centred on the grid, so the first and last overhang
		half := fyne.MeasureText("0", chartTextSize(), fyne.TextStyle{}).Height / 2
		left, top, bottom = c.gutter+chartLabelGap, half, half
	}

	c.line.Move(fyne.NewPos(left-chartMarginLeft, top-chartMarginTop))
	c.line.Resize(fyne.NewSize(
		size.Width-left+chartMarginLeft+chartMarginRight,
		size.Height-top-bottom+chartMarginTop+chartMarginBottom))
}

// mix blends from one colour towards another by the given amount.
func mix(from, to color.Color, amount float32) color.NRGBA {
	a := color.NRGBAModel.Convert(from).(color.NRGBA)
	b := color.NRGBAModel.Convert(to).(color.NRGBA)
	part := func(x, y uint8) uint8 {
		return uint8(float32(x) + (float32(y)-float32(x))*amount)
	}
	return color.NRGBA{R: part(a.R, b.R), G: part(a.G, b.G), B: part(a.B, b.B), A: part(a.A, b.A)}
}
