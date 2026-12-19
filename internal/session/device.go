// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/store"
	"google.golang.org/protobuf/proto"
)

// configureDevice define como o aparelho se apresenta ao servidor.
//
// No pareamento (DeviceProps) o aparelho é registrado como navegador Chrome,
// com a versão do WhatsApp Web que a biblioteca usa: um aparelho de plataforma
// "desconhecida" e versão inventada foge do que um cliente web real manda.
// O nome aparece em "Aparelhos conectados" no celular.
//
// No login (BaseClientPayload) nada é alterado: a versão do sistema fica no
// padrão da biblioteca. Antes ela era trocada para "1.0.0" junto com o nome.
func configureDevice(name string) {
	v := store.GetWAVersion()
	store.DeviceProps.Os = proto.String(name)
	store.DeviceProps.PlatformType = waCompanionReg.DeviceProps_CHROME.Enum()
	store.DeviceProps.Version = &waCompanionReg.DeviceProps_AppVersion{
		Primary:   proto.Uint32(v[0]),
		Secondary: proto.Uint32(v[1]),
		Tertiary:  proto.Uint32(v[2]),
	}
}
