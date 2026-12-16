package main

import (
	_ "embed"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

//go:embed Icon.png
var iconData []byte

var appIcon = fyne.NewStaticResource("Icon.png", iconData)

func svgIcon(name, body string) fyne.Resource {
	return fyne.NewStaticResource(name+".svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+body+`</svg>`))
}

const (
	strokeGreen  = `fill="none" stroke="#2fe06a" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
	strokePurple = `fill="none" stroke="#b45cf5" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
	strokeBlue   = `fill="none" stroke="#1ea7f5" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
	strokeCyan   = `fill="none" stroke="#22d3ee" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`
)

var (
	iconCPU = svgIcon("cpu", `<path `+strokeGreen+` d="M6 6h12v12H6z M9 2v4 M15 2v4 M9 18v4 M15 18v4 M2 9h4 M2 15h4 M18 9h4 M18 15h4"/>`+
		`<path fill="#2fe06a" d="M9.5 9.5h5v5h-5z"/>`)
	iconMemory = svgIcon("memory", `<path `+strokePurple+` d="M3 6h18v10H3z M6 16v3 M10 16v3 M14 16v3 M18 16v3"/>`+
		`<path fill="#b45cf5" d="M6.5 9.5h2.5v3H6.5z M10.75 9.5h2.5v3h-2.5z M15 9.5h2.5v3H15z"/>`)
	iconStorage = svgIcon("storage", `<path `+strokeBlue+` d="M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z `+
		`M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6 M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>`)
	iconNetwork = svgIcon("network", `<path `+strokeCyan+` d="M8 21V4 M3.5 8.5L8 4l4.5 4.5 M16 3v17 M11.5 15.5L16 20l4.5-4.5"/>`)
	iconDown    = svgIcon("down", `<path `+strokeGreen+` stroke-width="3" d="M12 4v15 M5.5 12.5L12 19l6.5-6.5"/>`)
	iconUp      = svgIcon("up", `<path `+strokeCyan+` stroke-width="3" d="M12 20V5 M5.5 11.5L12 5l6.5 6.5"/>`)
	iconNone    = svgIcon("none", "")
)

// cardBackground is the rounded panel drawn behind a group of content. It is
// tinted with the accent colour if one is set and follows the current theme.
type cardBackground struct {
	widget.BaseWidget
	accent *color.NRGBA
}

func newCardBackground(accent *color.NRGBA) *cardBackground {
	c := &cardBackground{accent: accent}
	c.ExtendBaseWidget(c)
	return c
}

func (c *cardBackground) CreateRenderer() fyne.WidgetRenderer {
	r := &cardRenderer{card: c, rect: canvas.NewRectangle(color.Transparent)}
	r.rect.CornerRadius = 10
	r.rect.StrokeWidth = 1
	r.colors()
	return r
}

type cardRenderer struct {
	card *cardBackground
	rect *canvas.Rectangle
}

func (r *cardRenderer) colors() {
	if r.card.accent == nil {
		r.rect.FillColor = theme.Color(theme.ColorNameInputBackground)
		r.rect.StrokeColor = theme.Color(theme.ColorNameSeparator)
		return
	}

	bg := theme.Color(theme.ColorNameBackground)
	r.rect.FillColor = mix(bg, *r.card.accent, 0.16)
	r.rect.StrokeColor = mix(bg, *r.card.accent, 0.7)
}

func (r *cardRenderer) Destroy() {}

func (r *cardRenderer) Layout(size fyne.Size) {
	r.rect.Resize(size)
}

func (r *cardRenderer) MinSize() fyne.Size {
	return fyne.Size{}
}

func (r *cardRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.rect}
}

func (r *cardRenderer) Refresh() {
	r.colors()
	r.rect.Refresh()
}

func cardPadding() fyne.Layout {
	return layout.NewCustomPaddedLayout(8, 8, 12, 12)
}

// newCard places content on a card.
func newCard(accent *color.NRGBA, content fyne.CanvasObject) *fyne.Container {
	return container.NewStack(newCardBackground(accent), container.New(cardPadding(), content))
}

// wrapCard turns a container from the designed layout into a card, keeping its
// content and how that was arranged.
func wrapCard(c *fyne.Container) {
	inner := &fyne.Container{Layout: c.Layout, Objects: c.Objects}
	c.Layout = layout.NewStackLayout()
	c.Objects = []fyne.CanvasObject{newCardBackground(nil), container.New(cardPadding(), inner)}
}

// replaceObject swaps a placeholder from the designed layout for the real thing.
func replaceObject(c *fyne.Container, old, with fyne.CanvasObject) {
	for i, o := range c.Objects {
		if o == old {
			c.Objects[i] = with
		}
	}
}

