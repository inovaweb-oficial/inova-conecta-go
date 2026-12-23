// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package httpapi

import (
	"net/http"
	"strings"

	"inova-conecta-go/internal/instances"
)

// Idioma das respostas da API própria. Sem cabeçalho (ou com português), tudo
// continua em português, como sempre foi. Com "Accept-Language: en", o
// diagnóstico vem em inglês e as mensagens de erro conhecidas são traduzidas
// pela tabela errEN. O painel manda o cabeçalho com o idioma escolhido.

// langWriter marca a resposta como "em inglês". Repassa Flush (SSE) e Unwrap
// (http.ResponseController) para não mudar o comportamento das rotas.
type langWriter struct {
	http.ResponseWriter
}

func (w langWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w langWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withLang embrulha a resposta quando o pedido prefere inglês.
func withLang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if prefersEnglish(r.Header.Get("Accept-Language")) {
			w = langWriter{w}
		}
		next.ServeHTTP(w, r)
	})
}

// prefersEnglish olha só o primeiro idioma da lista ("en", "en-US", "en;q=0.9").
func prefersEnglish(h string) bool {
	first := strings.TrimSpace(strings.SplitN(h, ",", 2)[0])
	first = strings.ToLower(strings.SplitN(first, ";", 2)[0])
	return first == "en" || strings.HasPrefix(first, "en-")
}

// isEnglish procura o langWriter também por dentro de outros embrulhos
// (ex.: o que conta os 401 do limite de tentativas).
func isEnglish(w http.ResponseWriter) bool {
	for w != nil {
		if _, ok := w.(langWriter); ok {
			return true
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return false
		}
		w = u.Unwrap()
	}
	return false
}

// tr escolhe o texto pelo idioma da resposta.
func tr(w http.ResponseWriter, pt, en string) string {
	if isEnglish(w) {
		return en
	}
	return pt
}

// errEN traduz as mensagens de erro da API própria. Chave = início da
// mensagem em português; o resto (detalhe depois de ": ") é mantido.
var errEN = []struct{ pt, en string }{
	{"JSON inválido", "invalid JSON"},
	{"e-mail inválido", "invalid email"},
	{"a tela de boas-vindas já foi respondida", "the welcome screen was already answered"},
	{"esta instalação já tem um e-mail salvo", "this installation already has a saved email"},
	{"informe o e-mail ou skip: true", "enter the email or skip: true"},
	{"recurso desligado", "feature turned off"},
	{"informe a fila", "enter the queue"},
	{"limite das filas precisa do RabbitMQ (AMQP_URL)", "the queue limit requires RabbitMQ (AMQP_URL)"},
	{"nome inválido: use de 1 a 64 letras, números, ponto, hífen ou sublinhado", "invalid name: use 1 to 64 letters, digits, dot, hyphen or underscore"},
	{"queueMaxLength precisa ser de 0 (sem limite) a 10000000", "queueMaxLength must be from 0 (no limit) to 10000000"},
	{"texto vazio", "empty text"},
	{"token inválido: de 16 a 128 caracteres, sem espaços", "invalid token: 16 to 128 characters, no spaces"},
	{"tempo esgotado", "timed out"},
	{"erro interno", "internal error"},
	{"nenhum QR disponível agora", "no QR available right now"},
	{"configurações do servidor indisponíveis", "server settings unavailable"},
	{"eventos em tempo real indisponíveis", "real-time events unavailable"},
	{"reinício indisponível", "restart unavailable"},
	{"chave do MCP indisponível", "MCP key unavailable"},
	{"segurança indisponível", "security unavailable"},
	{"muitas tentativas com chave inválida: este IP", "too many attempts with an invalid key: this IP"},
	{"maxFailures precisa ser de 0 (desligado) a 1000", "maxFailures must be from 0 (off) to 1000"},
	{"blockSeconds precisa ser de 60 (1 minuto) a 604800 (7 dias)", "blockSeconds must be from 60 (1 minute) to 604800 (7 days)"},
	{"allowIPs inválido", "invalid allowIPs"},
	{"outboundAllow inválido", "invalid outboundAllow"},
	{"chave de acesso ausente ou inválida", "missing or invalid access key"},
	{"chave de acesso ausente", "missing access key"},
	{"chave de acesso inválida", "invalid access key"},
	{"empresa (tenant) inválida: até 64 caracteres", "invalid tenant: up to 64 characters"},
	{"webhookUrl inválida: use http:// ou https://", "invalid webhookUrl: use http:// or https://"},
	{"evento desconhecido", "unknown event"},
	{"proxy: protocolo deve ser http, https ou socks5", "proxy: protocol must be http, https or socks5"},
	{"proxy: host inválido", "proxy: invalid host"},
	{"proxy: porta deve ser um número de 1 a 65535", "proxy: port must be a number from 1 to 65535"},
	{"proxy inválido", "invalid proxy"},
	{"a conexão não está conectada", "the connection is not connected"},
	{"a conexão não está esperando pareamento", "the connection is not waiting for pairing"},
	{"a conexão não tem webhook configurado", "the connection has no webhook configured"},
	{"a sessão foi encerrada", "the session was closed"},
	{"conexão não encontrada", "connection not found"},
	{"essa chave já é usada por outra conexão", "this key is already used by another connection"},
	{"history.from está no futuro", "history.from is in the future"},
	{"history.from é obrigatório quando history.to é informado", "history.from is required when history.to is given"},
	{"history.to não pode ser antes de history.from", "history.to cannot be before history.from"},
	{"history.from inválido", "invalid history.from"},
	{"history.to inválido", "invalid history.to"},
	{"history inválido", "invalid history"},
	{"use AAAA-MM-DD ou data e hora RFC3339", "use YYYY-MM-DD or an RFC3339 date and time"},
	{"não foi possível abrir a senha do proxy", "could not open the proxy password"},
	{"número inválido", "invalid number"},
	{"o servidor não respondeu a tempo para gerar o código", "the server did not answer in time to generate the code"},
	{"sessão sem pareamento salvo", "session without a saved pairing"},
	{"AMQP_URL não configurada", "AMQP_URL not configured"},
	{"AMQP_URL inválida", "invalid AMQP_URL"},
	{"RABBITMQ_MANAGEMENT_URL inválida", "invalid RABBITMQ_MANAGEMENT_URL"},
	{"RabbitMQ indisponível", "RabbitMQ unavailable"},
	{"RabbitMQ não configurado (AMQP_URL)", "RabbitMQ not configured (AMQP_URL)"},
	{"RabbitMQ respondeu", "RabbitMQ answered"},
	{"API de administração do RabbitMQ fora do ar", "RabbitMQ management API is down"},
	{"fila não encontrada", "queue not found"},
	{"não encontrado", "not found"},
	{"o RabbitMQ recusou a mensagem (nack)", "RabbitMQ rejected the message (nack)"},
}

