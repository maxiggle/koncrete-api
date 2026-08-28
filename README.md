# Koncrete AI Developer Gateway & DX Service

A token-aware AI Gateway and Developer Experience (DX) platform designed for microservices and LLM routing via **OpenRouter**, **Tyk API Gateway**, **Custom Go Middleware**, and **NestJS**.

---

## 🏛️ Architecture Overview

```
                         ┌───────────────────┐
                         │      Client       │
                         │  Web / CLI / App  │
                         └─────────┬─────────┘
                                   │ Bearer API Key (e.g. koc_live_...)
                                   ▼
                         ┌───────────────────┐
                         │    Tyk Gateway    │
                         │                   │
                         │ • Authentication  │
                         │ • Edge Rate Limit │
                         │ • Request Routing │
                         └─────────┬─────────┘
                                   │
                                   ▼
                         ┌───────────────────┐
                         │  Custom Go        │
                         │  Middleware       │
                         │                   │
                         │ • Token Estimator │
                         │ • Token Budgets   │
                         │ • PII Detection   │
                         │ • Token Rate Limit│
                         └─────────┬─────────┘
                                   │ Sanitized Request & Developer Context
                                   ▼
                         ┌───────────────────┐
                         │  NestJS Service   │
                         │                   │
                         │ • OpenRouter Int. │
                         │ • Streaming SSE   │
                         │ • Usage Collector │
                         │ • Latency & Cost  │
                         └────┬─────────┬────┘
                              │         │
               LLM Completion │         │ Records Usage & Metrics
                              ▼         ▼
                 ┌────────────────┐   ┌───────────────┬───────────────┐
                 │   OpenRouter   │   │  PostgreSQL   │  Prometheus   │
                 │  Free Models   │   │  Usage Logs   │  & Grafana    │
                 └────────────────┘   └───────────────┴───────────────┘
```

---

## 🚀 Key Features

1. **Tyk API Gateway**:
   - Central entrypoint for microservices and developer clients.
   - Developer API key management and edge request rate limiting.

2. **Custom Go Middleware (`middleware-go/`)**:
   - **Token Estimation**: Computes prompt tokens using BPE / tiktoken heuristics before forwarding.
   - **Token-Aware Rate Limiting**: Enforces developer Token-per-Minute (TPM) and Monthly Token Quotas instead of simple request counters.
   - **PII Detection & Sanitization**: Inspects incoming prompts for sensitive information (Emails, Credit Cards with Luhn validation, SSNs, API keys, phone numbers). Configurable actions: `REDACT` (default), `BLOCK` (HTTP 422), or `AUDIT`.

3. **NestJS Service (`src/`)**:
   - Connects to OpenRouter `/v1/chat/completions` and `/v1/completions`.
   - Native support for free models (e.g. `nvidia/nemotron-3.5-lightning:free`).
   - Supports both standard JSON and Server-Sent Events (`stream: true`).
   - Built-in Mock Mode for local offline development.

4. **Usage Tracking & PostgreSQL (`collector/schema.sql`)**:
   - Captures request ID, developer key, prompt tokens, completion tokens, latency, cost in USD, and PII detection flags.
   - `/api/v1/budget`: Query developer token balance and monthly usage.

5. **Observability (Prometheus & Grafana)**:
   - Live dashboards for requests/sec, token throughput, p50/p95/p99 latency, cost analysis, and security PII events.

---

## 🛠️ Quick Start

### 1. Environment Configuration
Copy the example environment file:
```bash
cp .env.example .env
```

Set your OpenRouter API key (optional; if left empty, the gateway automatically uses the mock LLM engine):
```bash
OPENROUTER_API_KEY=sk-or-v1-...
```

### 2. Launch Stack with Docker Compose
```bash
docker compose up --build -d
```

Services will start at:
- **Tyk Gateway**: `http://localhost:8000`
- **Go Middleware**: `http://localhost:8080`
- **NestJS AI Service**: `http://localhost:3000`
- **Prometheus**: `http://localhost:9090`
- **Grafana**: `http://localhost:3001` (login: `admin` / `admin`)
- **PostgreSQL**: `localhost:5432` (db: `koncrete`, user: `postgres`, pass: `postgres`)

---

## 🧪 Testing the API

### 1. Standard Chat Completion (with Automatic PII Redaction)
```bash
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer koc_live_dev_test_12345" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "system", "content": "You are a helpful coding assistant."},
      {"role": "user", "content": "Send developer credentials to alice@example.com."}
    ]
  }'
```

### 2. PII Enforcement in BLOCK Mode
```bash
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer koc_live_dev_test_12345" \
  -H "X-PII-Policy: BLOCK" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "user", "content": "My SSN is 987-65-4321"}
    ]
  }'
```
*Returns `HTTP 422 Unprocessable Entity` with details of the detected entity.*

### 3. Streaming Chat Completion
```bash
curl -N -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer koc_live_dev_test_12345" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "stream": true,
    "messages": [
      {"role": "user", "content": "Explain quantum computing in three sentences."}
    ]
  }'
```

### 4. Check Developer Token Budget
```bash
curl -X GET http://localhost:8080/api/v1/budget \
  -H "Authorization: Bearer koc_live_dev_test_12345"
```

### 5. View Prometheus Metrics
```bash
curl -X GET http://localhost:8080/metrics
```

---

## 📊 Grafana Observability Dashboards

Navigate to **`http://localhost:3001`** (User: `admin`, Pass: `admin`) to view pre-provisioned dashboards:
- **Requests / Sec**: Segmented by model and HTTP status code.
- **Latency Distribution**: Real-time p50, p95, p99 latency graphs.
- **Token Rates**: Breakdown of prompt vs completion tokens per second.
- **Security & PII Audits**: Real-time graph of detected PII types and rate limit enforcement events.

---

## 🧪 Unit Tests

Run all unit tests across both Go Middleware and NestJS:
```bash
# Go Middleware tests
cd middleware-go && go test -v ./...

# NestJS API tests
cd .. && pnpm test
```
