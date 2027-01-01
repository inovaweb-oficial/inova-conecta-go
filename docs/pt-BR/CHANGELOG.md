# Histórico de versões

O que mudou em cada versão do Inova Conecta Go, a partir da 1.3.0.
As versões anteriores estão no [histórico em inglês](../../CHANGELOG.md).

## 1.3.2

### Corrigido
- **Cada story parava a conexão por 30 segundos.** O story postado pelo celular era consultado no WhatsApp como se fosse um
  grupo, e a resposta nunca vinha. Enquanto isso, as mensagens e os recibos daquela conexão esperavam na fila, e vários stories
  seguidos podiam atrasá-los por muitos minutos. Os stories dos contatos, com "Ignorar status" desligado, passavam pela mesma
  consulta. Desde a 1.3.0.
- **Grupo cujos dados o WhatsApp não devolve** não para mais a conexão a cada mensagem: depois de uma consulta sem resposta, a
  próxima tentativa é um minuto depois, e até lá as mensagens saem sem os dados do grupo.

### Alterado
- **O Diagnóstico não alerta mais por reconexões rápidas.** Quando o WhatsApp ou a rede fecha a ligação e a conexão volta em até
  30 segundos, ela aparece como **Reconexões rápidas**, só como informação. Vira atenção com 6 ou mais na última hora.
  Os registros dessa mesma reconexão no log também não acendem mais o item **Avisos e erros**.
- **Quedas** agora são as que passam de 30 segundos, e o item também mostra quanto durou a mais longa.

## 1.3.1

### Corrigido
- **Envio para grupo pela ID sem o `@g.us`** falhava com "number ... is not registered on WhatsApp", porque a ID era conferida
  como se fosse um telefone. Agora o grupo vai direto, nos dois formatos de ID.
- **Eventos perdidos quando duas conexões publicavam no mesmo instante**, com "Event handler panicked" no log. Só afetava o
  RabbitMQ com o formato padrão de fila (`descriptive`), em que o nome da fila também podia sair errado.

## 1.3.0

### Adicionado
- **Aba Alertas:** aviso por Telegram, e-mail ou webhook quando uma conexão cai e não volta (5 minutos por padrão), sai do
  aparelho, é bloqueada ou aberta em outro lugar, quando ela volta e quando um backup falha. Várias quedas viram uma
  mensagem só, dá para excluir conexões, e o aviso que não saiu é tentado de novo por 24 horas. Rotas `/server/alerts`.
- **Aba Backup:** cópia criptografada automática todo dia, sem parar as conexões (7 diárias e 4 semanais), cópia manual,
  baixar, restaurar e envio opcional para qualquer armazenamento compatível com S3. Rotas `/server/backups`.
- **Trocar de servidor sem ler os QR de novo:** no servidor antigo, pare as conexões e baixe a cópia; no novo, restaure.
  O servidor novo continua com as chaves dele.
- **Saúde do número:** cada conexão mostra verde, amarelo ou vermelho, comparando entregas, contatos novos, respostas, conteúdo
  repetido e ritmo com o normal daquele número, com os motivos, o que fazer e os últimos 30 dias. Aprende por 7 dias, avisa
  quando piora ou volta ao normal e nunca segura uma mensagem. Rota `GET /instances/{id}/health` e campo `health`.
- **Postar stories (Status do WhatsApp):** `POST /send/story` com texto em fundo colorido, foto ou vídeo com legenda, ou
  áudio, em JSON ou enviando o arquivo. Para apagar, `/message/delete` com chat `status@broadcast`.
  As visualizações chegam em eventos `Receipt`, mesmo com "Ignorar status" ligado (que segue escondendo os stories dos contatos).
- **Stories postados pelo celular:** o novo evento `Story`, assinatura `STORY`, avisa os stories postados ou apagados pelo
  celular, mesmo com "Ignorar status" ligado. Vem desligado e nunca traz os stories dos contatos.
- **Mensagens de visualização única:** o novo evento `ViewOnce`, assinatura `VIEW_ONCE`, avisa que chegou uma, de quem e
  quando. O WhatsApp não entrega o conteúdo aos aparelhos conectados: ele só abre no celular. Vem desligado.
- **Ler o catálogo do WhatsApp Business:** `GET /instances/{id}/catalog` lista os produtos da conta conectada
  (nome, descrição, preço, código, situação e fotos), 50 por página, só leitura.
- **Renomear a conexão** sem desconectar: lápis ao lado do nome no painel, `PUT /instances/{id}/name` e a
  ferramenta de MCP `renomear_conexao`. A ID, a chave e a sessão continuam, e o webhook recebe `InstanceUpdated`
  com `changed: ["name"]`. No formato padrão de filas, os próximos eventos saem em filas com o nome novo.
