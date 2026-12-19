// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import "encoding/binary"

// OpusSeconds calcula a duração de um ogg/opus lendo as páginas: posição
// (granule) da última página menos o "pre-skip" do cabeçalho, a 48 kHz.
func OpusSeconds(data []byte) (int, bool) {
	if !IsOggOpus(data) {
		return 0, false
	}
	var preSkip uint64
	var last uint64
	found := false
	for pos := 0; pos+27 <= len(data); {
		if string(data[pos:pos+4]) != "OggS" {
			return 0, false
		}
		segments := int(data[pos+26])
		if pos+27+segments > len(data) {
			break
		}
		size := 0
		for _, s := range data[pos+27 : pos+27+segments] {
			size += int(s)
		}
		body := pos + 27 + segments
		if body+size > len(data) {
			break
		}
		if pos == 0 && size >= 12 && string(data[body:body+8]) == "OpusHead" {
			preSkip = uint64(binary.LittleEndian.Uint16(data[body+10 : body+12]))
		}
		if g := binary.LittleEndian.Uint64(data[pos+6 : pos+14]); g != ^uint64(0) {
			last = g
			found = true
		}
		pos = body + size
	}
	if !found || last <= preSkip {
		return 0, found
	}
	samples := last - preSkip
	return int((samples + 47999) / 48000), true
}
