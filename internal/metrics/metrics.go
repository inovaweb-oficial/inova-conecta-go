// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package metrics guarda contadores simples em memória e os escreve no formato
// de texto do Prometheus (GET /metrics). Sem dependência externa: cada contador
// é um atomic, e a escrita só acontece quando alguém pede a rota.
package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

type counter struct {
	name   string
	labels string // já formatado: {a="b",c="d"} ou vazio
	v      atomic.Uint64
}

var (
	mu       sync.RWMutex
	counters = map[string]*counter{}
	help     = map[string]string{}
)

// Describe registra o texto de ajuda de um contador (aparece em # HELP).
func Describe(name, text string) {
	mu.Lock()
	help[name] = text
	mu.Unlock()
}

// Inc soma 1 no contador. labels vêm em pares: "status", "connected", ...
func Inc(name string, labels ...string) { Add(name, 1, labels...) }

// Add soma n no contador.
func Add(name string, n uint64, labels ...string) {
	lbl := formatLabels(labels)
	k := name + lbl
	mu.RLock()
	c := counters[k]
	mu.RUnlock()
	if c == nil {
		mu.Lock()
		if c = counters[k]; c == nil {
			c = &counter{name: name, labels: lbl}
			counters[k] = c
		}
		mu.Unlock()
	}
	c.v.Add(n)
}

// Value devolve o valor atual (usado nos testes).
func Value(name string, labels ...string) uint64 {
	mu.RLock()
	defer mu.RUnlock()
	if c := counters[name+formatLabels(labels)]; c != nil {
		return c.v.Load()
	}
	return 0
}

// Gauge é um valor do momento (conexões no ar, memória...), calculado na hora
// em que a rota é pedida.
type Gauge struct {
	Name   string
	Help   string
	Labels []string
	Value  float64
}

// Write escreve os contadores e os valores do momento no formato do Prometheus.
func Write(w io.Writer, gauges []Gauge) {
	byName := map[string][]Gauge{}
	var gnames []string
	for _, g := range gauges {
		if _, ok := byName[g.Name]; !ok {
			gnames = append(gnames, g.Name)
		}
		byName[g.Name] = append(byName[g.Name], g)
	}
	sort.Strings(gnames)
	for _, n := range gnames {
		list := byName[n]
		if list[0].Help != "" {
			fmt.Fprintf(w, "# HELP %s %s\n", n, list[0].Help)
		}
		fmt.Fprintf(w, "# TYPE %s gauge\n", n)
		for _, g := range list {
			fmt.Fprintf(w, "%s%s %s\n", n, formatLabels(g.Labels), formatFloat(g.Value))
		}
	}

	mu.RLock()
	list := make([]*counter, 0, len(counters))
	for _, c := range counters {
		list = append(list, c)
	}
	helps := make(map[string]string, len(help))
	for k, v := range help {
		helps[k] = v
	}
	mu.RUnlock()
	sort.Slice(list, func(i, j int) bool {
		if list[i].name != list[j].name {
			return list[i].name < list[j].name
		}
		return list[i].labels < list[j].labels
	})
	last := ""
	for _, c := range list {
		if c.name != last {
			if h := helps[c.name]; h != "" {
				fmt.Fprintf(w, "# HELP %s %s\n", c.name, h)
			}
			fmt.Fprintf(w, "# TYPE %s counter\n", c.name)
			last = c.name
		}
		fmt.Fprintf(w, "%s%s %d\n", c.name, c.labels, c.v.Load())
	}
}

func formatLabels(pairs []string) string {
	if len(pairs) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(pairs[i])
		b.WriteString(`="`)
		b.WriteString(escape(pairs[i+1]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

func formatFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}
