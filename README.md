<div align="center">
  <img src="frontend/public/logo.png" alt="CPA-Helper Logo" width="104" height="104" />
  <h1>CPA-Helper</h1>
  <p><strong>A local self-hosted multi-user admin panel for CLIProxyAPI</strong></p>
  <p>Usage analytics · Request tracing · User balances · API key management · Model pricing maintenance · Codex auth file inspection</p>
  <p>
    <strong>English</strong>
    <span> · </span>
    <a href="README.zh-CN.md">中文</a>
  </p>
  <p>
    <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white" alt="Go 1.25+" /></a>
    <a href="https://vuejs.org/"><img src="https://img.shields.io/badge/Vue-3.5+-42b883?logo=vuedotjs&logoColor=white" alt="Vue 3.5+" /></a>
    <a href="https://vitejs.dev/"><img src="https://img.shields.io/badge/Vite-5.4+-646cff?logo=vite&logoColor=white" alt="Vite 5.4+" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="MIT License" /></a>
    <a href="https://linux.do"><img src="https://shorturl.at/ggSqS" alt="LINUX DO" /></a>
  </p>
</div>

---

CPA-Helper is a local self-hosted multi-user administration panel for CLIProxyAPI / CPA users. It centralizes usage analytics, request records, user accounts, API keys, model pricing, available models and Codex auth file inspection.

It separates API keys and usage data by user: each user can create and manage their own keys and inspect their own requests, tokens and cost statistics, while administrators can create or disable regular accounts and review global plus per-user usage. It is built with Go, SQLite or PostgreSQL, Vue 3 and Vite, with runtime data stored in the root-level `data/` directory by default.

For clarity, model requests initiated by an Agent are still sent directly from that Agent to CPA. CPA-Helper does not proxy or relay those requests; it only calls CPA management-style interfaces such as the usage queue, API key creation and deletion, and credential management for usage views, key management and credential maintenance.

## Table of Contents

