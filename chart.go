package main

import (
	"image"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"golang.org/x/image/vector"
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
	Color  color.NRGBA
	Values []float64
	Fill   bool    // shade the area under the line
	Width  float32 // line width, 2 if not set
}

// chart is a line graph of one or more series, the newest value at the right.
// It draws a plain sparkline unless Grid or Format are set.
type chart struct {
	widget.BaseWidget

	Series []chartSeries
	Points int                  // how many values fit across the graph
	Max    float64              // top of the scale, 0 to fit the data
	Floor  float64              // smallest scale to use when fitting the data
	Grid   bool                 // draw grid lines behind the data
	Format func(float64) string // label the scale using this, if set
	Height float32              // minimum height
}

func newChart(height float32) *chart {
	c := &chart{Points: 60, Height: height}
	c.ExtendBaseWidget(c)
	return c
}

// scale returns the value at the top of the graph.
func (c *chart) scale() float64 {
	if c.Max > 0 {
		return c.Max
	}

	top := 0.0
	for _, s := range c.Series {
		for _, v := range lastValues(s.Values, c.Points) {
			top = math.Max(top, v)
		}
	}
	top *= 1.15
	if top < c.Floor {
		top = c.Floor
	}
	if top <= 0 {
		return 1
	}
	if c.Format != nil {
		// a labelled scale reads best in round numbers, sizes being powers of two
		top = math.Pow(2, math.Ceil(math.Log2(top)))
	}
	return top
}

func lastValues(v []float64, n int) []float64 {
	if n < 2 {
		n = 2
	}
	if len(v) > n {
		return v[len(v)-n:]
	}
	return v
}

func (c *chart) CreateRenderer() fyne.WidgetRenderer {
	r := &chartRenderer{chart: c}
	r.raster = canvas.NewRaster(r.draw)
	r.objects = []fyne.CanvasObject{r.raster}
	for i := range r.labels {
		r.labels[i] = canvas.NewText("", color.White)
		r.objects = append(r.objects, r.labels[i])
	}
	r.update()
	return r
}

type chartRenderer struct {
	chart   *chart
	raster  *canvas.Raster
	labels  [5]*canvas.Text
	objects []fyne.CanvasObject
}

func (r *chartRenderer) Destroy() {}

func (r *chartRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

// update refreshes the scale labels for the current data and theme.
func (r *chartRenderer) update() {
	top := r.chart.scale()
	for i, l := range r.labels {
		l.Hidden = r.chart.Format == nil
		if l.Hidden {
			continue
		}
		l.Text = r.chart.Format(top * float64(4-i) / 4)
		l.Color = theme.Color(theme.ColorNamePlaceHolder)
		l.TextSize = theme.Size(theme.SizeNameCaptionText)
		l.Alignment = fyne.TextAlignTrailing
	}
}

func (r *chartRenderer) labelSize() fyne.Size {
	if r.chart.Format == nil {
		return fyne.Size{}
	}

	var size fyne.Size
	for _, l := range r.labels {
		size = size.Max(l.MinSize())
	}
	return size
}

func (r *chartRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.labelSize().Width+60, r.chart.Height)
}

func (r *chartRenderer) Layout(size fyne.Size) {
	text := r.labelSize()
	if text.Width == 0 {
		r.raster.Move(fyne.NewPos(0, 0))
		r.raster.Resize(size)
		return
	}

	// the plot is inset by half a line of text so the labels centre on the grid
	left := text.Width + theme.Padding()
	plot := fyne.NewSize(size.Width-left, size.Height-text.Height)
	r.raster.Move(fyne.NewPos(left, text.Height/2))
	r.raster.Resize(plot)
	for i, l := range r.labels {
		l.Move(fyne.NewPos(0, plot.Height*float32(i)/4))
		l.Resize(fyne.NewSize(text.Width, text.Height))
	}
}

func (r *chartRenderer) Refresh() {
	r.update()
	r.Layout(r.chart.Size())
	for _, l := range r.labels {
		l.Refresh()
	}
	r.raster.Refresh()
}

func (r *chartRenderer) draw(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if w < 4 || h < 4 {
		return img
	}

	// work out how many pixels there are to each unit of size
	px := float32(1)
	if width := r.raster.Size().Width; width > 0 {
		px = float32(w) / width
	}

	if r.chart.Grid {
		line := toNRGBA(theme.Color(theme.ColorNameSeparator))
		thick := int(px + 0.5)
		if thick < 1 {
			thick = 1
		}
		for i := 0; i <= 4; i++ {
			y := (h - thick) * i / 4
			fillRect(img, 0, y, w, y+thick, line)
		}
		for i := 0; i <= 6; i++ {
			x := (w - thick) * i / 6
			fillRect(img, x, 0, x+thick, h, line)
		}
	}

	top := r.chart.scale()
	slots := r.chart.Points
	if slots < 2 {
		slots = 2
	}
	for _, s := range r.chart.Series {
		values := lastValues(s.Values, slots)
		if len(values) < 2 {
			continue
		}

		width := s.Width
		if width == 0 {
			width = 2
		}
		stroke := width * px
		pad := stroke / 2
		span := float32(h) - stroke

		// the newest value sits on the right edge, older ones step back from it
		pts := make([]point, len(values))
		for i, v := range values {
			slot := slots - len(values) + i
			pts[i] = point{
				x: float32(slot) / float32(slots-1) * float32(w-1),
				y: pad + float32(1-clamp(v/top, 0, 1))*span,
			}
		}
		pts = smooth(pts, pad, pad+span)

		if s.Fill {
			fillBelow(img, pts, s.Color)
		}
		strokeLine(img, pts, stroke, s.Color)
	}
	return img
}

