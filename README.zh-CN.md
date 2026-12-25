<div align="center">
  <img src="frontend/public/logo.png" alt="CPA-Helper Logo" width="104" height="104" />
  <h1>CPA-Helper</h1>
  <p><strong>面向 CLIProxyAPI 的本地自托管多用户管理面板</strong></p>
  <p>用量统计 · 请求追踪 · 用户余额 · API 密钥管理 · 模型价格维护 · Codex 凭证巡检</p>
  <p>
    <a href="README.md">English</a>
    <span> · </span>
    <strong>中文</strong>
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

CPA-Helper 是面向 CLIProxyAPI / CPA 用户的本地自托管多用户管理面板，用于集中管理用量统计、请求明细、用户账号、API Key、模型价格、可用模型以及 Codex auth file 巡检维护。

它支持按用户隔离 API Key 与用量数据：每个用户都可以独立创建和管理自己的 Key，并查看属于自己的请求、Token 与费用统计；管理员可以创建或禁用普通用户账号，查看全局用量和用户维度明细，适合个人、小团队或共享 CPA 服务的内网场景。项目采用 Go + SQLite / PostgreSQL + Vue 3 + Vite 构建，默认将运行数据写入仓库根目录的 `data/` 目录。

需要说明的是，Agent 发起的模型请求仍由 Agent 直接发送到 CPA，CPA-Helper 不代理或中转这些请求；它只调用 CPA 的 usage 队列、API KEY 创建与删除、凭证管理等接口，用于用量查看、密钥管理和凭证维护。

## 目录

