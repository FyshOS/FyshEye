package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	colName = iota
	colPID
	colUser
	colCPU
	colMemory
)

var processColumns = []string{"Name", "PID", "User", "CPU", "Memory"}

// processList is the searchable, sortable list of everything running.
type processList struct {
	m *monitor

	search *widget.Entry
	count  *widget.Label
	table  *widget.Table

	shown   []procInfo
	sortCol int
	reverse bool
}

func (g *gui) setupProcesses(m *monitor) *processList {
	p := &processList{m: m, sortCol: colCPU}

	p.search = widget.NewEntry()
	p.search.SetPlaceHolder("Search by name, user or PID")
	p.search.OnChanged = func(string) {
		p.table.ScrollToTop()
		p.update()
	}
	p.search.ActionItem = widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() {
		p.search.SetText("")
	})
	p.count = widget.NewLabel("")

	p.table = widget.NewTableWithHeaders(
		func() (int, int) {
			return len(p.shown), len(processColumns)
		},
		newProcessCell,
		p.updateCell)
	p.table.ShowHeaderColumn = false
	p.table.CreateHeader = func() fyne.CanvasObject {
		b := widget.NewButton("", nil)
		b.Importance = widget.LowImportance
		b.IconPlacement = widget.ButtonIconTrailingText
		return b
	}
	p.table.UpdateHeader = p.updateHeader
	p.table.OnSelected = func(widget.TableCellID) {
		p.table.UnselectAll() // the rows move as usage changes, so a selection means little
	}

	top := container.NewBorder(nil, nil, nil, p.count, p.search)
	list := newCard(nil, fitTable(p.table, 6, 0, 90, 130, 90, 110))

	g.processesTab.Layout = layout.NewBorderLayout(top, nil, nil, nil)
	g.processesTab.Objects = []fyne.CanvasObject{top, list}
	return p
}

func numericColumn(col int) bool {
	return col == colPID || col == colCPU || col == colMemory
}

func (p *processList) updateCell(id widget.TableCellID, cell fyne.CanvasObject) {
	if id.Row >= len(p.shown) {
		return
	}

	info := p.shown[id.Row]
	switch id.Col {
	case colName:
		setProcessCell(cell, info.Name, fyne.TextAlignLeading, p.m.icon(info))
	case colPID:
		setProcessCell(cell, strconv.Itoa(int(info.PID)), fyne.TextAlignTrailing, nil)
	case colUser:
		setProcessCell(cell, info.User, fyne.TextAlignLeading, nil)
	case colCPU:
		setProcessCell(cell, fmt.Sprintf("%.1f%%", info.CPU), fyne.TextAlignTrailing, nil)
	case colMemory:
		setProcessCell(cell, formatBytes(float64(info.Memory)), fyne.TextAlignTrailing, nil)
	}
}

func (p *processList) updateHeader(id widget.TableCellID, cell fyne.CanvasObject) {
	b := cell.(*widget.Button)
	col := id.Col
	b.Text = processColumns[col]
	b.Alignment = widget.ButtonAlignLeading
	if numericColumn(col) {
		b.Alignment = widget.ButtonAlignTrailing
	}

	b.Icon = nil
	if col == p.sortCol {
		// numbers start with the largest first, so their arrows point the other way
		if p.reverse != numericColumn(col) {
			b.Icon = theme.MoveDownIcon()
		} else {
			b.Icon = theme.MoveUpIcon()
		}
	}
	b.OnTapped = func() {
		p.sortBy(col)
	}
	b.Refresh()
}

// sortBy orders the list by a column, or flips the order if it already is.
func (p *processList) sortBy(col int) {
	if p.sortCol == col {
		p.reverse = !p.reverse
	} else {
		p.sortCol, p.reverse = col, false
	}
	p.update()
}

func (p *processList) less(a, b procInfo) bool {
	switch p.sortCol {
	case colName:
		if x, y := strings.ToLower(a.Name), strings.ToLower(b.Name); x != y {
			return x < y
		}
	case colUser:
		if a.User != b.User {
			return a.User < b.User
		}
	case colCPU:
		if a.CPU != b.CPU {
			return a.CPU > b.CPU
		}
	case colMemory:
		if a.Memory != b.Memory {
			return a.Memory > b.Memory
		}
	}
	return a.PID < b.PID
}

func (p *processList) update() {
	all := p.m.latest.Procs
	query := strings.ToLower(strings.TrimSpace(p.search.Text))

	shown := make([]procInfo, 0, len(all))
	for _, info := range all {
		if query == "" || strings.Contains(strings.ToLower(info.Name), query) ||
			strings.Contains(strings.ToLower(info.User), query) ||
			strings.Contains(strconv.Itoa(int(info.PID)), query) {
			shown = append(shown, info)
		}
	}

	sort.SliceStable(shown, func(i, j int) bool {
		if p.reverse {
			return p.less(shown[j], shown[i])
		}
		return p.less(shown[i], shown[j])
	})
	p.shown = shown

	if len(shown) == len(all) {
		p.count.SetText(fmt.Sprintf("%d processes", len(all)))
	} else {
		p.count.SetText(fmt.Sprintf("%d of %d processes", len(shown), len(all)))
	}
	p.table.Refresh()
}
