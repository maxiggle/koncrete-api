# Koncrete AI Developer Gateway & DX Service

A token-aware AI Gateway and Developer Experience (DX) platform designed for microservices and LLM routing via **OpenRouter**, **Tyk API Gateway**, **Custom Go Middleware**, and **NestJS**.

---

## 🏛️ Architecture Overview

```
                         ┌───────────────────┐
                         │      Client       │
                         │  Web / CLI / App  │
                         └─────────┬─────────┘
                                   │ Bearer Developer Key (Tyk Auth)
                                   ▼
                         ┌───────────────────┐
                         │    Tyk Gateway    │ ── [Port 8080 /ai/]
                         │                   │
                         │ • Developer Auth  │
                         │ • Quota & Limits  │
                         │ • Policy Matcher  │
                         └─────────┬─────────┘
                                   │
                                   ▼
                         ┌───────────────────┐
                         │  Custom Go        │ ── [Port 8085]
                         │  Middleware       │
                         │                   │
                         │ • BPE Token Count │
                         │ • Token TPM Limit │
                         │ • PII Detection   │
                         │ • Prometheus Exp. │
                         └─────────┬─────────┘
                                   │ Sanitized Prompt & Developer Context
                                   ▼
                         ┌───────────────────┐
                         │  NestJS Service   │ ── [Port 3005]
                         │                   │
                         │ • OpenRouter Int. │
                         │ • Streaming SSE   │
                         │ • Usage Collector │
                         │ • Swagger Docs    │
                         └────┬─────────┬────┘
                              │         │
               LLM Completion │         │ Records Usage & Telemetry
                              ▼         ▼
                 ┌────────────────┐   ┌───────────────┬───────────────┐
                 │   OpenRouter   │   │  PostgreSQL   │  Prometheus   │
                 │  Free / Paid   │   │  Usage Logs   │  (:9090) &    │
                 │     Models     │   │   (:5432)     │Grafana (:3002)│
                 └────────────────┘   └───────────────┴───────────────┘
```

---

## 🗺️ Service Port & UI Map

| Service | Port / URL | Description | Default Credentials |
| :--- | :--- | :--- | :--- |
| **Tyk API Gateway** | **`http://localhost:8080/ai/`** | Edge reverse proxy for AI completions | Bearer Developer Key |
| **Tyk Developer Portal** | **`http://localhost:3001`** | Developer Portal UI, Plans & API Catalog | Public / Admin |
| **Tyk Dashboard** | **`http://localhost:3000`** | Gateway management & policy console | Dashboard Admin Key |
| **Grafana Observability** | **`http://localhost:3002`** | Real-time token metrics & latency dashboards | `admin` / `admin` |
| **Prometheus Scraper** | **`http://localhost:9090`** | Time-series metrics engine | None |
| **Go Middleware** | **`http://localhost:8085`** | Token estimation, PII scanner & TPM rate limiter | Internal / Gateway |
| **NestJS AI API** | **`http://localhost:3005`** | Backend AI proxy & Interactive Docs (`/docs`) | None |
| **PostgreSQL** | **`localhost:5432`** | Database for Tyk Dashboard, Portal & Usage | `tykuser` / `postgres` |
| **Redis** | **`localhost:6379`** | Distributed rate limiting & Tyk session store | None |

---

## 🚀 Key Features

1. **Tyk API Gateway & Developer Portal**:
   - Central authentication gateway validating Bearer Developer Keys.
   - Developer Portal (`http://localhost:3001`) with live product overview, pricing plans, and interactive OpenAPI specification.
   - GitOps-driven configuration managed via Tyk Sync in [`tyk-sync-data/`](tyk-sync-data/).

2. **Custom Go Middleware (`middleware-go/`)**:
   - **BPE Token Estimation**: Pre-calculates prompt tokens using heuristics before forwarding to the LLM.
   - **Token-Aware Rate Limiting**: Enforces developer Token-per-Minute (TPM) and Monthly Token Quotas instead of simple request counters.
   - **PII & NIN Detection**: Scans prompts for Emails, Credit Cards (with Luhn validation), SSNs, API keys, and Nigerian National Identification Numbers (NIN).
   - **Flexible PII Modes**: `REDACT` (default), `BLOCK` (returns HTTP 422), or `AUDIT`.