type point struct {
	x, y float32
}

// smooth turns the points into a curve that passes through each of them.
func smooth(pts []point, minY, maxY float32) []point {
	if len(pts) < 3 {
		return pts
	}

	const steps = 8
	at := func(i int) point {
		if i < 0 {
			return pts[0]
		}
		if i >= len(pts) {
			return pts[len(pts)-1]
		}
		return pts[i]
	}

	out := make([]point, 0, (len(pts)-1)*steps+1)
	for i := 0; i < len(pts)-1; i++ {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		for j := 0; j < steps; j++ {
			t := float32(j) / steps
			t2, t3 := t*t, t*t*t
			y := 0.5 * (2*p1.y + (p2.y-p0.y)*t + (2*p0.y-5*p1.y+4*p2.y-p3.y)*t2 + (3*p1.y-p0.y-3*p2.y+p3.y)*t3)
			y = float32(math.Min(math.Max(float64(y), float64(minY)), float64(maxY)))
			out = append(out, point{x: p1.x + (p2.x-p1.x)*t, y: y})
		}
	}
	return append(out, pts[len(pts)-1])
}

// fillBelow shades the area under the line, fading out towards the bottom.
func fillBelow(img *image.RGBA, pts []point, c color.NRGBA) {
	h := img.Bounds().Dy()
	seg := 0
	for x := int(math.Ceil(float64(pts[0].x))); x <= int(pts[len(pts)-1].x); x++ {
		for seg < len(pts)-2 && pts[seg+1].x < float32(x) {
			seg++
		}
		a, b := pts[seg], pts[seg+1]
		y := a.y
		if b.x > a.x {
			y += (b.y - a.y) * (float32(x) - a.x) / (b.x - a.x)
		}

		start := int(y)
		for py := start; py < h; py++ {
			alpha := 0.42 - 0.36*float32(py)/float32(h)
			if py == start {
				alpha *= 1 - (y - float32(start))
			}
			blend(img, x, py, c, alpha)
		}
	}
}

// strokeLine draws the line as a series of joined segments with round corners.
func strokeLine(img *image.RGBA, pts []point, width float32, c color.NRGBA) {
	b := img.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	half := width / 2

	for i, p := range pts {
		// a small circle at each point rounds off the joins and the ends
		const sides = 10
		for j := 0; j <= sides; j++ {
			angle := -2 * math.Pi * float64(j) / sides
			x := p.x + half*float32(math.Cos(angle))
			y := p.y + half*float32(math.Sin(angle))
			if j == 0 {
				z.MoveTo(x, y)
			} else {
				z.LineTo(x, y)
			}
		}
		z.ClosePath()

		if i == len(pts)-1 {
			break
		}
		q := pts[i+1]
		dx, dy := q.x-p.x, q.y-p.y
		length := float32(math.Hypot(float64(dx), float64(dy)))
		if length == 0 {
			continue
		}
		nx, ny := -dy/length*half, dx/length*half
		z.MoveTo(p.x+nx, p.y+ny)
		z.LineTo(q.x+nx, q.y+ny)
		z.LineTo(q.x-nx, q.y-ny)
		z.LineTo(p.x-nx, p.y-ny)
		z.ClosePath()
	}

	z.Draw(img, b, image.NewUniform(c), image.Point{})
}

func fillRect(img *image.RGBA, x1, y1, x2, y2 int, c color.NRGBA) {
	for y := y1; y < y2; y++ {
		for x := x1; x < x2; x++ {
			blend(img, x, y, c, 1)
		}
	}
}

// blend draws the colour over a pixel at the given opacity.
func blend(img *image.RGBA, x, y int, c color.NRGBA, alpha float32) {
	if !(image.Point{X: x, Y: y}).In(img.Rect) {
		return
	}

	a := alpha * float32(c.A) / 255
	i := img.PixOffset(x, y)
	pix := img.Pix[i : i+4 : i+4]
	pix[0] = uint8(float32(c.R)*a + float32(pix[0])*(1-a))
	pix[1] = uint8(float32(c.G)*a + float32(pix[1])*(1-a))
	pix[2] = uint8(float32(c.B)*a + float32(pix[2])*(1-a))
	pix[3] = uint8(255*a + float32(pix[3])*(1-a))
}

func toNRGBA(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

// mix blends from one colour towards another by the given amount.
func mix(from, to color.Color, amount float32) color.NRGBA {
	a, b := toNRGBA(from), toNRGBA(to)
	part := func(x, y uint8) uint8 {
		return uint8(float32(x) + (float32(y)-float32(x))*amount)
	}
	return color.NRGBA{R: part(a.R, b.R), G: part(a.G, b.G), B: part(a.B, b.B), A: part(a.A, b.A)}
}
