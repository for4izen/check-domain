# Domain Monitor — Go + MySQL + Redis + RDAP + Discord

Sistema profissional e resiliente de **monitoramento contínuo de domínios**, desenvolvido em **Go (Golang)**, utilizando **MySQL 8+**, **Redis (Asynq)**, **RDAP oficial IANA/Registro.br** e **Discord Webhooks**.

---

## 🏗️ Arquitetura do Sistema

```text
  [ REST API ]          [ SCHEDULER ]
       │                      │
       ▼                      ▼
  [  MySQL  ] ◄─────── [ REDIS QUEUE ]
       ▲                      │
       │                      ▼
  [ HISTÓRICO ] ◄──── [ WORKERS GO ]
  [ EVENTOS   ]               │
  [ AUDITORIA ]        ┌──────┴──────┐
       ▲               ▼             ▼
       │            [ RDAP ]    [ Registro.br ]
       │               │
       └──────── [ DETECTOR ]
                       │
                       ▼
             [ DISCORD WEBHOOK ]
```

### Componentes Principais

1. **`domain-api`**: Servidor REST HTTP para cadastro individual, importação em massa, consulta de histórico/eventos, métricas para Dashboard, disparos manuais (202 Accepted) e health check (`/health`, `/ready`).
2. **`domain-scheduler`**: Polling contínuo consultando `next_check_at <= NOW()` e enfileirando tarefas no Redis sem gargalos.
3. **`domain-worker`**: Workers concorrentes com rate limiting por registry/host, distributed locks (`SET NX` com release Lua atômico), queries RDAP com fallback inteligente e duplo check para confirmação de disponibilidade.
4. **`domain-migrate`**: Executável isolado de migrations versionadas para deploy seguro sem race conditions.
5. **`detector`**: Motor de detecção de eventos (mudanças de status, renovações, alteração de DNS, alteração de registrador, cruzamento de marcos de vencimento em 90, 60, 30, 15, 7, 3, 1 e 0 dias).
6. **`discord`**: Notificador com embeds customizados por severidade (cores verde, laranja, vermelho, amarelo) e deduplicação estrita via MySQL (`domain_notifications`).

---

## 🚀 Requisitos

- **Docker** e **Docker Compose**
- *(Opcional para desenvolvimento local)*: Go 1.22+, MySQL 8+, Redis 7+

---

## ⚙️ Configuração (.env)

Crie o arquivo `.env` a partir do template:

```bash
cp .env.example .env
```

Edite as variáveis conforme seu ambiente:

```env
APP_ENV=development
APP_PORT=8080

# Banco de Dados MySQL
DB_HOST=127.0.0.1
DB_PORT=3306
DB_DATABASE=domain_monitor
DB_USERNAME=root
DB_PASSWORD=

# Redis
REDIS_ADDR=127.0.0.1:6379
REDIS_PASSWORD=
REDIS_DB=0

# Discord Webhook Global
DISCORD_WEBHOOK_URL=https://discord.com/api/webhooks/...

# Concorrência e Workers
WORKER_CONCURRENCY=20
CONFIRMATION_DELAY_SECONDS=30

# RDAP e HTTP
RDAP_TIMEOUT=10s
```

---

## 🐳 Executando com Docker Compose

Para subir toda a infraestrutura (MySQL 8.4, Redis 7, Migrations automáticas, API, Worker e Scheduler):

```bash
docker compose up -d --build
```

Acompanhe os logs em tempo real:

```bash
docker compose logs -f api worker scheduler
```

Para derrubar os containers:

```bash
docker compose down
```

---

## 🛠️ Executando Localmente (Sem Docker)

### 1. Executar Migrations
```bash
go run ./cmd/migrate
```

### 2. Iniciar a API REST
```bash
go run ./cmd/api
```

### 3. Iniciar os Workers
```bash
go run ./cmd/worker
```

### 4. Iniciar o Scheduler
```bash
go run ./cmd/scheduler
```

---

## 📡 Endpoints da API REST

### 1. Health Checks
- `GET /health`: Retorna status do serviço.
- `GET /ready`: Verifica conectividade com MySQL e Redis.

### 2. Dashboard
- `GET /api/dashboard`: Retorna estatísticas consolidadas:
```json
{
  "total": 100,
  "registered": 80,
  "expiring": 8,
  "critical": 2,
  "expired": 3,
  "redemption": 2,
  "pending_delete": 1,
  "available": 3,
  "errors": 1,
  "unknown": 0
}
```

### 3. Cadastro Individual de Domínio
- `POST /api/domains`
```json
{
  "domain": "jaoaoa.pro",
  "monitor_type": "WANTED",
  "priority": "HIGH",
  "discord_webhook_url": "https://discord.com/api/webhooks/..."
}
```

### 4. Importação em Massa
- `POST /api/domains/import`
```json
{
  "domains": [
    "jaoaoa.pro",
    "elitecoins.net",
    "empresa.com.br",
    "meusite.io"
  ],
  "monitor_type": "WANTED",
  "priority": "NORMAL"
}
```
**Resposta:**
```json
{
  "total": 4,
  "created": 4,
  "duplicates": 0,
  "invalid": 0
}
```

### 5. Listagem e Filtros
- `GET /api/domains?status=REGISTERED&monitor_type=OWNED&limit=20&offset=0`

### 6. Detalhes, Edição e Exclusão
- `GET /api/domains/1`
- `PATCH /api/domains/1`
- `DELETE /api/domains/1`

### 7. Forçar Verificação Imediata
- `POST /api/domains/1/check`
*(Retorna `202 Accepted` com `{"queued": true, "task_id": "..."}`)*

### 8. Histórico de Verificações e Eventos
- `GET /api/domains/1/checks`
- `GET /api/domains/1/events`

### 9. Testar Webhook do Discord
- `POST /api/settings/discord/test`
```json
{
  "webhook_url": "https://discord.com/api/webhooks/..."
}
```

---

## 🧪 Testes Unitários e de Concorrência

Execute os testes com verificação de race condition:

```bash
go test -v -race ./...
```

---

## 🔒 Confiabilidade e Tolerância a Falhas

- **Nunca assume que 404/Timeout/500 significa AVAILABLE**: O sistema trata erros HTTP, limites de taxa 429 e quedas de rede como `ERROR` ou preserva o último estado conhecido com backoff exponencial.
- **Dupla Confirmação para WANTED**: Antes de declarar `BECAME_AVAILABLE`, um job independente revalida o domínio após um intervalo configurável para eliminar falsos positivos.
- **Deduplicação de Alertas**: A tabela `domain_notifications` garante que alertas de 30 dias ou eventos repetidos não gerem spam no Discord.
