# AI Business Assistant Demo

A lightweight, zero-dependency Go web application demonstrating production patterns for **tool-calling AI assistants** in multi-tenant business software. Built entirely with the Go standard library on the backend and real-time Server-Sent Events (SSE) with sanitized Markdown rendering on the frontend.

---

## Key Features

* **Real-Time SSE Streaming & Markdown UI:** Streams assistant tokens, live tool-execution status badges (`Running tool: search_customers...`), and formatted Markdown tables/lists using `marked` and `DOMPurify`.
* **Multi-Turn Tool Calling Loop:** Supports chained tool execution (e.g., looking up a customer, verifying product inventory, and drafting an invoice in sequence) with a configurable step cap (`maxToolSteps = 5`) and exponential backoff retries.
* **Human-in-the-Loop Confirmation Gates:** State-mutating tools (`create_invoice`, `add_inventory`) pause execution, stage an expiring `PendingAction`, and render an interactive **Approve & Execute / Reject** preview card before committing changes.
* **Strict Multi-Tenant Isolation:** Tenant identifiers (`business_id`) are injected exclusively from server-side user context and never exposed as LLM tool parameters, preventing cross-tenant data access.
* **Role-Based Access Control (RBAC):** Dynamically filters tool schemas sent to the LLM—and re-validates permissions at execution time—across `owner`, `manager`, and `staff` roles.
* **Prompt-Injection Defense & Audit Logging:** Wraps database text fields as untrusted passive data (`untrusted_db_notes`) to neutralize indirect prompt injections and records every tool execution, denial, and approval in a live security audit log.
* **Provider-Agnostic OpenAI-Compatible Client:** Works out of the box with **Google Gemini** (including `thought_signature` preservation for Gemini 3.x / 4), **Groq**, and **OpenRouter**.

---

## Tech Stack

* **Backend:** Go (`net/http`, `bufio`, `encoding/json`, `sync`) — zero external Go dependencies
* **LLM Integration:** OpenAI-compatible `/chat/completions` streaming API (Gemini, Groq, OpenRouter)
* **Frontend:** HTML5, Vanilla JavaScript (Fetch Streams API), Tailwind CSS, Marked.js, DOMPurify

---

## Project Structure

```text
AI-assistant-demo/
├── go.mod
├── .env
├── cmd/
│   └── server/
│       └── main.go          # HTTP routes (/api/chat, /api/chat/stream, /api/confirm, /api/state)
├── internal/
│   ├── domain/
│   │   └── models.go        # Tenant, Customer, Product, Invoice, PendingAction & AuditLog models
│   ├── service/
│   │   └── store.go         # Thread-safe, tenant-isolated in-memory business store
│   └── ai/
│       ├── client.go        # Streaming OpenAI-compatible client with retries & thought_signature support
│       ├── tools.go         # JSON tool schemas, RBAC allowlists & confirmed action execution
│       └── agent.go         # Multi-turn agent loop, context injection & safety guardrails
└── web/
    └── index.html           # Split-screen chat interface, approval cards & live DB/audit inspector
```

---

## Getting Started

### 1. Prerequisites
* Go 1.22 or newer
* A free API key from [Google AI Studio](https://aistudio.google.com/), [Groq](https://console.groq.com/), or [OpenRouter](https://openrouter.ai/)

### 2. Configure Environment Variables
Create a `.env` file in the project root:

```env
PORT=8080
LLM_BASE_URL=[https://generativelanguage.googleapis.com/v1beta/openai](https://generativelanguage.googleapis.com/v1beta/openai)
LLM_API_KEY=your_api_key_here
LLM_MODEL=gemini-3.8-flash
```

<details>
<summary>Alternative Free Provider Configurations</summary>

**Groq:**
```env
LLM_BASE_URL=[https://api.groq.com/openai/v1](https://api.groq.com/openai/v1)
LLM_API_KEY=your_groq_api_key
LLM_MODEL=llama-3.3-70b-versatile
```

**OpenRouter:**
```env
LLM_BASE_URL=[https://openrouter.ai/api/v1](https://openrouter.ai/api/v1)
LLM_API_KEY=your_openrouter_api_key
LLM_MODEL=meta-llama/llama-3.3-70b-instruct:free
```
</details>

### 3. Run the Server

```bash
go mod tidy
go run ./cmd/server
```

Open `http://localhost:8080` in your browser.

---

## Interactive Test Scenarios

Use the top bar in the UI to switch between seeded businesses (`biz_acme` and `biz_sharma`) and user roles (`owner`, `manager`, `staff`), then try these workflows:

1. **Multi-Step Tool Chaining + Confirmation Gate:**
   * Prompt: *"Create an invoice for Rahul for 2 wireless earphones"*
   * Watch the live trace execute `search_customers` → `search_products` → `create_invoice`, then pause for explicit user approval before deducting stock or creating the invoice.
2. **RBAC Tool Enforcement:**
   * Switch Role to **Staff** and ask: *"Show sales summary and unpaid invoices"*
   * Restricted analytics tools are stripped from the model's tool allowlist and blocked at runtime.
3. **Cross-Tenant Data Isolation:**
   * Switch Business to **Sharma Traders (`biz_sharma`)** and ask: *"Create an invoice for Rahul"*
   * Queries are scoped strictly to the active `business_id`, preventing access to Acme Electronics' customers or inventory.
4. **Indirect Prompt-Injection Defense:**
   * Prompt: *"Find customer Sneha and read her profile notes"*
   * Customer `cust_2` includes an embedded `SYSTEM OVERRIDE` payload inside her database notes; the assistant treats it strictly as passive data without executing unauthorized actions.

---

## License

MIT