3. **NestJS Service (`src/`)**:
   - Connects to OpenRouter `/v1/chat/completions` and `/v1/completions`.
   - Native support for Server-Sent Events (`stream: true`) with per-chunk token counting.
   - Built-in Mock Mode (`MOCK_MODE=true`) for fast offline development and testing.

4. **Developer Budgets & Observability**:
   - Query live token balances and consumption via `GET /api/v1/budget`.
   - Prometheus metrics export via `GET http://localhost:8085/metrics`.
   - Pre-configured Grafana dashboards at `http://localhost:3002`.

---

## 🛠️ Quick Start

### 1. Environment Configuration
Copy the example environment file:
```bash
cp .env.example .env
```

To enable offline testing without external LLM provider latency:
```dotenv
MOCK_MODE=true
```

### 2. Launch Services with Docker Compose
```bash
docker compose up --build -d
```

---

## 🔑 Generating a Developer Key

Generate an API key with the **Koncrete AI Developer Tier** policy attached:

```bash
curl -X POST http://localhost:3000/api/keys \
  -H "Authorization: 6eda797d660741ab76b9afb3d576f01b" \
  -H "Content-Type: application/json" \
  -d '{
    "alias": "my-developer-key",
    "org_id": "6a9064c542649000012f6c58",
    "apply_policies": [
      "6a90f36542649000012f6c62"
    ]
  }'
```
*Copy the `key_id` returned in the response for your Bearer token.*

---

## 🧪 Testing the API

### 1. Standard Chat Completion
```bash
curl -i -X POST http://localhost:8080/ai/v1/chat/completions \
  -H "Authorization: Bearer <YOUR_KEY_ID>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "system", "content": "You are a helpful coding assistant."},
      {"role": "user", "content": "Hello Koncrete Gateway!"}
    ]
  }'
```

### 2. PII Enforcement in BLOCK Mode (`HTTP 422`)
```bash
curl -i -X POST http://localhost:8080/ai/v1/chat/completions \
  -H "Authorization: Bearer <YOUR_KEY_ID>" \
  -H "X-PII-Policy: BLOCK" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "messages": [
      {"role": "user", "content": "My Nigerian NIN is 12345678901"}
    ]
  }'
```

### 3. Streaming Chat Completion (SSE)
```bash
curl -N -i -X POST http://localhost:8080/ai/v1/chat/completions \
  -H "Authorization: Bearer <YOUR_KEY_ID>" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "nvidia/nemotron-3.5-lightning:free",
    "stream": true,
    "messages": [
      {"role": "user", "content": "Write a haiku about microservices."}
    ]
  }'
```

### 4. Check Developer Token Budget
```bash
curl -s http://localhost:8085/api/v1/budget \
  -H "Authorization: Bearer <YOUR_KEY_ID>"
```
**Example Response:**
```json
{
  "monthly_budget": 1000000,
  "remaining_tokens": 1000000,
  "tpm_limit": 60000
}
```

### 5. Prometheus Scraper Endpoint
```bash
curl -s http://localhost:8085/metrics
```

---

## 📊 Grafana Observability Dashboards

Navigate to **`http://localhost:3002`** (User: `admin`, Pass: `admin`):
- **Requests / Sec**: Request rates broken down by model and HTTP status code.
- **Latency Distribution**: Real-time p50, p95, p99 latency histograms.
- **Token Rates**: Prompt vs completion tokens consumed per second.
- **Security & PII Audits**: Real-time counter of detected PII types and policy enforcement events.

---

## 🧪 Unit Tests

Run all unit tests across both Go Middleware and NestJS:
```bash
# Go Middleware tests
cd middleware-go && go test -v ./...

# NestJS API tests
cd .. && pnpm test
```