- [项目特点](#项目特点)
- [截图预览](#截图预览)
- [技术栈](#技术栈)
- [目录结构](#目录结构)
- [环境要求](#环境要求)
- [快速开始](#快速开始)
- [配置说明](#配置说明)
- [开发与检查](#开发与检查)
- [贡献](#贡献)
- [致谢](#致谢)
- [许可证](#许可证)

## 项目特点

- **用量统计与费用估算**：按全局、用户和当前账号视角统计请求数、Token、成功率、延迟、模型分布和费用，并提供趋势图、排行榜和筛选视图。
- **上游用量核算**：管理员可在明细保留期内按上游查看请求数、失败数、Token、用量趋势和分模型费用。费用按原始价格统计，不乘用户配额倍率。后台每分钟更新小时汇总，查询时补算新增请求和不足一小时的区间。无法唯一归属的请求不重复分摊。
- **请求明细追踪**：管理员可按时间、用户、用户标签、资源标签、API Key 描述、模型、接口和失败状态筛选全局请求；普通用户只查看自己账号下的请求详情。
- **基于用户标签的访问控制**：用户标签负责划分用户，资源标签负责划分上游与凭证；授权策略按用户标签授予或拒绝平台管理权限和资源访问。内置“所有用户”“未分组用户”“全局管理员”标签；一个用户可拥有多个标签，策略命中按并集生效，拒绝策略优先。系统设置权限同时覆盖 CPAMC 入口。
- **用户余额与 Key 自动暂停**：用户默认不限制余额；管理员可设置每月余额和不限时余额，用量按当前模型价格折算为 USD，优先扣每月余额，不足再扣不限时余额，余额耗尽后只暂停该用户的 CPA API Key。
- **API Key 生命周期管理**：每个用户都可以独立创建、编辑、复制和删除自己的 API Key，并同步到 CPA；用量会按用户维度独立统计和展示，每个 Key 都提供请求说明和真实请求测试。
- **模型管理**：对照 CPA 可用模型维护 models.dev 同步价格和手动价格，设置长上下文、峰谷单价及 FAST、ULTRAFAST 倍率。
- **卡网收录**：管理员可实时拉取公开卡网店铺与商品快照，按商品标题搜索、使用热门标签筛选、排序结果并收藏重点店铺；仅做公开信息收录，不参与交易。
- **可用模型聚合查询**：通过当前账号绑定的 CPA API Key 查询可用模型，并关联本地价格信息。
- **CLIProxyAPI / CPAMC 集成**：配置服务地址、管理密钥、usage 队列和本地采集参数，将远端 usage 事件落入配置的数据库。
- **Codex auth file 巡检**：支持 Cron 调度、额度阈值、只检查不修改、按条件扫描、并发 Worker、优先级规则、账号启停和删除维护。
- **数据库选择**：默认使用 SQLite，可通过 `CPA_HELPER_DATA_DIR` 覆盖数据路径；配置 `CPA_HELPER_DATABASE_URL` 可使用 PostgreSQL。已有数据需要显式校验导入，详见[完整迁移流程](docs/postgresql-migration.md)。
- **现代化管理界面**：基于 Vue 3、Naive UI、ECharts 和 lucide 图标，支持浅色、暗色和跟随系统主题。

## 接入教程

已发布教程展示在 **API 密钥** 页的密钥列表和 Endpoint 下方。管理员可在 **系统设置 → 教程管理** 中维护标题（例如 `Codex Windows Desktop`）、排序、草稿/发布状态、Markdown 正文和可选英文翻译，并预览效果。每篇教程以标题作为独立标签，只展示一篇文章；不再设置分类、软件或操作系统字段，也不合并文章。各语言下的标题不允许重名，草稿和英文留空回退到中文的情况也参与校验。升级为已有重名标题补编号，不删除文章，保留正文和发布设置，并为原始 Codex CLI 教程补上 Windows、macOS、Linux 标题以便区分。教程只填充一次，后续编辑或删除不会被重启覆盖。

在正文或代码块中，可通过编辑器工具栏插入以下变量：

- `{{api_key}}`：读者自己已启用的 API 密钥。
- `{{model_id}}`：来自 **可用模型** 的实际模型 ID，而非显示名称。
- `{{api_base_url}}`（别名 `{{api_endpoint}}`）：包含 `/v1` 的基础 URL。
- `{{responses_url}}`、`{{chat_completions_url}}`、`{{claude_messages_url}}`：对应类型的请求 URL。

点击变量即可复制：只有一个可用选项时直接复制，多个选项时弹出选择框，选项较多时支持搜索。点击 **复制代码** 会按需选择密钥、Endpoint 和模型，并替换整段代码中的变量。模型按需从 **可用模型** 的同一接口加载，刷新 API 密钥页会清除页面内的模型缓存；同时复制密钥和模型时，只提供所选密钥可用的模型。已禁用或没有完整值的密钥不参与选择。真实密钥不会存入教程内容，也不会自动显示在文章中。管理员编辑的教程按可信内容处理，预览和正式文章均支持标准 Markdown 图片及原生 HTML，不额外限制图片域名或格式；图片会按文章容器宽度等比缩放。

## 截图预览

### 管理端

**历史用量**

管理员可按时间、用户、模型和接口查看全局请求量、Token、费用、趋势和分布。

![历史用量](pictures/历史用量.png)

**请求明细**

管理员可在用量分析、费用核算和请求明细中按用户标签、资源标签筛选；两类标签同时选择时取交集。普通用户可查看自己账号下的请求明细，详情以抽屉方式呈现。

![请求明细](pictures/请求明细.png)

**用户管理**

管理员可管理用户账号和用户标签，查看今日用量、日配额、周配额及额度卡余额。标签用于划分用户；平台管理权限与可用资源由授权策略统一管理。

![用户管理](pictures/用户管理.png)

**标签管理与授权策略**

在“访问控制 → 标签管理”中分别维护用户标签和资源标签。资源标签可以关联上游和凭证，也可以在上游编辑和认证文件管理中直接设置关联标签。“授权策略”将用户标签与可选的资源标签、权限类型组合：权限类型按用户标签全局生效，资源标签控制凭证与上游访问；同一用户的所有 API Key 使用同一策略。所有凭证和上游 API Key 默认拒绝访问，只有启用的允许策略才能授权；允许策略取并集，命中拒绝策略时优先拒绝。策略编辑器还提供“所有用户”“未分组用户”“所有凭证”“未分组凭证”内置标签，用于动态覆盖当前及未来的用户和资源。

删除标签会自动解除关联，不会删除用户、上游或凭证。策略失去最后一个用户标签时会被删除；失去最后一个资源标签但仍保留权限类型时，会保留为纯权限策略，其他策略继续按剩余关联生效。

**模型管理**

查看 CPA 可用模型与本地价格库的差异，为未定价模型设置价格并预览待补计的请求。

![模型管理](pictures/模型价格.png)

**卡网收录**

同步公开卡网店铺与商品快照，可按商品标题搜索、使用热门标签筛选、排序结果并收藏重点店铺用于后续甄别。

![卡网收录](pictures/卡网收录.png)

**系统设置**

集中配置 CLIProxyAPI / CPAMC 地址、模型请求地址、管理密钥、本地采集和轮询参数。CPA 流控的执行开关、观察、队列、容量和规则在独立的“流控配置”标签中管理，保存时只更新 Core 的 `flow-control` 配置段，不覆盖其他配置。

![系统设置](pictures/系统设置.png)

### 账号巡检

**巡检设置**

配置 Codex auth file 巡检的 Cron 调度、额度阈值、按条件扫描、超时、重试、Worker 数和优先级规则。

凭证冷却规则在本地采集器写入新的失败请求时按顺序匹配，需同时命中状态码和至少一个关键词。首次命中的规则决定整份凭证的冷却时长，模拟运行仅记录命中。采集轮询间隔默认为 2 秒，独立的到期恢复任务每 5 秒检查一次，不受巡检 Cron 和按条件扫描间隔控制。

![巡检设置](pictures/巡检设置.png)

**账号状态**

查看 auth file 健康状态、额度窗口、账号类型、优先级和最近巡检维护结果。已禁用凭证会保留最后一次记录的额度窗口、重置时间、窗口用量和预测值。

![账号状态](pictures/账号状态.png)

### 我的网关

**我的用量**

每个用户可查看自己的请求量、Token、费用、趋势、模型使用情况和当前余额状态。

![我的用量](pictures/我的账户.png)

**我的明细**

每个用户可查看自己账号下的请求事件和详情，不与其他用户混在一起。

![我的明细](pictures/我的明细.png)

**API 密钥**

当前账号可独立创建和管理自己的 API Key，查看今日请求、Token、费用和余额概览，并对单个 Key 生成请求示例或发起真实请求测试。

![API密钥](pictures/API密钥.png)

**可用模型**

通过绑定的 CPA API Key 查询可用模型，并展示模型可用状态与本地价格信息。

![可用模型](pictures/可用模型.png)

**账户设置**

查看当前登录账号并更新密码。

![账户设置](pictures/账户设置.png)

## 技术栈

- **后端**：Go 标准库 HTTP、SQLite（modernc）/ PostgreSQL（pgx）、robfig/cron。
- **前端**：Vue 3、Vite、TypeScript、Vue Router、Naive UI、ECharts、lucide-vue-next。
- **运行数据**：默认写入根目录 `data/`，SQLite 数据库位于 `data/db/cpa_helper.sqlite3`。
- **接口风格**：后端统一提供 `/api/*` 接口，前端开发服务器通过 Vite proxy 转发到 `http://127.0.0.1:18317`。

## 目录结构

```text
CPA-Helper/
├── backend/                 # Go 后端项目
│   ├── cmd/cpa-helper/      # 应用入口
│   ├── internal/app/        # 应用组合、路由、业务处理、数据库访问
│   ├── internal/httpserver/ # HTTP server 生命周期与优雅退出
│   ├── internal/platform/   # 外部系统基础设施适配
│   ├── internal/security/   # 密码、Session、API Key 安全工具
│   ├── migrations/          # 内嵌 goose SQLite 迁移
│   ├── go.mod
│   └── go.sum
├── frontend/                # Vue + Vite 前端项目
│   ├── src/                 # 应用、功能模块、共享组件与样式
│   ├── public/              # 静态资源
│   └── package.json         # 前端依赖与脚本
├── pictures/                # README 截图素材
├── docs/                    # 参考文档
├── data/                    # 运行时数据目录，默认不提交
├── VERSION                  # 应用版本号，Docker 标签和前端显示共用
├── README.md
├── README.zh-CN.md
└── LICENSE
```

## 环境要求

- Go 1.25 或更高版本。
- Node.js 20 或更高版本。
- npm。
- 一个可访问的 CLIProxyAPI / CPA 服务。默认地址为 `http://127.0.0.1:8317`。

## 快速开始

### 1. Docker Compose 部署（推荐）

在部署目录创建 `docker-compose.yml`：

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

然后直接拉取镜像并启动：

```powershell
docker compose pull
docker compose up -d
```

访问：

```text
http://127.0.0.1:18317
```

首次访问时，系统会引导创建第一个管理员账号。

### 2. 克隆项目

```powershell
git clone <your-repo-url>
cd CPA-Helper
```

### 3. 启动后端

所有后端命令都在 `backend/` 目录运行：

```powershell
cd backend
go mod download
go run ./cmd/cpa-helper
```

后端可执行文件也提供显式运维子命令：

```powershell
go run ./cmd/cpa-helper migrate  # 只运行数据库迁移并退出
go run ./cmd/cpa-helper serve    # 只在只读启动检查通过后启动服务
go run ./cmd/cpa-helper doctor   # 只运行只读启动检查并退出
```

不带子命令运行是面向用户的默认启动路径：先迁移数据库，再执行就绪检查，然后启动服务。

如需本地编译二进制，输出到已忽略的 `backend/bin/`：

```powershell
go build -o bin/cpa-helper.exe ./cmd/cpa-helper
```

后端健康检查：

```powershell
curl http://127.0.0.1:18317/api/health
```

预期返回：

```json
{"status":"ok"}
```

### 4. 启动前端开发服务器

新开一个终端，在 `frontend/` 目录运行：

```powershell
cd frontend
npm install
npm run dev
```

如果本机已经有正式后端占用 `18317`，可以把测试后端启动到其他端口，并让 Vite 代理到测试后端：

```powershell
$env:CPA_HELPER_PROXY_TARGET="http://127.0.0.1:18318"
npm run dev -- --host 127.0.0.1 --port 5174 --strictPort
```

打开浏览器访问：

```text
http://127.0.0.1:5173
```

首次访问时，系统会引导创建第一个管理员账号。

### 5. 单服务预览或部署

如果希望由 Go 后端托管前端静态文件，先构建前端：

```powershell
cd frontend
npm install
npm run build
```

然后启动后端：

```powershell
cd ../backend
go run ./cmd/cpa-helper
```

访问：

```text
http://127.0.0.1:18317
```

后端会在 `frontend/dist` 存在时托管构建后的单页应用。

## 配置说明

### CAS / OIDC 登录

在**系统设置 → 认证配置**中管理两种登录方式，可选择 CAS 或 OIDC 自动登录，并保留 `/login?skipsso=true` 本地应急入口。OIDC 用户名字段应与已有 CAS 用户名一致，以复用原账号、用户标签、密钥和配额。详见 [SSO 配置与迁移说明](docs/sso.md)。

### CLIProxyAPI / CPAMC

进入“系统设置”页面后配置：

- **CLIProxyAPI / CPAMC 地址**：默认 `http://127.0.0.1:8317`。
- **模型请求地址**：只用于 API 密钥页“请求测试”生成 Base URL、接口 URL 和示例；不影响采集地址、管理密钥或后端同步逻辑。
- **管理密钥**：用于访问 CLIProxyAPI Management API。
- **开启本地采集**：启用后，CPA-Helper 会从 usage 队列读取事件并写入本地数据库。
- **批量读取数、轮询间隔、重试间隔**：控制本地采集任务的吞吐与失败重试。

### 用户余额

- 所有现有用户和新建用户默认“不限制余额”。
- 管理员可在“用户管理”里关闭不限制开关，并设置每月余额与不限时余额；两个数值默认 `0`，且不能留空。
- 首次设置余额不会追溯历史 usage，只有后续新采集入库的 usage 会参与扣费。
- 余额扣费使用当前模型价格估算的 USD 金额，顺序固定为先扣每月余额，不足部分再扣不限时余额。
- 当两类余额都不可用或耗尽时，系统会从 CPA 远端移除该用户本地绑定的 API Key，但不会禁用该用户登录账号；用户仍可登录查看原因。
- 每月余额按 `Asia/Shanghai` 自然月重置。进入新月份、管理员补充余额或重新打开不限制余额后，仅因余额耗尽暂停的 Key 会自动恢复。
- 未定价的 usage 不扣余额，用户页面不展示未定价提示、数量或标签；管理员仍可在管理页面查看未定价用量并补计。

### 人民币参考金额与费用导出

- 费用、模型价格和配额以美元为准。人民币参考金额按原始美元金额 × 中国银行公布的美元“中行折算价”÷ 100 计算。历史费用也使用当前可用的折算价，不按请求日期查询汇率。折算不影响计费、补计或配额扣减。
- 牌价的定时拉取时间为每日北京时间 10:00。服务启动时会补拉当天尚未获取的牌价；当天拉取成功后不再重复拉取。拉取失败时保留上一次成功获取的牌价。没有可用牌价时，页面只显示美元。
- 点击右上角语言按钮旁的 `$` / `¥` 切换显示币种，悬停可查看汇率。默认显示美元，浏览器记住选择；无可用汇率时显示美元。金额输入框始终以 `$` 为单位。
- 页面金额保留四位小数。正数舍入后为零时，显示为 `<$0.0001` 或 `<¥0.0001`。
- 登录后可通过 `GET /api/exchange-rate` 查看汇率。`usd_cny` 是每 1 美元对应的人民币元数，可直接乘以美元金额；`published_at` 和 `fetched_at` 分别为发布时间和获取时间。无可用汇率时这三个字段均为 `null`。
- 管理员可在“费用核算”（`/admin/billing`）导出符合当前筛选条件的全部用户数据，不受分页限制。XLSX 中的美元和人民币金额分列存储，表头列出每 100 美元的中行折算价、发布时间和获取时间（北京时间）。金额和牌价保留原始数值，显示四位小数；舍入后为零的正数显示为 `<0.0001`。无可用牌价时，人民币金额留空。

### 模型管理与请求测试

- “模型管理”（`/admin/models`）默认筛选“CPA 可用模型”，包含未定价模型。清除状态筛选可查看完整价格库。
- “用户配额倍率”作用于按次或按 Token 的档位费用。倍率为 1 时按原价计费，为 0 时用户免费；凭证用量始终按原始费用统计。“可用模型”展示已乘倍率的价格。保存倍率只影响新计费，管理员可通过“覆盖历史倍率”预览并确认调整仍保留明细的已定价请求。每次覆盖均以原始费用为基准。
- Token 模型按 USD / 百万 Token 维护输入、输出、缓存读、缓存写价格；模型名包含 `image` 的模型按每次成功调用固定 USD 计费，未设置每次价格时会被视为未定价。
- 对于 CPA v2 标记为 `inconsistent` 的 Token 用量，入库和补计按 CPAMC 的规则拆分原始计数。普通输入为输入减去缓存读写，最低为 0。缓存读写分别计价，输出只计一次，推理 Token 不另收费。缺少模型价格或只有总量时保留未定价状态。
- 请求费用在入库时确定。管理员可从模型行的“…”菜单或“费用核算”的未定价提示打开“补计费用”。按时间范围预览，勾选用户和模型，核对金额后确认。每批最多 500 条，仅处理保留明细、未定价、按现价可计算出正费用的成功请求。
- 补计使用请求发生时的计费档位，按到期顺序扣减确认时的配额及额度卡。未关联用户或当前配额不限的请求只补记费用。有配额限制的用户须有对应的原始未定价流水；配额不足时整批取消，不产生部分扣费。
- 价格从 models.dev 同步，手动价格优先。无法直连时可在“模型管理”中配置代理。
- API 密钥页每个 Key 都提供“请求测试”，弹窗会展示 Base URL、接口 URL、鉴权 Header、curl 示例，并可真实发送一次测试请求。
- 请求测试支持 Chat Completions、Responses 和 Claude Messages 三种接口格式，示例和测试请求会随选择自动切换。

### 数据目录

默认运行数据目录：

```text
data/
```

默认 SQLite 数据库：

```text
data/db/cpa_helper.sqlite3
```

可以通过环境变量覆盖运行数据目录：

```powershell
$env:CPA_HELPER_DATA_DIR="<your-data-dir>"
```

然后再启动后端服务。

### 账号巡检

“巡检设置”页面用于维护 Codex auth file：

- Cron 表达式决定自动巡检周期。
- 额度阈值决定何时降级或恢复账号优先级。
- “只检查不修改”开启时只记录计划操作，不会禁用账号或调整优先级。
- 按条件扫描会对比本地已记录账号与 CPA 当前账号列表：本地缺少的账号会先请求一次额度并记录，本地多出的账号会移除。
- 优先级规则按账号类型控制默认调度权重。
- “账号状态”页面可查看健康、额度、最近巡检、启停状态和手动优先级。

## 开发与检查

### 本地隔离测试

如果本机已经运行正式服务，测试时不要复用正式端口和真实数据目录。建议后端使用临时端口和临时数据目录：

```powershell
cd backend
$env:CPA_HELPER_ADDR=":18318"
$env:CPA_HELPER_DATA_DIR="$env:TEMP\cpa-helper-test-data"
go run ./cmd/cpa-helper
```

前端测试服务使用独立端口，并把 Vite 代理指向测试后端：

```powershell
cd frontend
$env:CPA_HELPER_PROXY_TARGET="http://127.0.0.1:18318"
npm run dev -- --host 127.0.0.1 --port 5174 --strictPort
```

自动化验证默认不要使用真实 CPA 地址和真实管理密钥。涉及自动巡检、账号启停、优先级调整或删除操作时，应使用假的 CLIProxyAPI / CPAMC 测试替身，并优先开启“只检查不修改”；只有明确确认风险后才连接真实 CPA。

### 版本管理

项目版本统一写在根目录 `VERSION` 文件中，例如 `0.1.0`。GitHub Actions 会读取它并推送 `walkingd/cpa-helper:v0.1.0` 和 `walkingd/cpa-helper:latest`；前端构建也会读取同一个文件并显示为 `v0.1.0`。

后端：

```powershell
cd backend
go fmt ./...
go test ./...
```

前端：

```powershell
cd frontend
npm run lint
npm run build
```

数据库结构：

```powershell
cd backend
go test ./...
```

Go 后端可执行文件提供 `migrate`、`serve` 和 `doctor` 子命令。不带子命令的默认启动路径会先运行对应数据库的内嵌 goose 迁移再启动服务；`serve` 只执行只读启动检查，数据库缺失或版本落后时会直接失败。迁移文件位于 `backend/migrations/`，不再需要 Alembic。
SQLite 部署升级时继续挂载旧的 `data/db/cpa_helper.sqlite3`；迁移逻辑已经随 Go 二进制打包，不会读取旧源码目录。

PostgreSQL 通过 `CPA_HELPER_DATABASE_URL` 启用，连接池 `CPA_HELPER_DB_MAX_CONNS` 默认 16（范围 2–100）。已有 SQLite 数据必须停写后，向**空 PostgreSQL 库**执行 `import-sqlite --source <副本路径>`，再执行 `verify-sqlite --source <副本路径>` 和 `doctor`；不要先初始化目标库。工具保留历史费用、ID、配额及额度卡流水、去重账本和会话密钥，逐表核对行数/摘要，失败回滚。完整备份、切换、验证及回滚步骤见[迁移文档](docs/postgresql-migration.md)，Linux host 网络部署可用 [Compose 覆盖配置](docker-compose.postgres.yml)。仍然只运行一个应用实例，不支持在线双写或多副本。

## 贡献

欢迎提交 Issue 和 Pull Request。建议在提交前完成以下检查：

- 后端通过 `go fmt ./...` 和 `go test ./...`。
- 前端通过 `npm run lint` 和 `npm run build`。
- 涉及关系型数据库结构变化时，同步新增或更新 `backend/migrations/` 下的 goose 迁移。
- 不提交本地运行数据、虚拟环境、构建产物或密钥。

## 致谢

感谢 [Linux.do](https://linux.do/) 站点及其社区为项目开发与交流提供支持与启发。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
