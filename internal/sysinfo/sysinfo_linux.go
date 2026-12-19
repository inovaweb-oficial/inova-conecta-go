// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

//go:build linux

package sysinfo

import (
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func fill(ctx context.Context, s *Snapshot, sample time.Duration) {
	// CPU: duas leituras com a janela no meio.
	p1, h1, hasP1, hasH1 := procCPU(), hostCPU(), false, false
	hasP1, hasH1 = p1 >= 0, h1.total > 0
	select {
	case <-ctx.Done():
	case <-time.After(sample):
	}
	p2, h2 := procCPU(), hostCPU()
	secs := sample.Seconds()
	if hasP1 && p2 >= 0 && secs > 0 {
		// ticks de CPU do processo -> % de um núcleo
		s.Process.CPUPercent = round((p2 - p1) / clockTicks / secs * 100)
	}

	if rss := procRSS(); rss > 0 {
		s.Process.RSSMB = round(rss / mb)
	}

	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		total, avail := parseMeminfo(string(b))
		if total > 0 {
			h := &Host{MemoryTotalMB: round(total / mb), MemoryUsedMB: round((total - avail) / mb), MemoryPercent: percent(total-avail, total)}
			if hasH1 && h2.total > h1.total {
				dt, di := h2.total-h1.total, h2.idle-h1.idle
				h.CPUPercent = percent(dt-di, dt)
			}
			if lb, err := os.ReadFile("/proc/loadavg"); err == nil {
				if f := strings.Fields(string(lb)); len(f) > 0 {
					h.Load1, _ = strconv.ParseFloat(f[0], 64)
				}
			}
			s.Host = h
		}
	}

	if c := cgroup(); c != nil {
		s.Container = c
	}

	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil {
		total := float64(st.Blocks) * float64(st.Bsize)
		free := float64(st.Bavail) * float64(st.Bsize)
		if total > 0 {
			s.Disk = &Disk{Path: "/", TotalGB: round(total / (1 << 30)), FreeGB: round(free / (1 << 30)), UsedPercent: percent(total-free, total)}
		}
	}
}

// clockTicks: ticks por segundo do /proc (USER_HZ, 100 em praticamente todo Linux).
const clockTicks = 100.0

// procCPU: utime + stime do processo, em ticks (-1 = não leu).
func procCPU() float64 {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return -1
	}
	return parseProcStat(string(b))
}

// parseProcStat lê utime (14) + stime (15) depois do nome entre parênteses.
func parseProcStat(s string) float64 {
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return -1
	}
	f := strings.Fields(s[i+1:])
	// depois do ')': state(3) ppid(4) ... utime(14) stime(15) -> índices 11 e 12
	if len(f) < 13 {
		return -1
	}
	u, err1 := strconv.ParseFloat(f[11], 64)
	st, err2 := strconv.ParseFloat(f[12], 64)
	if err1 != nil || err2 != nil {
		return -1
	}
	return u + st
}

type cpuTimes struct{ total, idle float64 }

func hostCPU() cpuTimes {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}
	}
	return parseHostStat(string(b))
}

// parseHostStat lê a linha "cpu" do /proc/stat (idle = idle + iowait).
func parseHostStat(s string) cpuTimes {
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != "cpu" {
			continue
		}
		var t cpuTimes
		for i, v := range f[1:] {
			n, _ := strconv.ParseFloat(v, 64)
			t.total += n
			if i == 3 || i == 4 {
				t.idle += n
			}
		}
		return t
	}
	return cpuTimes{}
}

func procRSS() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			return kbField(line)
		}
	}
	return 0
}

// parseMeminfo devolve MemTotal e MemAvailable em bytes.
func parseMeminfo(s string) (total, avail float64) {
	for _, line := range strings.Split(s, "\n") {
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			total = kbField(line)
		case strings.HasPrefix(line, "MemAvailable:"):
			avail = kbField(line)
		}
	}
	return total, avail
}

func kbField(line string) float64 {
	f := strings.Fields(line)
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.ParseFloat(f[1], 64)
	return n * 1024
}

// cgroup lê memória e CPU do contêiner (cgroup v2). nil fora de contêiner.
func cgroup() *Container {
	cur, err := os.ReadFile("/sys/fs/cgroup/memory.current")
	if err != nil {
		return nil
	}
	c := &Container{}
	used, _ := strconv.ParseFloat(strings.TrimSpace(string(cur)), 64)
	c.MemoryUsedMB = round(used / mb)
	if b, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if v := strings.TrimSpace(string(b)); v != "max" {
			limit, _ := strconv.ParseFloat(v, 64)
			c.MemoryLimitMB = round(limit / mb)
			c.MemoryPercent = percent(used, limit)
		}
	}
	if b, err := os.ReadFile("/sys/fs/cgroup/cpu.max"); err == nil {
		if f := strings.Fields(string(b)); len(f) == 2 && f[0] != "max" {
			quota, _ := strconv.ParseFloat(f[0], 64)
			period, _ := strconv.ParseFloat(f[1], 64)
			if period > 0 {
				c.CPULimit = round(quota / period)
			}
		}
	}
	return c
}