- **12 ferramentas novas no MCP** (41 no total): saúde do número, catálogo, stories, alertas e backups. Postar ou apagar story,
  apagar backup e retomar conexões pausadas pedem confirmação na conversa. Baixar e restaurar backup, mudar de servidor, e as
  senhas e os destinos dos alertas e do S3 ficam só no painel.

### Corrigido
- **Status da mensagem parado em "Sent":** o recibo que chegava antes de a mensagem ser gravada se perdia. Agora é aplicado logo depois.
- **`POST /instances/{id}/send/text`** agora também grava o status da mensagem, como as outras rotas de envio.
- **Docker Compose:** a verificação do Postgres não mostra mais o aviso "variable is not set" quando
  `POSTGRES_USER` e `POSTGRES_DB` não estão no `.env`.
- **Configurações das conversas travadas fora de sincronia** (`mismatching LTHash`): são baixadas de novo e, se
  ainda não baterem, uma cópia é pedida ao celular (no máximo a cada 6 horas). Antes, toda mudança nova falhava para sempre.
- **Mensagens que chegam sem conteúdo** agora são acompanhadas: o log diz se cada uma foi recuperada ou não,
  com contato e horário.
- **Logs e diagnóstico mais limpos:** avisos inofensivos da biblioteca passaram para `debug` e não deixam mais o
  diagnóstico da conexão amarelo. Foto de perfil escondida ou inexistente não aparece mais como erro, e as falhas
  reais de foto mostram a conexão. As respostas da API não mudaram.
- **Diagnóstico da conexão preso no vermelho** por 24 horas depois de quedas que já tinham passado: agora só as quedas
  da última hora geram alerta. As antigas aparecem como informação, com há quanto tempo foi a última.
- **Códigos de uso único e tokens de acesso** recebidos do WhatsApp nunca vão para o log, nem em `debug`.

### Alterado
- **Painel mais rápido:** os arquivos vão comprimidos (161 KB em vez de 670 KB na primeira visita) e só quando mudam, cada
  página é carregada separada, as páginas abrem com o último dado conhecido e as animações pesadas de desfoque saíram.
- **Créditos** no painel, no `NOTICE` e nos documentos agora mostram 2027.
- **Configuração recomendada do RabbitMQ** em `deploy/rabbitmq.conf`: `max_channels_per_connection = 2048` (o padrão
  do RabbitMQ 4.4 é 256, e quem abre um canal por fila, como o InovaWeb, para de receber eventos com cerca de 25
  conexões), `max_connections = 20000` e `tcp_listen_options.backlog = 4096`.
- **Alarme de memória do RabbitMQ corrigido:** ele não lê o limite de memória do contêiner, então o alarme de 60% era
  calculado sobre o servidor inteiro e nunca disparava antes de o Docker derrubar o contêiner. Agora
  `total_memory_available_override_value` acompanha o `RABBITMQ_MEMORY` (padrão `1GB`): mantenha os dois iguais.

### Documentação
- Nova seção **Configuração do RabbitMQ** no guia de produção: valores e motivos, limite de memória, um usuário por
  consumidor, como conferir e aplicar, sintomas.
- Guia de produção: como ler os avisos de mensagem sem conteúdo e de configurações fora de sincronia.
- Guia de eventos corrigido: depois de renomear, as filas antigas ficam até a conexão ser apagada.
- Nova seção **Da 1.1.0 para a 1.3.0** no tutorial do Docker, e exemplos dos corpos de alertas, backup e saúde do número no guia da API.
- Guias do painel e dos eventos em português refeitos, agora iguais aos em inglês.
- Recibos corrigidos: "áudio ouvido" aparecia na lista, mas nunca foi publicado.
- Novo **AGENTS.md** com as regras de instalação e operação para assistentes de IA.
- Chaves e senhas geradas com `openssl rand -hex 32`: o Base64 pode gerar uma `/`, que quebra os endereços do banco
  e do RabbitMQ.

### Para atualizar
- **Atualize o `docker-compose.yml`** para receber o volume dos backups; sem ele, recriar o contêiner apaga os backups
  guardados no servidor.
- O banco ganha cinco tabelas pequenas (`ic_alert_*` e `ic_health_*`) e duas colunas em `ic_message_status`, criadas na subida.
- Nada muda no `.env`.
- Para receber as correções do Docker Compose e do RabbitMQ, atualize também o `docker-compose.yml` e o
  `rabbitmq.conf`: trocar só a imagem não traz essas correções.
- Um sistema que lê filas do RabbitMQ por nome fixo precisa ser ajustado depois de renomear uma conexão.
