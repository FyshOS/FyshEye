package main

import (
	"fmt"
	"os/user"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/shirou/gopsutil/v4/process"
)

const (
	colName = iota
	colPID
	colUser
	colCPU
	colMemory
)

var processColumns = []string{"Name", "PID", "User", "CPU", "Memory"}

const (
	filterApps = "My apps"
	filterMine = "My processes"
	filterAll  = "All processes"
)

// processList is the searchable, sortable list of everything running.
type processList struct {
	m *monitor

	search *widget.Entry
	filter *widget.Select
	me     string // the user running this app, empty if it is not known
	count  *widget.Label
	table  *widget.Table

	all     []procInfo // every process, as of the last update shown
	shown   []procInfo // those matching the search, in the order listed
	sortCol int
	reverse bool

	win         fyne.Window
	paused      bool
	selected    int32 // PID of the chosen process, 0 for none
	pause       *widget.Button
	quit, force *widget.Button
}

func (g *gui) setupProcesses(m *monitor) *processList {
	p := &processList{m: m, sortCol: colCPU, win: g.win}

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

	// only the current user's apps are listed until asked for the rest
	p.filter = widget.NewSelect([]string{filterApps, filterMine, filterAll}, nil)
	p.filter.Selected = filterApps
	if u, err := user.Current(); err == nil {
		p.me = u.Username
	} else {
		p.filter.Selected = filterAll
		p.filter.Disable()
	}
	p.filter.OnChanged = func(string) {
		p.table.ScrollToTop()
		p.update()
	}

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
	p.table.OnSelected = func(id widget.TableCellID) {
		// rows move as usage changes, so keep track of the process and not the row
		p.table.UnselectAll()
		if id.Row < 0 || id.Row >= len(p.shown) {
			return
		}
		if pid := p.shown[id.Row].PID; pid == p.selected {
			p.selected = 0
		} else {
			p.selected = pid
		}
		p.update()
	}

	p.pause = widget.NewButtonWithIcon("", theme.MediaPauseIcon(), p.togglePause)
	p.quit = widget.NewButton("Quit", func() {
		p.confirmEnd(false)
	})
	p.force = widget.NewButton("Force Quit", func() {
		p.confirmEnd(true)
	})
	p.force.Importance = widget.DangerImportance
	p.quit.Disable()
	p.force.Disable()

	top := container.NewBorder(nil, nil, p.filter, container.NewHBox(p.count, p.pause, p.quit, p.force), p.search)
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
	selectProcessCell(cell, info.PID == p.selected)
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

// togglePause holds the list still so it can be read, or lets it update again.
func (p *processList) togglePause() {
	p.paused = !p.paused
	if p.paused {
		p.pause.SetIcon(theme.MediaPlayIcon())
	} else {
		p.pause.SetIcon(theme.MediaPauseIcon())
	}
	p.update()
}

// chosen returns the selected process, if it is still running.
func (p *processList) chosen() (procInfo, bool) {
	for _, info := range p.all {
		if info.PID == p.selected {
			return info, true
		}
	}
	return procInfo{}, false
}

// confirmEnd checks that the selected process should be ended, then asks it
// to quit or, when forced, stops it without giving it the chance to tidy up.
func (p *processList) confirmEnd(force bool) {
	info, ok := p.chosen()
	if !ok {
		return
	}

	title := "Quit Process"
	message := fmt.Sprintf("Ask %s (PID %d) to quit?", info.Name, info.PID)
	if force {
		title = "Force Quit Process"
		message = fmt.Sprintf("Force %s (PID %d) to quit?\nAny unsaved changes in it will be lost.", info.Name, info.PID)
	}
	confirm := dialog.NewConfirm(title, message, func(yes bool) {
		if !yes {
			return
		}
		if err := endProcess(info, force); err != nil {
			dialog.ShowError(err, p.win)
			return
		}
		p.m.refreshNow()
	}, p.win)
	confirm.SetConfirmText(strings.TrimSuffix(title, " Process"))
	confirm.SetDismissText("Cancel")
	if force {
		confirm.SetConfirmImportance(widget.DangerImportance)
	}
	confirm.Show()
}

func endProcess(info procInfo, force bool) error {
	proc, err := process.NewProcess(info.PID)
	if err != nil {
		return fmt.Errorf("%s is no longer running", info.Name)
	}
	// make sure the PID has not been taken by something else in the meantime
	if name, err := proc.Name(); err != nil || name != info.Name {
		return fmt.Errorf("%s is no longer running", info.Name)
	}

	if force {
		err = proc.Kill()
	} else {
		err = proc.Terminate()
	}
	if err != nil {
		return fmt.Errorf("could not quit %s: %w", info.Name, err)
	}
	return nil
}

func (p *processList) update() {
	if !p.paused || p.all == nil {
		p.all = p.m.latest.Procs
	}
	all := p.all
	if scope := p.filter.Selected; scope != filterAll {
		all = make([]procInfo, 0, len(p.all))
		for _, info := range p.all {
			if info.User != p.me {
				continue
			}
			// an app is a process that has an icon, which can take a moment
			// to load, the list being updated again once it has
			if scope == filterApps && p.m.icons.get(info.Exe) == nil {
				continue
			}
			all = append(all, info)
		}
	}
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

	count := fmt.Sprintf("%d processes", len(all))
	if len(shown) != len(all) {
		count = fmt.Sprintf("%d of %d processes", len(shown), len(all))
	}
	if p.paused {
		count += " · paused"
	}
	p.count.SetText(count)

	// forget the selection once its process has gone or been filtered out
	listed := false
	for _, info := range shown {
		if info.PID == p.selected {
			listed = true
			break
		}
	}
	if !listed {
		p.selected = 0
	}
	if p.selected == 0 {
		p.quit.Disable()
		p.force.Disable()
	} else {
		p.quit.Enable()
		p.force.Enable()
	}
	p.table.Refresh()
}