// findTabs looks for the tab bar in the designed layout.
func findTabs(o fyne.CanvasObject) *container.AppTabs {
	switch t := o.(type) {
	case *container.AppTabs:
		return t
	case *fyne.Container:
		for _, child := range t.Objects {
			if tabs := findTabs(child); tabs != nil {
				return tabs
			}
		}
	}
	return nil
}

// tableFit sizes the columns of a table to fill the space it is given. A width
// of 0 marks the column that takes up whatever the others leave.
type tableFit struct {
	table  *widget.Table
	widths []float32
	rows   float32 // rows to allow for in the minimum size
	last   float32

	fits     int
	onResize func(rows int) // told how many rows fit, the header included
}

func fitTable(t *widget.Table, rows float32, widths ...float32) *fyne.Container {
	return container.New(&tableFit{table: t, widths: widths, rows: rows}, t)
}

func tableRowHeight() float32 {
	return widget.NewLabel("").MinSize().Height + theme.Padding()
}

func (f *tableFit) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	pad := theme.Padding()
	spare := size.Width - pad*float32(len(f.widths)-1)
	for _, w := range f.widths {
		spare -= w
	}
	if spare < 80 {
		spare = 80
	}

	if spare != f.last {
		f.last = spare
		for i, w := range f.widths {
			if w == 0 {
				w = spare
			}
			f.table.SetColumnWidth(i, w)
		}
	}
	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(size)

	// the last row has no padding after it, so allow for that when counting
	fits := int((size.Height + pad) / tableRowHeight())
	if f.onResize != nil && fits != f.fits {
		f.fits = fits
		f.onResize(fits)
	}
}

func (f *tableFit) MinSize([]fyne.CanvasObject) fyne.Size {
	width := float32(100)
	for _, w := range f.widths {
		width += w
	}
	return fyne.NewSize(width, tableRowHeight()*f.rows-theme.Padding())
}

// legendItem is a coloured dot with a label that can be updated.
type legendItem struct {
	label *widget.Label
	box   *fyne.Container
}

func newLegendItem(c color.Color, text string) *legendItem {
	dot := canvas.NewCircle(c)
	item := &legendItem{label: widget.NewLabel(text)}
	item.box = container.NewHBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSize(12, 12), dot)), item.label)
	return item
}

func newLegend(items ...*legendItem) *fyne.Container {
	row := container.NewHBox()
	for _, i := range items {
		row.Add(i.box)
	}
	return container.NewCenter(row)
}

// setLegend updates the text of the items and makes room for them again.
func setLegend(legend *fyne.Container, items map[*legendItem]string) {
	for item, text := range items {
		item.label.SetText(text)
	}
	legend.Layout.Layout(legend.Objects, legend.Size())
}

func boldLabel(text string) *widget.Label {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

// sizedIcon shows an icon at a set size, centred in the space it is given.
func sizedIcon(res fyne.Resource, size float32) fyne.CanvasObject {
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(size, size), widget.NewIcon(res)))
}

// newProcessCell makes a table cell of some text that can have an icon before it.
func newProcessCell() fyne.CanvasObject {
	l := widget.NewLabel("")
	l.Truncation = fyne.TextTruncateEllipsis
	icon := widget.NewIcon(nil)
	icon.Hide()
	highlight := canvas.NewRectangle(color.Transparent)
	highlight.Hide()
	return container.NewStack(highlight, container.NewBorder(nil, nil, icon, nil, l))
}

// selectProcessCell shows a cell from newProcessCell as part of the chosen row.
func selectProcessCell(cell fyne.CanvasObject, selected bool) {
	highlight := cell.(*fyne.Container).Objects[0].(*canvas.Rectangle)
	highlight.FillColor = theme.Color(theme.ColorNameSelection)
	if selected != highlight.Visible() {
		highlight.Hidden = !selected
	}
	highlight.Refresh()
}

// setProcessCell updates a cell from newProcessCell, a nil icon hiding it.
func setProcessCell(cell fyne.CanvasObject, text string, align fyne.TextAlign, res fyne.Resource) {
	c := cell.(*fyne.Container).Objects[1].(*fyne.Container)
	l, icon := c.Objects[0].(*widget.Label), c.Objects[1].(*widget.Icon)
	if res == nil {
		icon.Hide()
	} else {
		icon.SetResource(res)
		icon.Show()
	}
	l.Alignment = align
	l.SetText(text)
	c.Layout.Layout(c.Objects, c.Size())
}