// translateError devolve a mensagem em inglês quando ela começa por uma
// mensagem conhecida; o resto do texto (detalhes técnicos) fica igual.
func translateError(msg string) string {
	for _, e := range errEN {
		if strings.HasPrefix(msg, e.pt) {
			return translatePhrases(e.en + msg[len(e.pt):])
		}
	}
	return translatePhrases(msg)
}

// Trechos que aparecem no meio das mensagens (ex.: o bloqueio de endereço interno).
var phrasesEN = []struct{ pt, en string }{
	{"endereço interno bloqueado", "internal address blocked"},
	{"libere a rede em OUTBOUND_ALLOW_NETWORKS se for de confiança", "allow the network in OUTBOUND_ALLOW_NETWORKS if it is trusted"},
	{"está bloqueado por mais", "is blocked for another"},
	{"Desbloqueie no painel, aba Segurança", "Unblock it in the panel, Security tab"},
	{"não é IP nem rede (CIDR)", "is not an IP or network (CIDR)"},
	{"não é uma rede válida", "is not a valid network"},
	{"a TOKEN_ENCRYPTION_KEY não é a do servidor que fez este backup", "this is not the TOKEN_ENCRYPTION_KEY of the server that made this backup"},
	{"o arquivo não é um backup do Inova Conecta Go", "the file is not an Inova Conecta Go backup"},
	{"arquivo de backup incompleto ou alterado", "incomplete or modified backup file"},
	{"o backup é de outra versão do Inova Conecta Go: instale a mesma versão dele, restaure e depois atualize", "the backup is from another version of Inova Conecta Go: install its version, restore, then update"},
	{"já há um backup em andamento", "a backup is already running"},
	{"backup não encontrado", "backup not found"},
	{"nenhuma restauração esperando confirmação", "no restore waiting for confirmation"},
	{"horário inválido (use HH:MM)", "invalid time (use HH:MM)"},
	{"guarde de 1 a 60 diários e de 0 a 52 semanais", "keep 1 to 60 daily and 0 to 52 weekly backups"},
	{"endereço do S3 inválido (ex.: https://s3.exemplo.com)", "invalid S3 address (e.g. https://s3.example.com)"},
	{"informe o bucket, a chave de acesso e a chave secreta do S3", "enter the S3 bucket, access key and secret key"},
	{"o S3 não respondeu a tempo", "S3 did not answer in time"},
	{"S3 não respondeu", "S3 did not answer"},
	{"o S3 recusou", "S3 refused"},
	{"arquivo grande demais", "file too large"},
	{"falha no backup: veja os logs do servidor", "backup failed: check the server logs"},
	{"as conexões deste servidor estão pausadas (mudança de servidor); retome na aba Backup", "the connections on this server are paused (server move); resume them in the Backup tab"},
	{"pasta dos backups", "backup folder"},
	{"alertas indisponíveis", "alerts unavailable"},
	{"saúde do número indisponível", "number health unavailable"},
	{"a espera deve ser de 1 a 1440 minutos", "the wait must be 1 to 1440 minutes"},
	{"informe o token do bot do Telegram (o que o @BotFather entrega)", "enter the Telegram bot token (the one @BotFather gives you)"},
	{"informe o ID do chat do Telegram", "enter the Telegram chat ID"},
	{"endereço do webhook inválido", "invalid webhook address"},
	{"informe o servidor e a porta do e-mail (SMTP)", "enter the e-mail server and port (SMTP)"},
	{"segurança do e-mail inválida (tls, starttls ou none)", "invalid e-mail security (tls, starttls or none)"},
	{"com usuário e senha, use TLS ou STARTTLS: sem isso a senha viaja aberta", "with user and password, use TLS or STARTTLS: without it the password travels in the open"},
	{"e-mail do remetente inválido", "invalid sender e-mail"},
	{"informe de 1 a 20 e-mails para receber", "enter 1 to 20 recipient e-mails"},
	{"e-mail de destino inválido", "invalid recipient e-mail"},
	{"canal inválido", "invalid channel"},
	{"o Telegram não reconheceu o token do bot", "Telegram did not recognize the bot token"},
	{"o Telegram não achou o chat: confira o ID e mande uma mensagem ao bot primeiro", "Telegram did not find the chat: check the ID and send the bot a message first"},
	{"o Telegram recusou", "Telegram refused"},
	{"resposta inesperada do Telegram", "unexpected answer from Telegram"},
	{"o servidor de e-mail recusou o usuário ou a senha", "the e-mail server refused the user or password"},
	{"o servidor de e-mail recusou o remetente", "the e-mail server refused the sender"},
	{"o servidor de e-mail recusou o destino", "the e-mail server refused the recipient"},
	{"servidor de e-mail", "e-mail server"},
	{"sem resposta a tempo", "no answer in time"},
	{"resposta HTTP", "HTTP response"},
}

