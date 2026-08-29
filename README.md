# Koncrete AI Developer Gateway & DX Service

A token-aware AI Gateway and Developer Experience (DX) platform designed for microservices and LLM routing via **OpenRouter**, **Tyk API Gateway**, **Custom Go Middleware**, and **NestJS**.

---

## 🏛️ Architecture Overview

```mermaid
flowchart TD
    subgraph ClientLayer["1. Client Application Layer"]
        Client["📱 AI Client / Developer App<br>• Web / CLI / Agent / Microservice"]
    end

    subgraph EdgeGateway["2. Tyk API Management Layer (:8080)"]
        TykGW["🛡️ Tyk API Gateway<br>• Bearer Token Authentication<br>• Rate Limiting & Quota Enforcement<br>• Dynamic Policy Matching (Developer Tiers)<br>• Reverse Proxy Routing (/ai/)"]
        TykPortal["🌐 Tyk Developer Portal (:3001)<br>• API Catalog & OpenAPI Spec<br>• Pricing Plans & Self-Service Key Requests"]
        TykPortal -.->|Publishes Policies| TykGW
    end

    subgraph MiddlewareLayer["3. Custom Go Middleware Layer (:8085)"]
        direction TB
        TokenMid["⚡ 1. Token Budget Engine<br>• BPE Token Estimation (tiktoken heuristics)<br>• Distributed TPM Check (Redis)<br>• Allow / Reject (429)"]
        PIIMid["🔒 2. PII Guard & Sanitizer<br>• Detects Emails, Credit Cards (Luhn), SSNs, Nigerian NINs<br>• Enforcement: REDACT / BLOCK (422) / AUDIT<br>• Forwards Sanitized Payload"]
        UsageMid["📊 3. Usage & Telemetry Interceptor<br>• Captures Request Latency & Tokens<br>• Emits Prometheus Metrics<br>• Settles Final Token Quotas"]
        TokenMid --> PIIMid --> UsageMid
    end

    subgraph BackendLayer["4. Core Application API (:3005)"]
        NestJS["🚀 TypeScript API (NestJS)<br>• Usage Service & Budget Calculator<br>• Server-Sent Events (SSE Streaming)<br>• OpenRouter Provider Adapter<br>• Swagger Interactive Docs (/docs)"]
    end

    subgraph StorageUpstream["5. Data Persistence & Upstream LLMs"]
        Postgres[("🗄️ PostgreSQL (:5432)<br>• Developer Accounts<br>• Token Usage Records<br>• Historical Request Logs")]
        Redis[("⚡ Redis (:6379)<br>• Distributed TPM Counters<br>• Monthly Quota Cache<br>• Tyk Session Storage")]
        OpenRouter["🧠 OpenRouter LLM Gateway<br>• Model Routing & Fallbacks"]
        LLM["🤖 Free / Paid LLM Models<br>(e.g. nvidia/nemotron-3.5-lightning:free)"]
    end

    subgraph ObservabilityLayer["6. Observability & Monitoring"]
        Prometheus["📈 Prometheus (:9090)<br>• Time-series Scraper<br>• Latency & TPM Metrics"]
        Grafana["📊 Grafana Dashboard (:3002)<br>• Real-time Throughput<br>• Token Consumption & PII Audits"]
    end

    %% Connections
    Client -->|HTTPS + Bearer API Key| TykGW
    TykGW -->|Forward Sanitized Request| TokenMid
    UsageMid -->|Proxied Request & Trace Context| NestJS
    
    NestJS -->|Store Request Logs| Postgres
    NestJS -->|Proxy LLM Completion| OpenRouter
    OpenRouter --> LLM
    
    TokenMid -.->|Distributed Atomic Counters| Redis
    TykGW -.->|Session Validation & Quotas| Redis

    UsageMid -.->|Export /metrics| Prometheus
    NestJS -.->|Export /metrics| Prometheus
    Prometheus -->|Data Source| Grafana
```

### 🔍 Architectural Deep-Dive: How the System Works

To understand how this architecture solves the challenges of managing microservices at scale, let's walk through the request lifecycle from edge to upstream:

#### 1. The Core Backend Services (The Internal Microservices)
At the foundation, we have our internal application services—in this case, a **NestJS TypeScript API** and associated databases:
* **LLM Completion Engine**: Connects to AI model providers (OpenRouter) to generate chat responses and Server-Sent Event (SSE) streams.
* **Usage & Developer State**: Manages persistent usage records in PostgreSQL and exposes budget query endpoints (`/api/v1/budget`).

#### 2. The Microservices Governance Challenge
In a realistic production environment, these capabilities often exist across distinct microservices (e.g., an inference service, an account service, and a telemetry service). **We cannot and should not implement authentication, rate limiting, and quota checks individually inside each microservice.** Doing so leads to:
* **Security Drift**: Inconsistent authentication logic across different programming languages and teams.
* **Resource Exhaustion**: Malicious or unthrottled traffic reaches internal service containers before being rejected.
* **Coupling**: Core business logic becomes tangled with gateway-level routing and billing concerns.

#### 3. Centralized Upstream Edge with Tyk API Gateway
To solve this, **Tyk API Gateway** sits as the unified ingress point at the edge (`:8080`):
* **Centralized Authentication**: Validates Bearer developer keys against secure session stores in Redis. Unauthenticated traffic is blocked at the perimeter.
* **Business Policies & Quotas**: Dynamically attaches security policies (e.g., *Developer Free Tier*) with strict request quotas and throughput limits.
* **Reverse Proxy Routing**: Maps public paths (e.g., `/ai/v1/chat/completions`) and strips prefixes before forwarding to internal services.

#### 4. Custom Go Middleware (AI-Specific Guardrails)
Tyk forwards validated requests to our high-performance **Go Middleware** (`:8085`) for domain-specific AI processing before the prompt reaches any LLM:
* **BPE Token Estimation**: Computes prompt tokens on the edge using Byte-Pair Encoding heuristics.
* **PII & NIN Detection**: Automatically inspects message payloads for sensitive data (Emails, Credit Cards with Luhn validation, SSNs, and Nigerian National Identification Numbers).
* **Policy Enforcement**: Either redacts sensitive tokens in-flight (`REDACT`) or blocks the prompt with `HTTP 422 Unprocessable Entity` (`BLOCK`).
* **Distributed Token-per-Minute (TPM) Limiting**: Reserves and settles token budgets atomically in Redis.

#### 5. Self-Service Developer Experience (Tyk Developer Portal)
Sitting on top of the gateway is the **Tyk Developer Portal** (`:3001`):
* Packages raw backend endpoints into a clean, public-facing **API Product**.
* Renders interactive **OpenAPI 3.0 (Swagger) documentation** so developers can inspect schemas and test endpoints in the browser.
* Enables self-service key requests with auto-approval for tiered pricing plans.

#### 6. End-to-End Observability (Prometheus & Grafana)
* Go middleware and NestJS emit telemetry to **Prometheus** (`:9090`).
* **Grafana** (`:3002`) visualizes real-time request rates, token consumption per model, latency histograms (p50/p95/p99), and PII detection events.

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
