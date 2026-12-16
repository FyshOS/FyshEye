package main

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
)

const (
	prefInterval  = "refreshInterval" // milliseconds
	prefWindow    = "historyWindow"   // seconds
	prefVolume    = "storageVolume"
	prefInterface = "networkInterface"
	prefPerCore   = "showPerCore"
)

// monitor gathers a sample of the system at each refresh interval, keeps the
// history used by the graphs and passes each sample on to the screens.
type monitor struct {
	app     fyne.App
	sampler *sampler
	icons   *iconCache

	mu       sync.Mutex
	interval time.Duration
	wake     chan struct{}

	window  int // seconds of history to show
	perCore bool

	latest                       sample
	cpu, mem, swap               history
	diskRead, diskWrit, diskBoth history
	netDown, netUp               history
	cores                        []*history

	onSample []func()
}

func newMonitor(a fyne.App) *monitor {
	p := a.Preferences()
	m := &monitor{
		app:      a,
		sampler:  newSampler(),
		icons:    newIconCache(),
		interval: time.Duration(p.IntWithFallback(prefInterval, 1000)) * time.Millisecond,
		window:   p.IntWithFallback(prefWindow, 60),
		perCore:  p.BoolWithFallback(prefPerCore, true),
		wake:     make(chan struct{}, 1),
	}
	if m.interval < 250*time.Millisecond {
		m.interval = time.Second
	}
	if m.window < 10 {
		m.window = 60
	}
	m.sampler.configure(p.String(prefVolume), p.String(prefInterface))
	m.icons.onLoad = m.notify
	return m
}

// icon returns the icon to show for a process. Those without one get an
// empty image, so that the names in a list still line up.
func (m *monitor) icon(p procInfo) fyne.Resource {
	if res := m.icons.get(p.Exe); res != nil {
		return res
	}
	return iconNone
}

// points is how many samples fit in the chosen history window.
func (m *monitor) points() int {
	n := int(time.Duration(m.window)*time.Second/m.getInterval()) + 1
	if n < 2 {
		n = 2
	}
	if n > historyLimit {
		n = historyLimit
	}
	return n
}

func (m *monitor) getInterval() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.interval
}

// setInterval changes how often the system is sampled. As the graphs plot one
// point per sample the history is started again.
func (m *monitor) setInterval(d time.Duration) {
	m.mu.Lock()
	changed := m.interval != d
	m.interval = d
	m.mu.Unlock()
	if !changed {
		return
	}

	m.app.Preferences().SetInt(prefInterval, int(d/time.Millisecond))
	m.resetHistory()
	m.refreshNow()
}

func (m *monitor) setWindow(seconds int) {
	m.window = seconds
	m.app.Preferences().SetInt(prefWindow, seconds)
	m.notify()
}

func (m *monitor) setPerCore(show bool) {
	m.perCore = show
	m.app.Preferences().SetBool(prefPerCore, show)
	m.notify()
}

func (m *monitor) setVolume(mount string) {
	m.app.Preferences().SetString(prefVolume, mount)
	m.applySources()
}

func (m *monitor) setInterface(name string) {
	m.app.Preferences().SetString(prefInterface, name)
	m.netDown.reset()
	m.netUp.reset()
	m.applySources()
}

func (m *monitor) applySources() {
	p := m.app.Preferences()
	m.sampler.configure(p.String(prefVolume), p.String(prefInterface))
	m.refreshNow()
}

func (m *monitor) resetHistory() {
	for _, h := range []*history{&m.cpu, &m.mem, &m.swap, &m.diskRead, &m.diskWrit, &m.diskBoth, &m.netDown, &m.netUp} {
		h.reset()
	}
	for _, h := range m.cores {
		h.reset()
	}
}

// refreshNow asks for a sample without waiting for the interval to pass.
func (m *monitor) refreshNow() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *monitor) notify() {
	for _, fn := range m.onSample {
		fn()
	}
}

func (m *monitor) record(s sample) {
	m.latest = s
	m.cpu.add(s.CPU)
	m.mem.add(s.MemPercent)
	m.swap.add(s.SwapPercent)
	m.diskRead.add(s.DiskRead)
	m.diskWrit.add(s.DiskWrit)
	m.diskBoth.add(s.DiskRead + s.DiskWrit)
	m.netDown.add(s.NetDown)
	m.netUp.add(s.NetUp)

	for len(m.cores) < len(s.PerCore) {
		m.cores = append(m.cores, &history{})
	}
	for i, v := range s.PerCore {
		m.cores[i].add(v)
	}
}

// start samples in the background, handing each result to the screens.
func (m *monitor) start() {
	go func() {
		m.sampler.prime()
		time.Sleep(400 * time.Millisecond)

		for {
			s := m.sampler.collect()
			fyne.Do(func() {
				m.record(s)
				m.notify()
			})

			select {
			case <-time.After(m.getInterval()):
			case <-m.wake:
				// leave long enough since the last sample for the rates to be meaningful
				time.Sleep(250 * time.Millisecond)
			}
		}
	}()
}