- [Features](#features)
- [Setup Tutorials](#setup-tutorials)
- [Screenshots](#screenshots)
- [Tech Stack](#tech-stack)
- [Project Structure](#project-structure)
- [Requirements](#requirements)
- [Quick Start](#quick-start)
- [Configuration](#configuration)
- [Development and Checks](#development-and-checks)
- [Contributing](#contributing)
- [Acknowledgements](#acknowledgements)
- [License](#license)

## Features

- **Usage analytics and cost estimation**: Track requests, tokens, success rate, latency, model distribution and estimated cost from global, per-user and current-account views.
- **Upstream usage**: Administrators can review requests, failures, token usage, trends and model costs for each configured upstream within the detail retention period. Costs exclude the user quota multiplier. The dashboard combines hourly summaries updated every minute with new requests and partial hours. Ambiguous requests are not assigned to multiple upstreams.
- **Request record tracing**: Admins can filter global request events by time, user, user tag, resource tag, API key description, model, endpoint and failure state; regular users inspect only their own account records.
- **User-tag access control**: User tags group users and resource tags identify upstreams and credentials; authorization policies grant or deny platform management permissions and resource access for selected user tags. Built-in All users, Ungrouped users and Global administrator tags are available. Users may hold multiple tags; enabled allow policies combine and matching deny policies take precedence. System settings permission also covers CPAMC access.
- **User balances and automatic key pause**: Users are unlimited by default; admins can configure monthly balance and lifetime balance, usage is priced in USD with current model prices, monthly balance is consumed first, and exhausted users only have their CPA API keys paused.
- **API key lifecycle management**: Each user can independently create, edit, copy and delete their own API keys and synchronize them to CPA, with usage counted per user and per-key request guidance plus live request testing.
- **Model pricing maintenance**: Maintain token-model input, output and cache prices in USD per million tokens; models whose name contains `image` are charged by a fixed USD price per successful request, with CPA model comparison for quickly filling models.dev / manual prices.
- **Card shop index**: Admins can browse real-time public card-shop and product snapshots, search by product title, use popular tags, sort results and favorite shops for faster lookup. This is only a public information index and does not participate in transactions.
- **Available model aggregation**: Query available models through the current account's bound CPA API keys and enrich them with local pricing data.
- **CLIProxyAPI / CPAMC integration**: Configure the service URL, management key, usage queue and local collector options to persist remote usage events into the configured database.
- **Codex auth file inspection**: Support Cron scheduling, quota thresholds, check-only mode, conditional scanning, concurrent workers, priority rules, account enable/disable and deletion.
- **Database options**: SQLite remains the default (`CPA_HELPER_DATA_DIR`). Set `CPA_HELPER_DATABASE_URL` to use PostgreSQL with a configurable connection pool. Existing SQLite data requires an explicit, verified import; see the [complete migration runbook](docs/postgresql-migration.md).
- **Modern admin interface**: Built with Vue 3, Naive UI, ECharts and lucide icons, with light, dark and system theme modes.

## Setup Tutorials

Published tutorials appear below the key list and endpoints on **API Keys**. Administrators manage them in **System Settings → Tutorial management**, with ordering, drafts, Markdown preview and optional English translations. Each article has its own tab labeled by its title (for example, `Codex Windows Desktop`); there is no separate category, software or operating-system field, and articles are never grouped together. Titles must be unique in each language, including drafts and English labels falling back to Chinese. Upgrades number existing duplicate titles without deleting articles, preserve content and publication settings, and give the original Codex CLI guides distinct Windows, macOS and Linux titles. The guides are seeded only once; subsequent edits or deletions are preserved.

Insert these variables in prose or code blocks using the editor toolbar:

- `{{api_key}}`: an enabled API key belonging to the reader.
- `{{model_id}}`: an actual model ID from **Available Models**, not its display name.
- `{{api_base_url}}` (alias `{{api_endpoint}}`): an endpoint base URL, including `/v1`.
- `{{responses_url}}`, `{{chat_completions_url}}`, `{{claude_messages_url}}`: the matching request URL.

Click a variable to copy its value. One available option copies immediately; multiple options open a picker, with search for longer lists. **Copy code** fills all variables, selecting a key, endpoint and/or model as needed. Models load on demand from the same API as **Available Models**; refreshing API Keys clears the local model cache. When copying a key and model together, model choices are limited to that key. Disabled/missing keys are excluded. Actual keys are never saved in article content or automatically shown in the tutorial. Administrator-authored tutorials are trusted content: standard Markdown images and embedded HTML are supported in both preview and published articles, without additional image domain or format restrictions. Images scale down to fit the article width.

## Screenshots

### Admin

**Usage dashboard**

Admins can inspect global request volume, tokens, cost, trends and distributions by time range, user, model and endpoint.

![Usage dashboard](pictures/历史用量.png)

**Request records**

Administrators can filter the Usage Dashboard, Cost Accounting and Request Records by user tag and resource tag; selecting both intersects their matches. Regular users can inspect records scoped to their own account, with drawer-based detail views.

![Request records](pictures/请求明细.png)

**User management**

Admins can manage users and user tags, and review daily usage, daily and weekly quotas, and credit card balances. User tags group accounts; authorization policies manage platform permissions and resource access.

![User management](pictures/用户管理.png)

**Tags and authorization policies**

Under Access Control, manage user tags separately from resource tags. Resource tags identify upstreams and credentials and can be edited from either Tag Management or the Upstream and Credential editors. Authorization policies combine user tags with optional resource tags and optional permission types: permissions apply globally to the selected user tags, while resource tags control credential and upstream access. Policies apply to all API keys belonging to the same user. All credentials and upstream API keys are denied unless an enabled allow policy grants access; enabled allow rules combine, and matching deny rules take precedence. Policy editors also provide built-in All users, Ungrouped users, All credentials and Ungrouped credentials tags for dynamic coverage of current and future objects.

Deleting a tag removes its associations without deleting users, upstreams, or credentials. Policies that lose their last user tag are deleted. Policies that lose their last resource tag but still contain permission types remain as permission-only policies; other policies keep their remaining associations.

**Model Management**

Compare CPA models against the local catalog, set missing prices and preview unpriced requests for settlement.

![Model Management](pictures/模型价格.png)

**Card shop index**

Browse public card-shop and product snapshots, search by product title, use popular tags, sort results and favorite shops for follow-up lookup.

![Card shop index](pictures/卡网收录.png)

**System settings**

Configure the CLIProxyAPI / CPAMC endpoint, model request URL, management key, local collector and polling options. CPA flow-control execution, observation, queue, capacity and rule settings are managed in a dedicated Flow Control tab and saved into the Core `flow-control` section without overwriting other configuration.

![System settings](pictures/系统设置.png)

### Credential Inspection

**Inspection settings**

Configure Codex auth file inspection with Cron schedules, quota thresholds, conditional scanning, timeouts, retries, worker count and priority rules.

The local collector checks each newly stored failure against the cooldown rules in order. The first rule matching both the HTTP status and at least one keyword pauses the entire credential for the specified duration. Dry runs only log matches. Collection polls every two seconds by default. A separate task checks for expired cooldowns every five seconds, independently of scheduled and conditional inspections.

![Inspection settings](pictures/巡检设置.png)

**Credential status**

Review auth file health, quota windows, credential types, priorities and the latest inspection actions. Disabled credentials retain their last recorded quota window, reset time, window usage and projection values.

![Credential status](pictures/账号状态.png)

### My Gateway

**My usage**

Each user can review their own requests, tokens, costs, trends, model usage and current balance state.

![My usage](pictures/我的账户.png)

**My records**

Each user can inspect request events and details scoped to their own account, separated from other users.

![My records](pictures/我的明细.png)

**API keys**

Each account can independently create and manage its own API keys, review daily request, token, cost and balance summaries, and generate examples or run a live test request for each key.

![API keys](pictures/API密钥.png)

**Available models**

Query available models through bound CPA API keys and display availability plus local pricing information.

![Available models](pictures/可用模型.png)

**Account settings**

View the current signed-in account and update the password.

![Account settings](pictures/账户设置.png)

## Tech Stack

- **Backend**: Go standard-library HTTP server, SQLite (modernc) / PostgreSQL (pgx), and robfig/cron.
- **Frontend**: Vue 3, Vite, TypeScript, Vue Router, Naive UI, ECharts and lucide-vue-next.
- **Runtime data**: Stored in root-level `data/` by default; the SQLite database is `data/db/cpa_helper.sqlite3`.
- **API shape**: The backend exposes `/api/*`; the Vite development server proxies API calls to `http://127.0.0.1:18317`.

## Project Structure

```text
CPA-Helper/
├── backend/                 # Go backend project
│   ├── cmd/cpa-helper/      # Application entrypoint
│   ├── internal/app/        # App composition, routes, business logic and database access
│   ├── internal/httpserver/ # HTTP server lifecycle and graceful shutdown
│   ├── internal/platform/   # External-system infrastructure adapters
│   ├── internal/security/   # Password, session and API-key security helpers
│   ├── migrations/          # Embedded goose SQLite migrations
│   ├── go.mod
│   └── go.sum
├── frontend/                # Vue + Vite frontend project
│   ├── src/                 # App, feature modules, shared utilities and styles
│   ├── public/              # Static assets
│   └── package.json         # Frontend dependencies and scripts
├── pictures/                # README screenshots
├── docs/                    # Reference documentation
├── data/                    # Runtime data, ignored by Git by default
├── VERSION                  # Shared app version for Docker tags and frontend display
├── README.md
├── README.zh-CN.md
└── LICENSE
```

## Requirements

- Go 1.25 or newer.
- Node.js 20 or newer.
- npm.
- An accessible CLIProxyAPI / CPA service. The default URL is `http://127.0.0.1:8317`.

## Quick Start

### 1. Docker Compose deployment (recommended)

Create `docker-compose.yml` in the deployment directory:

```yaml
services:
  cpa-helper:
    image: walkingd/cpa-helper:latest
    container_name: cpa-helper
    restart: always
    # 如需改为bridge,需将容器内部端口 18317 映射至主机
    # 程序默认访问地址为 `http://127.0.0.1:18317`
    network_mode: host
    environment:
      - TZ=Asia/Shanghai
    volumes:
      - ./data:/app/data
```

Then pull the image and start the service:

```powershell
docker compose pull
docker compose up -d
```

Open:

```text
http://127.0.0.1:18317
```

On first visit, the application guides you through creating the first administrator account.

### 2. Clone the repository

```powershell
git clone <your-repo-url>
cd CPA-Helper
```

### 3. Start the backend

Run all backend commands from `backend/`:

```powershell
cd backend
go mod download
go run ./cmd/cpa-helper
```

The binary also exposes explicit operational subcommands:

```powershell
go run ./cmd/cpa-helper migrate  # run database migrations and exit
go run ./cmd/cpa-helper serve    # start only after read-only startup checks pass
go run ./cmd/cpa-helper doctor   # run read-only startup checks and exit
```

Running without a subcommand is the user-facing startup path: it runs migrations,
checks readiness, and then starts the service.

For a local binary build, write the output to the ignored `backend/bin/` directory:

```powershell
go build -o bin/cpa-helper.exe ./cmd/cpa-helper
```

Health check:

```powershell
curl http://127.0.0.1:18317/api/health
```

Expected response:

```json
{"status":"ok"}
```

### 4. Start the frontend development server

Open a new terminal and run from `frontend/`:

```powershell
cd frontend
npm install
npm run dev
```

If a normal backend is already using `18317`, start the test backend on another
port and point the Vite proxy to it:

```powershell
$env:CPA_HELPER_PROXY_TARGET="http://127.0.0.1:18318"
npm run dev -- --host 127.0.0.1 --port 5174 --strictPort
```

Open:

```text
http://127.0.0.1:5173
```

On first visit, the application guides you through creating the first administrator account.

### 5. Single-service preview or deployment

To let the Go backend serve the frontend static files, build the frontend first:

```powershell
cd frontend
npm install
npm run build
```

Then start the backend:

```powershell
cd ../backend
go run ./cmd/cpa-helper
```

Open:

```text
http://127.0.0.1:18317
```

When `frontend/dist` exists, the backend serves the built single-page application.

## Configuration

### CAS / OIDC Sign-in

Configure both providers under **System Settings → Authentication**. Select CAS or OIDC for automatic sign-in; `/login?skipsso=true` retains local recovery access. Match the OIDC username claim to the existing CAS username to keep the same account, user tags, API keys and quotas. See the [SSO configuration and migration guide](docs/sso.md).

### CLIProxyAPI / CPAMC

Use the System Settings page to configure:

- **CLIProxyAPI / CPAMC URL**: defaults to `http://127.0.0.1:8317`.
- **Model request URL**: used only by the API Keys page request-test dialog to generate the Base URL, endpoint URL and examples; it does not affect collection, the management key or backend synchronization.
- **Management key**: used to access the CLIProxyAPI Management API.
- **Enable local collector**: when enabled, CPA-Helper reads events from the usage queue and writes them to the local database.
- **Batch size, polling interval and retry interval**: control local collector throughput and failure retry behavior.

### User Balances

- Existing users and newly created users are unlimited by default.
- Admins can disable the unlimited toggle in User Management and then set monthly balance plus lifetime balance; both numeric fields default to `0` and cannot be left blank.
- Initial balance setup does not retroactively charge historical usage; only newly collected usage after setup participates in balance deduction.
- Balance consumption uses the USD amount estimated from current model prices. The fixed order is monthly balance first, then lifetime balance for any overflow.
- When both balances are unavailable or exhausted, CPA-Helper removes that user's locally bound API keys from CPA, but it does not disable the login account. The user can still sign in and view the reason.
- Monthly balance resets by the `Asia/Shanghai` calendar month. Entering a new month, adding balance or switching the user back to unlimited automatically restores keys that were paused only because of balance exhaustion.
- Unpriced usage does not consume balance. User-facing pages do not show unpriced notices, counts or badges; administrators can still review unpriced usage and settle it from administrative pages.

### CNY Estimates and Cost Exports

- Costs, model prices and quotas are denominated in USD. CNY estimates use the unrounded USD amount multiplied by the Bank of China conversion rate per 100 USD, divided by 100. Historical costs use the current available rate, not the rate on the request date. Conversion does not affect billing, settlement or quota deductions.
- The daily fetch is scheduled for 10:00 Beijing time. On startup, the service fetches the rate if it has not already done so that day. After a successful fetch, it waits until the next day. If a fetch fails, the service keeps the last successful rate. If no rate is available, the page shows only USD.
- Click `$` / `¥` next to the language switch to change the display currency. Hover over it to see the rate. The browser remembers your selection. USD is the default and is shown when no rate is available. Monetary inputs always use `$`.
- Amounts display four decimal places. Positive amounts that would round to zero appear as `<$0.0001` or `<¥0.0001`.
- Signed-in users can read `GET /api/exchange-rate`. Multiply USD directly by `usd_cny`, the CNY value of **one** US dollar. `published_at` and `fetched_at` give the publication and retrieval times. All three fields are `null` when no rate is available.
- In **Cost Accounting** (`/admin/billing`), administrators can export all pages matching the current filters to XLSX. USD and CNY amounts occupy separate columns. The header shows the Bank of China rate per 100 USD and its publication and retrieval times in Beijing time. Amounts and rates retain their underlying numeric precision and display four decimal places. Positive values that would round to zero display as `<0.0001`. If no rate is available, the CNY cells are blank.

### Model Management and Request Testing

- Model Management (`/admin/models`) defaults to CPA available models, including unpriced ones. Clear the status filter to see the full price catalog.
- Token models store input, output, cache read and cache write prices as USD per million tokens. Models whose name contains `image` use a fixed USD price per successful request; if that per-request price is missing, the model is treated as unpriced.
- For CPA v2 token usage marked `inconsistent`, ingestion and settlement use CPAMC’s split of the raw counters. Regular input is input minus cache reads and writes, floored at zero. Cache reads and writes are priced separately. Output is charged once, with no extra reasoning charge. Records with no model price or only a total remain unpriced.
- Request costs are stored at ingestion. Admins can open **Settle usage** from a model's action menu or the unpriced notice in Cost Accounting. Preview a time range, select user/model groups and confirm the amounts. Each batch covers up to 500 retained, successful, unpriced requests with a positive cost at current prices.
- Settlement uses the original request tier and debits current quota and credit cards in expiry order. Unlimited accounts and unassigned requests are cost-only. Metered accounts require a matching unpriced ledger entry. Insufficient quota cancels the entire batch.
- Model prices sync from `https://models.dev/api.json`. Prices are USD per million tokens; `cache_read` and `cache_write` map to cache read and creation rates. Missing cache rates use the regular input rate; explicit zero prices remain free. Configure the synchronization proxy in Model Management if models.dev is unreachable.
- The user quota multiplier applies to the per-request or token tier cost. A multiplier of 1 charges the standard price and 0 makes usage free for users. Credential usage always uses the original cost. Available Models shows the multiplied prices. Saving a multiplier affects new charges only. Administrators can use **Apply to history** to preview and confirm adjustments to retained, priced requests. Each adjustment uses the original cost as its basis.
- Same-name offerings prefer the original provider, with a deterministic provider-ID fallback. Manual prices take precedence regardless of provider. Sync preserves existing FAST, peak/off-peak and long-context settings, as well as old prices absent from the new catalog. Legacy imports are shown as **Legacy sync** until replaced by a models.dev price.
- New prices can import a single `cost.tiers` context tier using its actual threshold (`context_over_200k` is only a fallback when `tiers` is absent). Models with multiple context tiers are skipped instead of flattening distinct rates; their existing local prices remain unchanged. Image models still require a manually configured per-request price. Empty or invalid catalogs leave the price library unchanged.
- Each API key row includes Request Test, which shows the Base URL, endpoint URL, auth header and curl example, and can send one real test request.
- Request testing supports Chat Completions, Responses and Claude Messages formats. The examples and test payload switch with the selected format.

### Data Directory

Default runtime data directory:

```text
data/
```

Default SQLite database:

```text
data/db/cpa_helper.sqlite3
```

Override the runtime data directory with:

```powershell
$env:CPA_HELPER_DATA_DIR="<your-data-dir>"
```

Then start the backend service.

### Credential Inspection

The Inspection Settings page manages Codex auth files:

- Cron expressions define the automatic inspection schedule.
- Quota thresholds decide when credential priority should be degraded or restored.
- Check-only mode records planned actions without disabling credentials or changing priorities.
- Conditional scanning compares locally recorded credentials with the current CPA credential list: credentials missing locally are queried once for quota and recorded, while credentials no longer present in CPA are removed locally.
- Priority rules define default scheduling weights by credential type.
- The Credential Status page shows health, quota, latest inspection, enabled state and manual priority.

## Development and Checks

### Isolated Local Testing

If a normal service is already running locally, do not reuse its ports or real
data directory for tests. Start the backend with a temporary port and data
directory:

```powershell
cd backend
$env:CPA_HELPER_ADDR=":18318"
$env:CPA_HELPER_DATA_DIR="$env:TEMP\cpa-helper-test-data"
go run ./cmd/cpa-helper
```

Run the frontend test server on a separate port and point the Vite proxy at the
test backend:

```powershell
cd frontend
$env:CPA_HELPER_PROXY_TARGET="http://127.0.0.1:18318"
npm run dev -- --host 127.0.0.1 --port 5174 --strictPort
```

Automated validation should not use a real CPA URL or real management key by
default. For credential inspection, enable/disable, priority changes, or deletion
flows, use a fake CLIProxyAPI / CPAMC test double and prefer check-only mode;
connect to real CPA only after the risk is explicitly accepted.

### Version Management

The project version is stored in the root `VERSION` file, for example `0.1.0`.
GitHub Actions reads it to push `walkingd/cpa-helper:v0.1.0` and
`walkingd/cpa-helper:latest`; the frontend build reads the same file and
displays it as `v0.1.0`.

Backend:

```powershell
cd backend
go fmt ./...
go test ./...
```

Frontend:

```powershell
cd frontend
npm run lint
npm run build
```

Database schema:

```powershell
cd backend
go test ./...
```

The Go backend executable provides `migrate`, `serve`, and `doctor` subcommands. The default no-subcommand startup path runs the selected database’s embedded goose migrations before serving; `serve` performs read-only startup checks and fails if the database is missing or behind. Migration files live in `backend/migrations/`, and Alembic is no longer required.
For SQLite upgrades, keep mounting the existing `data/db/cpa_helper.sqlite3`; migration logic is packaged into the Go binary and does not read the old source tree.

PostgreSQL is opt-in via `CPA_HELPER_DATABASE_URL`; `CPA_HELPER_DB_MAX_CONNS` defaults to 16 (2–100). For existing data, stop writers and run `import-sqlite --source <snapshot>` against an **empty** PostgreSQL database, followed by `verify-sqlite --source <snapshot>` and `doctor`. Import preserves historical costs, IDs, quota/card ledgers, deduplication and session secrets, verifies per-table counts/checksums, and rolls back on failure. Do not initialize the target first. See [backup, cutover, validation and rollback instructions](docs/postgresql-migration.md) and the optional [Compose override](docker-compose.postgres.yml). Keep one application replica; this is not an HA/online migration feature.

For SCM-managed deployments with an existing local PostgreSQL container, use the [single-file rehearsal and production migration runner](docs/postgresql-scm-quickstart.md). It provisions isolated database credentials, snapshots and verifies data, then switches the application to PostgreSQL with `host.docker.internal:host-gateway` and a 64-connection pool.

## Contributing

Issues and pull requests are welcome. Before submitting changes, please check:

- Backend passes `go fmt ./...` and `go test ./...`.
- Frontend passes `npm run lint` and `npm run build`.
- Relational schema changes add or update goose migrations under `backend/migrations/`.
- Local runtime data, virtual environments, build outputs and secrets are not committed.

## Acknowledgements

Thanks to the [Linux.do](https://linux.do/) site and community for support and inspiration around the project.

## License

This project is open-sourced under the [MIT License](LICENSE).
