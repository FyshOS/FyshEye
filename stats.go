package main

import (
	"bufio"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// procInfo describes a single running process at the time of a sample.
type procInfo struct {
	PID    int32
	Name   string
	Exe    string // path of the program, if it could be read
	User   string
	CPU    float64 // percent of a single core, like top
	Memory uint64  // bytes in use, as the system's own monitor counts them
}

// volumeInfo describes the usage of a mounted volume.
type volumeInfo struct {
	Mount       string
	Used, Total uint64
	Percent     float64
}

// sample is one reading of everything the app displays.
type sample struct {
	CPU     float64
	PerCore []float64
	Cores   int
	Load    [3]float64

	MemUsed, MemTotal   uint64
	MemPercent          float64
	SwapUsed, SwapTotal uint64
	SwapPercent         float64

	Volume             volumeInfo // the volume chosen in settings
	Volumes            []volumeInfo
	DiskRead, DiskWrit float64 // bytes per second

	Interfaces       []string
	NetDown, NetUp   float64 // bytes per second
	NetRecv, NetSent uint64  // totals since boot

	Procs  []procInfo
	Uptime uint64
}

type procMeta struct {
	name, user, exe string
	cpuTime         float64
}

// sampler reads system statistics, remembering the previous counters so that
// rates can be calculated between two readings.
type sampler struct {
	mu     sync.Mutex
	volume string // mount point to report, "" for the default
	iface  string // network interface to report, "" for all

	last               time.Time
	diskRead, diskWrit uint64
	netRecv, netSent   uint64
	netIface           string
	haveDisk, haveNet  bool

	procs map[int32]*procMeta
	users map[uint32]string
}

func newSampler() *sampler {
	return &sampler{procs: make(map[int32]*procMeta), users: make(map[uint32]string)}
}

func (s *sampler) configure(volume, iface string) {
	s.mu.Lock()
	s.volume, s.iface = volume, iface
	s.mu.Unlock()
}

// prime takes the baseline reading that the first real sample is compared to.
func (s *sampler) prime() {
	cpu.Percent(0, false)
	cpu.Percent(0, true)
	s.collect()
}

func (s *sampler) collect() sample {
	s.mu.Lock()
	volume, iface := s.volume, s.iface
	s.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(s.last).Seconds()
	first := s.last.IsZero() || elapsed <= 0
	s.last = now

	var out sample
	if pct, err := cpu.Percent(0, false); err == nil && len(pct) > 0 {
		out.CPU = clamp(pct[0], 0, 100)
	}
	if pct, err := cpu.Percent(0, true); err == nil {
		out.PerCore = pct
	}
	out.Cores = len(out.PerCore)
	if out.Cores == 0 {
		out.Cores = runtime.NumCPU()
	}
	if avg, err := load.Avg(); err == nil {
		out.Load = [3]float64{avg.Load1, avg.Load5, avg.Load15}
	}

	if vm, err := mem.VirtualMemory(); err == nil {
		out.MemUsed, out.MemTotal, out.MemPercent = vm.Used, vm.Total, vm.UsedPercent
	}
	if sw, err := mem.SwapMemory(); err == nil {
		out.SwapUsed, out.SwapTotal, out.SwapPercent = sw.Used, sw.Total, sw.UsedPercent
	}

	out.Volumes = volumes()
	out.Volume = pickVolume(out.Volumes, volume)

	read, writ, ok := diskCounters()
	if ok && s.haveDisk && !first {
		out.DiskRead = rate(read, s.diskRead, elapsed)
		out.DiskWrit = rate(writ, s.diskWrit, elapsed)
	}
	s.diskRead, s.diskWrit, s.haveDisk = read, writ, ok

	var recv, sent uint64
	out.Interfaces, recv, sent, ok = netCounters(iface)
	if ok && s.haveNet && !first && s.netIface == iface {
		out.NetDown = rate(recv, s.netRecv, elapsed)
		out.NetUp = rate(sent, s.netSent, elapsed)
	}
	s.netRecv, s.netSent, s.haveNet, s.netIface = recv, sent, ok, iface
	out.NetRecv, out.NetSent = recv, sent

	out.Procs = s.processes(elapsed, first)
	out.Uptime, _ = host.Uptime()
	return out
}

func (s *sampler) processes(elapsed float64, first bool) []procInfo {
	list, err := process.Processes()
	if err != nil {
		return nil
	}

	seen := make(map[int32]bool, len(list))
	out := make([]procInfo, 0, len(list))
	for _, p := range list {
		meta, known := s.procs[p.Pid]
		if !known {
			name, err := p.Name()
			if err != nil || name == "" {
				continue
			}
			meta = &procMeta{name: name, user: s.username(p)}
			meta.exe, _ = p.Exe()
		}

		info := procInfo{PID: p.Pid, Name: meta.name, User: meta.user, Exe: meta.exe}
		if t, err := p.Times(); err == nil {
			total := t.User + t.System
			if known && !first && total >= meta.cpuTime {
				info.CPU = (total - meta.cpuTime) / elapsed * 100
			}
			meta.cpuTime = total
		}
		if bytes, ok := processFootprint(p.Pid); ok {
			info.Memory = bytes
		} else if m, err := p.MemoryInfo(); err == nil && m != nil {
			info.Memory = m.RSS
		}

		s.procs[p.Pid] = meta
		seen[p.Pid] = true
		out = append(out, info)
	}

	for pid := range s.procs {
		if !seen[pid] {
			delete(s.procs, pid)
		}
	}
	return out
}

func (s *sampler) username(p *process.Process) string {
	uids, err := p.Uids()
	if err != nil || len(uids) == 0 {
		return ""
	}
	if name, ok := s.users[uids[0]]; ok {
		return name
	}

	name := strconv.FormatUint(uint64(uids[0]), 10)
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	s.users[uids[0]] = name
	return name
}

func rate(now, before uint64, elapsed float64) float64 {
	if now < before || elapsed <= 0 {
		return 0
	}
	return float64(now-before) / elapsed
}

// volumes lists the real, mounted volumes with their usage.
func volumes() []volumeInfo {
	parts, err := disk.Partitions(false)
	if err != nil {
		return nil
	}

	var out []volumeInfo
	seen := make(map[string]bool)
	for _, p := range parts {
		switch p.Fstype {
		case "devfs", "autofs", "squashfs", "overlay", "tmpfs", "devtmpfs", "efivarfs":
			continue
		}
		if runtime.GOOS == "darwin" && strings.HasPrefix(p.Mountpoint, "/System/Volumes/") {
			continue // internal volumes sharing the space of "/"
		}
		if strings.HasPrefix(p.Mountpoint, "/boot") || strings.HasPrefix(p.Mountpoint, "/snap") {
			continue
		}
		if seen[p.Mountpoint] {
			continue
		}
		seen[p.Mountpoint] = true

		u, err := disk.Usage(p.Mountpoint)
		if err != nil || u.Total == 0 {
			continue
		}
		out = append(out, volumeInfo{Mount: p.Mountpoint, Used: u.Used, Total: u.Total, Percent: u.UsedPercent})
	}

	if len(out) == 0 {
		if u, err := disk.Usage("/"); err == nil {
			out = append(out, volumeInfo{Mount: "/", Used: u.Used, Total: u.Total, Percent: u.UsedPercent})
		}
	}
	return out
}

func pickVolume(list []volumeInfo, mount string) volumeInfo {
	if mount == "" {
		mount = "/"
	}
	for _, v := range list {
		if v.Mount == mount {
			return v
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return volumeInfo{Mount: mount}
}

// diskCounters totals the bytes read and written across the physical disks.
func diskCounters() (read, writ uint64, ok bool) {
	counters, err := disk.IOCounters()
	if err != nil || len(counters) == 0 {
		return 0, 0, false
	}

	for name, c := range counters {
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") ||
			strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "zram") {
			continue
		}
		if isPartitionOf(name, counters) {
			continue // already counted through the whole disk
		}
		read += c.ReadBytes
		writ += c.WriteBytes
	}
	return read, writ, true
}

// isPartitionOf reports whether name (like sda1 or nvme0n1p2) is a partition of
// another device in the list (sda, nvme0n1).
func isPartitionOf(name string, all map[string]disk.IOCountersStat) bool {
	base := strings.TrimRight(name, "0123456789")
	if base == name {
		return false
	}
	if _, ok := all[base]; ok {
		return true
	}
	if strings.HasSuffix(base, "p") {
		_, ok := all[strings.TrimSuffix(base, "p")]
		return ok
	}
	return false
}

// netCounters returns the interface names and the bytes received and sent on
// the chosen interface, or on all but the loopback when iface is empty.
func netCounters(iface string) (names []string, recv, sent uint64, ok bool) {
	counters, err := net.IOCounters(true)
	if err != nil {
		return nil, 0, 0, false
	}

	for _, c := range counters {
		loopback := c.Name == "lo" || c.Name == "lo0"
		if !loopback && (c.BytesRecv > 0 || c.BytesSent > 0) {
			names = append(names, c.Name)
		}
		if (iface == "" && !loopback) || (iface != "" && c.Name == iface) {
			recv += c.BytesRecv
			sent += c.BytesSent
		}
	}
	return names, recv, sent, true
}

// systemName returns the operating system name and version, such as
// "FyshOS", "v0.5.0".
func systemName() (name, version string) {
	if f, err := os.Open("/etc/os-release"); err == nil {
		defer f.Close()
		values := make(map[string]string)
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			key, val, found := strings.Cut(scan.Text(), "=")
			if found {
				values[key] = strings.Trim(val, `"'`)
			}
		}
		name = values["NAME"]
		version = values["VERSION_ID"]
		if version == "" {
			version = values["VERSION"]
		}
	}

	if name == "" || version == "" {
		if info, err := host.Info(); err == nil {
			if name == "" {
				name = info.Platform
				if name == "darwin" {
					name = "macOS"
				}
			}
			if version == "" {
				version = info.PlatformVersion
			}
		}
	}
	if name == "" {
		name = runtime.GOOS
	}
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		version = "v" + version
	}
	return name, version
}

func hostName() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "unknown"
	}
	return name
}

func clamp(v, low, high float64) float64 {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}
