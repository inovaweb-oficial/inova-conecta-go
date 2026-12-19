// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package sysinfo mede CPU, memória e disco: do processo, do contêiner (limites
// do Docker, cgroup v2) e da máquina. No Linux lê /proc e /sys/fs/cgroup; nos
// outros sistemas só os números do próprio processo vêm preenchidos.
package sysinfo

import (
	"context"
	"runtime"
	"time"
)

// Snapshot é a foto dos recursos num instante.
type Snapshot struct {
	At        time.Time  `json:"at"`
	OS        string     `json:"os"`
	CPUs      int        `json:"cpus"`
	Process   Process    `json:"process"`
	Container *Container `json:"container,omitempty"` // só dentro de contêiner com cgroup v2
	Host      *Host      `json:"host,omitempty"`
	Disk      *Disk      `json:"disk,omitempty"`
	Note      string     `json:"note,omitempty"`
}

// Process: o próprio Inova Conecta Go.
type Process struct {
	CPUPercent float64 `json:"cpuPercent"` // % de UM núcleo (100 = um núcleo inteiro); -1 = não medido
	RSSMB      float64 `json:"rssMB"`      // memória residente (Linux); 0 = não medido
	HeapMB     float64 `json:"heapMB"`     // memória do Go em uso
	SysMB      float64 `json:"sysMB"`      // memória que o Go pegou do sistema
	Goroutines int     `json:"goroutines"`
}

// Container: limites e uso do contêiner (cgroup v2).
type Container struct {
	MemoryUsedMB  float64 `json:"memoryUsedMB"`
	MemoryLimitMB float64 `json:"memoryLimitMB"` // 0 = sem limite
	MemoryPercent float64 `json:"memoryPercent"` // 0 sem limite
	CPULimit      float64 `json:"cpuLimit"`      // núcleos; 0 = sem limite
}

// Host: a máquina (como o contêiner vê).
type Host struct {
	CPUPercent    float64 `json:"cpuPercent"` // uso total, 0 a 100
	MemoryTotalMB float64 `json:"memoryTotalMB"`
	MemoryUsedMB  float64 `json:"memoryUsedMB"` // total - disponível
	MemoryPercent float64 `json:"memoryPercent"`
	Load1         float64 `json:"load1"`
}

// Disk: o disco onde o serviço roda.
type Disk struct {
	Path        string  `json:"path"`
	TotalGB     float64 `json:"totalGB"`
	FreeGB      float64 `json:"freeGB"`
	UsedPercent float64 `json:"usedPercent"`
}

// Take mede tudo. A CPU é medida numa janela curta (sample), por isso a
// chamada leva esse tempo.
func Take(ctx context.Context, sample time.Duration) Snapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	s := Snapshot{
		At: time.Now(), OS: runtime.GOOS, CPUs: runtime.NumCPU(),
		Process: Process{
			CPUPercent: -1,
			HeapMB:     round(float64(mem.HeapAlloc) / mb),
			SysMB:      round(float64(mem.Sys) / mb),
			Goroutines: runtime.NumGoroutine(),
		},
	}
	fill(ctx, &s, sample)
	return s
}

const mb = 1 << 20

func round(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

func percent(part, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return round(part / total * 100)
}