func translatePhrases(msg string) string {
	for _, p := range phrasesEN {
		msg = strings.ReplaceAll(msg, p.pt, p.en)
	}
	return msg
}

// reasonEN traduz os motivos de status que o serviço grava em português
// (ic_instances.status_reason e o histórico). O banco não muda: a tradução é
// feita só na resposta.
var reasonEN = []struct{ pt, en string }{
	{"serviço reiniciado", "service restarted"},
	{"parada pela API", "stopped through the API"},
	{"pausada para a mudança de servidor", "paused for the server move"},
	{"saída pedida pela API", "logout requested through the API"},
	{"aguardando leitura do QR", "waiting for the QR scan"},
	{"limite de QR sem leitura", "QR limit reached without a scan"},
	{"chaves da sessão não encontradas", "session keys not found"},
	{"outra conexão abriu com a mesma sessão", "another connection opened with the same session"},
	{"versão do cliente desatualizada; atualizando", "outdated client version; updating"},
	{"falha ao reconectar", "failed to reconnect"},
	{"falha no pareamento", "pairing failed"},
	{"pareamento interrompido", "pairing interrupted"},
	{"recusada no pareamento", "rejected during pairing"},
	{"recusada", "rejected"},
	{"saiu pelo celular", "logged out from the phone"},
}

// translateReason devolve o motivo no idioma da resposta.
func translateReason(w http.ResponseWriter, msg string) string {
	if !isEnglish(w) {
		return msg
	}
	for _, e := range reasonEN {
		if strings.HasPrefix(msg, e.pt) {
			return e.en + msg[len(e.pt):]
		}
	}
	return msg
}

// translateHistory traduz os motivos de uma lista do histórico (cópia).
func translateHistory(w http.ResponseWriter, list []instances.Event) []instances.Event {
	if !isEnglish(w) {
		return list
	}
	out := make([]instances.Event, len(list))
	for i, e := range list {
		e.Reason = translateReason(w, e.Reason)
		out[i] = e
	}
	return out
}
