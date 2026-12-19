// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

//go:build !linux

package sysinfo

import (
	"context"
	"time"
)

// Fora do Linux (desenvolvimento no Windows/macOS): só os números do Go.
func fill(_ context.Context, s *Snapshot, _ time.Duration) {
	s.Note = "CPU, contêiner, máquina e disco só são medidos no Linux (produção em Docker)"
}
