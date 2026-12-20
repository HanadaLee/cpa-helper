export type CPAConfigFieldKind = 'boolean' | 'string' | 'number' | 'decimal' | 'select' | 'string-list' | 'integer-list' | 'yaml' | 'yaml-object'
export type CPAConfigSectionGroup = 'foundation' | 'requests' | 'features'

export interface CPAConfigOption {
  value: string
  labelZH: string
  labelEN: string
}

export interface CPAConfigFieldDefinition {
  key: string
  path: string[]
  kind: CPAConfigFieldKind
  labelZH: string
  labelEN: string
  descriptionZH?: string
  descriptionEN?: string
  placeholder?: string
  defaultValue?: string | boolean
  options?: CPAConfigOption[]
  wide?: boolean
  secret?: boolean
  advanced?: boolean
}

export interface CPAConfigSectionDefinition {
  v8Only?: boolean
  group?: CPAConfigSectionGroup
  key: string
  labelZH: string
  labelEN: string
  descriptionZH: string
  descriptionEN: string
  fields: CPAConfigFieldDefinition[]
}

const booleanField = (
  key: string,
  path: string[],
  labelZH: string,
  labelEN: string,
  descriptionZH: string,
  descriptionEN: string,
  defaultValue = false,
): CPAConfigFieldDefinition => ({
  key,
  path,
  kind: 'boolean',
  labelZH,
  labelEN,
  descriptionZH,
  descriptionEN,
  defaultValue,
  wide: true,
})

const routingOptions: CPAConfigOption[] = [
  { value: 'round-robin', labelZH: '轮询', labelEN: 'Round robin' },
  { value: 'weighted-round-robin', labelZH: '加权轮询', labelEN: 'Weighted round robin' },
  { value: 'fill-first', labelZH: '优先填满', labelEN: 'Fill first' },
]

const rawConfigSections: CPAConfigSectionDefinition[] = [
  {
    key: 'server',
    labelZH: '服务与访问',
    labelEN: 'Server & Access',
    descriptionZH: '管理监听地址、TLS、认证目录、管理面板与客户端 API 密钥。',
    descriptionEN: 'Manage listener, TLS, auth storage, remote management, and client API keys.',
    fields: [
      { key: 'host', path: ['host'], kind: 'string', labelZH: '监听地址', labelEN: 'Listen host', placeholder: '0.0.0.0' },
      { key: 'port', path: ['port'], kind: 'number', labelZH: '监听端口', labelEN: 'Listen port', placeholder: '8317' },
      { key: 'max-request-body-bytes', path: ['max-request-body-bytes'], kind: 'number', labelZH: '最大请求体（字节）', labelEN: 'Maximum request body (bytes)', descriptionZH: '限制 CPA 接收的单个请求体大小；0 表示使用 Core 默认策略。', descriptionEN: 'Limit the size of a single request body accepted by CPA; 0 uses the Core default.' },
      booleanField('tls-enable', ['tls', 'enable'], '启用 TLS', 'Enable TLS', '由 CPA 直接提供 HTTPS。', 'Serve HTTPS directly from CPA.'),
      { key: 'tls-cert', path: ['tls', 'cert'], kind: 'string', labelZH: 'TLS 证书文件', labelEN: 'TLS certificate file' },
      { key: 'tls-key', path: ['tls', 'key'], kind: 'string', labelZH: 'TLS 私钥文件', labelEN: 'TLS private key file' },
      { key: 'auth-dir', path: ['auth-dir'], kind: 'string', labelZH: '认证文件目录', labelEN: 'Auth directory' },
      booleanField('rm-allow-remote', ['remote-management', 'allow-remote'], '允许远程管理', 'Allow remote management', '允许非本机地址访问管理 API。', 'Allow non-loopback access to the management API.'),
      { key: 'rm-secret-key', path: ['remote-management', 'secret-key'], kind: 'string', labelZH: '远程管理密钥', labelEN: 'Remote management secret', secret: true },
      booleanField('rm-disable-panel', ['remote-management', 'disable-control-panel'], '禁用控制面板', 'Disable control panel', '关闭 CPA 自带的管理面板。', 'Disable the built-in CPA management panel.'),
      booleanField('rm-disable-auto-update', ['remote-management', 'disable-auto-update-panel'], '禁用面板自动更新', 'Disable panel auto-update', '阻止 CPA 自动更新面板资源。', 'Prevent automatic panel asset updates.'),
      { key: 'rm-panel-repo', path: ['remote-management', 'panel-github-repository'], kind: 'string', labelZH: '面板仓库', labelEN: 'Panel repository', placeholder: 'owner/repository' },
      { key: 'github-token', path: ['github-token'], kind: 'string', labelZH: 'GitHub Token', labelEN: 'GitHub Token', descriptionZH: '用于访问私有 GitHub 资源或提高 GitHub API 限额，保存时不会回显明文。', descriptionEN: 'Used for private GitHub resources or higher API limits; the value is not echoed after saving.', secret: true },
      { key: 'api-keys', path: ['api-keys'], kind: 'string-list', labelZH: '客户端 API 密钥', labelEN: 'Client API keys', descriptionZH: '每行填写一个密钥。', descriptionEN: 'Enter one key per line.', wide: true, secret: true },
      booleanField('plugins-enabled', ['plugins', 'enabled'], '启用插件', 'Enable plugins', '启用 CPA 插件运行时。', 'Enable the CPA plugin runtime.'),
      { key: 'plugin-dir', path: ['plugins', 'dir'], kind: 'string', labelZH: '插件目录', labelEN: 'Plugin directory', placeholder: '/opt/cpa-pat-plugins', descriptionZH: '填写包含动态库插件的目录；完整插件版镜像的预置目录为 /opt/cpa-pat-plugins。', descriptionEN: 'Directory containing dynamic plugin libraries; the full plugin image bundles its plugins in /opt/cpa-pat-plugins.' },
      { key: 'plugin-configs', path: ['plugins', 'configs'], kind: 'yaml-object', labelZH: '插件配置', labelEN: 'Plugin configurations', descriptionZH: '按插件 ID 配置启用状态、权限和插件私有参数。', descriptionEN: 'Map plugin IDs to enabled flags, permissions and plugin-specific settings.', wide: true },
      { key: 'plugin-store-sources', path: ['plugins', 'store-sources'], kind: 'string-list', labelZH: '插件源', labelEN: 'Plugin store sources', descriptionZH: '每行填写一个插件源地址。', descriptionEN: 'Enter one plugin source URL per line.', wide: true },
      { key: 'plugin-store-auth', path: ['plugins', 'store-auth'], kind: 'yaml', labelZH: '插件源认证规则', labelEN: 'Plugin store authentication', descriptionZH: '使用 YAML 编辑认证规则数组。', descriptionEN: 'Edit the authentication rule array as YAML.', wide: true },
    ],
  },
  {
    key: 'runtime',
    labelZH: '运行与日志',
    labelEN: 'Runtime & Logging',
    descriptionZH: '配置运行模式、日志、代理、重试、冷却和协议入口。',
    descriptionEN: 'Configure runtime behavior, logging, proxying, retries, cooling, and protocol endpoints.',
    fields: [
      booleanField('debug', ['debug'], '调试模式', 'Debug mode', '输出更详细的调试日志。', 'Emit more detailed debug logs.'),
      booleanField('commercial-mode', ['commercial-mode'], '商业模式', 'Commercial mode', '启用商业版本运行模式。', 'Enable commercial runtime mode.'),
      booleanField('request-log', ['request-log'], '记录请求日志', 'Request logging', '记录代理请求的概要日志。', 'Record summary logs for proxied requests.'),
      booleanField('logging-to-file', ['logging-to-file'], '写入日志文件', 'Log to files', '将运行日志写入文件。', 'Write runtime logs to files.'),
      { key: 'logs-max-total-size', path: ['logs-max-total-size-mb'], kind: 'number', labelZH: '日志总大小上限（MB）', labelEN: 'Maximum total log size (MB)' },
      { key: 'error-logs-max-files', path: ['error-logs-max-files'], kind: 'number', labelZH: '错误日志文件上限', labelEN: 'Maximum error log files' },
      booleanField('usage-statistics', ['usage-statistics-enabled'], '启用用量统计', 'Enable usage statistics', '由 CPA 记录用量统计。', 'Let CPA collect usage statistics.'),
      { key: 'redis-queue-retention', path: ['redis-usage-queue-retention-seconds'], kind: 'number', labelZH: 'Redis 用量队列保留秒数', labelEN: 'Redis usage queue retention (seconds)' },
      { key: 'proxy-url', path: ['proxy-url'], kind: 'string', labelZH: '全局代理地址', labelEN: 'Global proxy URL', placeholder: 'http://127.0.0.1:7890' },
      { key: 'tls-handshake-timeout-seconds', path: ['tls-handshake-timeout-seconds'], kind: 'number', labelZH: 'TLS 握手超时（秒）', labelEN: 'TLS handshake timeout (seconds)', descriptionZH: '连接上游时等待 TLS 握手的最大时长。', descriptionEN: 'Maximum time to wait for an upstream TLS handshake.' },
      booleanField('force-model-prefix', ['force-model-prefix'], '强制模型前缀', 'Force model prefix', '要求请求模型名带提供商前缀。', 'Require provider prefixes in request model names.'),
      booleanField('passthrough-headers', ['passthrough-headers'], '透传响应头', 'Pass through response headers', '将上游响应头透传给客户端。', 'Pass upstream response headers to clients.'),
      { key: 'request-retry', path: ['request-retry'], kind: 'number', labelZH: '请求重试次数', labelEN: 'Request retries' },
      { key: 'max-retry-credentials', path: ['max-retry-credentials'], kind: 'number', labelZH: '最大重试凭证数', labelEN: 'Maximum retry credentials' },
      { key: 'max-retry-interval', path: ['max-retry-interval'], kind: 'number', labelZH: '最大重试间隔（秒）', labelEN: 'Maximum retry interval (seconds)' },
      { key: 'transient-cooldown', path: ['transient-error-cooldown-seconds'], kind: 'number', labelZH: '瞬时错误冷却（秒）', labelEN: 'Transient error cooldown (seconds)' },
      booleanField('disable-cooling', ['disable-cooling'], '禁用凭证冷却', 'Disable credential cooling', '发生错误时不自动冷却凭证。', 'Do not cool credentials automatically after errors.'),
      {
        key: 'disable-image-generation',
        path: ['disable-image-generation'],
        kind: 'select',
        labelZH: '图像生成限制',
        labelEN: 'Image generation restriction',
        defaultValue: 'false',
        options: [
          { value: 'false', labelZH: '不限制', labelEN: 'Disabled' },
          { value: 'true', labelZH: '全部禁用', labelEN: 'Disable all' },
          { value: 'chat', labelZH: '仅禁用聊天入口', labelEN: 'Disable chat only' },
          { value: 'passthrough', labelZH: '仅禁用透传入口', labelEN: 'Disable passthrough only' },
        ],
      },
      { key: 'gpt-image-base-model', path: ['gpt-image-2-base-model'], kind: 'string', labelZH: 'GPT Image 2 基础模型', labelEN: 'GPT Image 2 base model' },
      { key: 'auth-auto-refresh-workers', path: ['auth-auto-refresh-workers'], kind: 'number', labelZH: '认证自动刷新并发数', labelEN: 'Auth auto-refresh workers' },
      booleanField('ws-auth', ['ws-auth'], 'WebSocket 鉴权', 'WebSocket authentication', '对 WebSocket 请求执行 API 密钥校验。', 'Require API-key authentication for WebSocket requests.'),
      booleanField('gemini-cli-endpoint', ['enable-gemini-cli-endpoint'], '启用 Gemini CLI 入口', 'Enable Gemini CLI endpoint', '开放 Gemini CLI 兼容端点。', 'Expose the Gemini CLI compatible endpoint.'),
      booleanField('antigravity-signature-cache', ['antigravity-signature-cache-enabled'], 'Antigravity 签名缓存', 'Antigravity signature cache', '缓存 Antigravity 请求签名。', 'Cache Antigravity request signatures.', true),
      booleanField('antigravity-signature-bypass', ['antigravity-signature-bypass-strict'], 'Antigravity 严格绕过', 'Antigravity strict bypass', '启用严格签名绕过策略。', 'Enable strict signature bypass behavior.'),
    ],
  },
  {
    key: 'routing',
    labelZH: '配额、路由与流式',
    labelEN: 'Quota, Routing & Streaming',
    descriptionZH: '配置配额耗尽回退、凭证路由、会话亲和与流式保活。',
    descriptionEN: 'Configure quota fallback, credential routing, session affinity, and streaming keepalive.',
    fields: [
      booleanField('quota-switch-project', ['quota-exceeded', 'switch-project'], '配额耗尽时切换项目', 'Switch project on quota exhaustion', '当前项目耗尽时尝试其他项目。', 'Try another project when the current one is exhausted.', true),
      booleanField('quota-switch-preview', ['quota-exceeded', 'switch-preview-model'], '配额耗尽时切换预览模型', 'Switch preview model on quota exhaustion', '预览模型耗尽时尝试其他模型。', 'Try another preview model after quota exhaustion.', true),
      booleanField('quota-antigravity', ['quota-exceeded', 'antigravity-credits'], '使用 Antigravity Credits', 'Use Antigravity credits', '允许回退到 Antigravity Credits。', 'Allow fallback to Antigravity credits.'),
      { key: 'routing-strategy', path: ['routing', 'strategy'], kind: 'select', labelZH: '路由策略', labelEN: 'Routing strategy', defaultValue: 'round-robin', options: routingOptions },
      booleanField('routing-session-affinity', ['routing', 'session-affinity'], '会话亲和', 'Session affinity', '相同会话优先使用同一凭证。', 'Prefer the same credential for the same session.'),
      { key: 'routing-session-ttl', path: ['routing', 'session-affinity-ttl'], kind: 'string', labelZH: '会话亲和有效期', labelEN: 'Session affinity TTL', placeholder: '1h' },
      { key: 'streaming-keepalive', path: ['streaming', 'keepalive-seconds'], kind: 'number', labelZH: '流式保活间隔（秒）', labelEN: 'Streaming keepalive (seconds)' },
      { key: 'streaming-bootstrap-retries', path: ['streaming', 'bootstrap-retries'], kind: 'number', labelZH: '流式启动重试次数', labelEN: 'Streaming bootstrap retries' },
      { key: 'nonstream-keepalive', path: ['nonstream-keepalive-interval'], kind: 'number', labelZH: '非流式保活间隔（秒）', labelEN: 'Non-stream keepalive interval (seconds)' },
    ],
  },
  {
    key: 'headers',
    labelZH: '请求头默认值',
    labelEN: 'Header Defaults',
    descriptionZH: '覆盖 Claude 与 Codex 上游请求使用的客户端标识和运行环境信息。',
    descriptionEN: 'Override client identity and runtime headers sent to Claude and Codex upstreams.',
    fields: [
      { key: 'claude-user-agent', path: ['claude-header-defaults', 'user-agent'], kind: 'string', labelZH: 'Claude User-Agent', labelEN: 'Claude User-Agent' },
      { key: 'claude-package-version', path: ['claude-header-defaults', 'package-version'], kind: 'string', labelZH: 'Claude 包版本', labelEN: 'Claude package version' },
      { key: 'claude-runtime-version', path: ['claude-header-defaults', 'runtime-version'], kind: 'string', labelZH: 'Claude 运行时版本', labelEN: 'Claude runtime version' },
      { key: 'claude-os', path: ['claude-header-defaults', 'os'], kind: 'string', labelZH: 'Claude 操作系统', labelEN: 'Claude OS' },
      { key: 'claude-arch', path: ['claude-header-defaults', 'arch'], kind: 'string', labelZH: 'Claude 架构', labelEN: 'Claude architecture' },
      { key: 'claude-timeout', path: ['claude-header-defaults', 'timeout'], kind: 'string', labelZH: 'Claude 超时标记', labelEN: 'Claude timeout header' },
      booleanField('claude-stabilize-profile', ['claude-header-defaults', 'stabilize-device-profile'], '固定 Claude 设备画像', 'Stabilize Claude device profile', '保持设备相关请求头稳定。', 'Keep device-related request headers stable.'),
      { key: 'codex-user-agent', path: ['codex-header-defaults', 'user-agent'], kind: 'string', labelZH: 'Codex User-Agent', labelEN: 'Codex User-Agent' },
      { key: 'codex-beta-features', path: ['codex-header-defaults', 'beta-features'], kind: 'string', labelZH: 'Codex Beta Features', labelEN: 'Codex beta features' },
    ],
  },
  {
    key: 'codex',
    labelZH: 'Codex 重试',
    labelEN: 'Codex Retry',
    descriptionZH: '配置 Codex 身份混淆、异常思考重试、结果选择和竞速请求。',
    descriptionEN: 'Configure Codex identity masking, abnormal reasoning retries, result selection, and hedging.',
    fields: [
      booleanField('codex-identity-confuse', ['codex', 'identity-confuse'], 'Codex 身份混淆', 'Codex identity masking', '混淆发送给上游的身份信息。', 'Mask identity information sent upstream.'),
      {
        key: 'codex-retry-action', path: ['codex', 'abnormal-reasoning-retry', 'action'], kind: 'select', labelZH: '异常思考处理方式', labelEN: 'Abnormal reasoning action', defaultValue: 'disabled', options: [
          { value: 'disabled', labelZH: '关闭', labelEN: 'Disabled' },
          { value: 'observe-only', labelZH: '仅观察', labelEN: 'Observe only' },
          { value: 'retry', labelZH: '自动重试', labelEN: 'Retry' },
        ],
      },
      booleanField('codex-retry-enabled', ['codex', 'abnormal-reasoning-retry', 'enabled'], '启用异常思考重试', 'Enable abnormal reasoning retry', '兼容旧版 enabled 配置。', 'Maintain compatibility with the legacy enabled flag.'),
      { key: 'codex-retry-models', path: ['codex', 'abnormal-reasoning-retry', 'model-contains'], kind: 'string-list', labelZH: '匹配模型', labelEN: 'Model substrings', descriptionZH: '每行一个模型名片段。', descriptionEN: 'Enter one model substring per line.', wide: true },
      { key: 'codex-retry-efforts', path: ['codex', 'abnormal-reasoning-retry', 'reasoning-efforts'], kind: 'string-list', labelZH: '匹配思考等级', labelEN: 'Reasoning efforts', descriptionZH: '每行一个 reasoning effort。', descriptionEN: 'Enter one reasoning effort per line.', wide: true },
      { key: 'codex-retry-tokens', path: ['codex', 'abnormal-reasoning-retry', 'reasoning-tokens'], kind: 'integer-list', labelZH: '异常思考 Token', labelEN: 'Abnormal reasoning tokens', descriptionZH: '每行一个非负整数。', descriptionEN: 'Enter one non-negative integer per line.', wide: true },
      { key: 'codex-retry-auth-kinds', path: ['codex', 'abnormal-reasoning-retry', 'auth-kinds'], kind: 'string-list', labelZH: '匹配认证类型', labelEN: 'Authentication kinds', descriptionZH: '每行一个认证类型。', descriptionEN: 'Enter one authentication kind per line.', wide: true },
      { key: 'codex-retry-auth-ids', path: ['codex', 'abnormal-reasoning-retry', 'auth-ids'], kind: 'string-list', labelZH: '匹配认证 ID', labelEN: 'Authentication IDs', descriptionZH: '每行一个认证 ID；留空表示不限定。', descriptionEN: 'Enter one auth ID per line; leave empty for all.', wide: true },
      booleanField('codex-stream-buffer', ['codex', 'abnormal-reasoning-retry', 'stream-buffer'], '启用流缓冲', 'Enable stream buffer', '缓冲流式结果后判断是否需要重试。', 'Buffer streaming results before deciding whether to retry.', true),
      { key: 'codex-stream-buffer-max', path: ['codex', 'abnormal-reasoning-retry', 'stream-buffer-max-bytes'], kind: 'number', labelZH: '流缓冲上限（字节）', labelEN: 'Stream buffer limit (bytes)' },
      { key: 'codex-max-retries', path: ['codex', 'abnormal-reasoning-retry', 'max-retries'], kind: 'number', labelZH: '最大重试次数', labelEN: 'Maximum retries' },
      {
        key: 'codex-exhausted', path: ['codex', 'abnormal-reasoning-retry', 'exhausted-behavior'], kind: 'select', labelZH: '重试耗尽行为', labelEN: 'Exhausted behavior', defaultValue: 'error', options: [
          { value: 'error', labelZH: '返回错误', labelEN: 'Return error' },
          { value: 'pass-through', labelZH: '透传最佳结果', labelEN: 'Pass through result' },
        ],
      },
      {
        key: 'codex-usage-aggregation', path: ['codex', 'abnormal-reasoning-retry', 'client-usage-aggregation'], kind: 'select', labelZH: '客户端用量汇总', labelEN: 'Client usage aggregation', defaultValue: 'delivered-only', options: [
          { value: 'delivered-only', labelZH: '仅最终结果', labelEN: 'Delivered only' },
          { value: 'sum', labelZH: '全部求和', labelEN: 'Sum all' },
          { value: 'sum-with-delivered-total', labelZH: '求和并保留最终总量', labelEN: 'Sum with delivered total' },
        ],
      },
      {
        key: 'codex-delivery-policy', path: ['codex', 'abnormal-reasoning-retry', 'delivery-policy'], kind: 'select', labelZH: '结果交付策略', labelEN: 'Delivery policy', defaultValue: 'best-non-special', options: [
          { value: 'best-non-special', labelZH: '最佳普通结果', labelEN: 'Best non-special' },
          { value: 'first-non-special', labelZH: '首个普通结果', labelEN: 'First non-special' },
          { value: 'max-output', labelZH: '最大输出', labelEN: 'Maximum output' },
          { value: 'latest', labelZH: '最新结果', labelEN: 'Latest' },
        ],
      },
      {
        key: 'codex-fallback-policy', path: ['codex', 'abnormal-reasoning-retry', 'fallback-policy'], kind: 'select', labelZH: '异常结果回退策略', labelEN: 'Fallback policy', defaultValue: 'best-special', options: [
          { value: 'best-special', labelZH: '最佳异常结果', labelEN: 'Best special' },
          { value: 'max-output-special', labelZH: '最大异常输出', labelEN: 'Maximum special output' },
          { value: 'latest-special', labelZH: '最新异常结果', labelEN: 'Latest special' },
        ],
      },
      booleanField('codex-hedged-enabled', ['codex', 'abnormal-reasoning-retry', 'hedged-retry', 'enabled'], '启用竞速重试', 'Enable hedged retry', '延迟后并发发起另一条请求。', 'Start another request concurrently after a delay.'),
      {
        key: 'codex-hedged-mode', path: ['codex', 'abnormal-reasoning-retry', 'hedged-retry', 'mode'], kind: 'select', labelZH: '竞速模式', labelEN: 'Hedged retry mode', defaultValue: 'quality', options: [
          { value: 'quality', labelZH: '质量优先', labelEN: 'Quality' },
          { value: 'speed', labelZH: '速度优先', labelEN: 'Speed' },
        ],
      },
      { key: 'codex-hedge-delay', path: ['codex', 'abnormal-reasoning-retry', 'hedged-retry', 'hedge-delay-ms'], kind: 'number', labelZH: '竞速延迟（毫秒）', labelEN: 'Hedge delay (ms)' },
      booleanField('codex-hedge-distinct-auth', ['codex', 'abnormal-reasoning-retry', 'hedged-retry', 'require-distinct-auth'], '要求不同认证', 'Require distinct auth', '竞速请求必须使用不同凭证。', 'Require hedged requests to use a different credential.', true),
    ],
  },
  {
    key: 'payload',
    labelZH: '请求体规则',
    labelEN: 'Payload Rules',
    descriptionZH: '编辑默认参数、原始参数、覆盖和过滤规则；每项使用 YAML 数组格式。',
    descriptionEN: 'Edit default, raw, override, and filter rules. Each field uses a YAML array.',
    fields: [
      { key: 'payload-default', path: ['payload', 'default'], kind: 'yaml', labelZH: '默认参数规则', labelEN: 'Default rules', wide: true },
      { key: 'payload-default-raw', path: ['payload', 'default-raw'], kind: 'yaml', labelZH: '默认原始参数规则', labelEN: 'Default raw rules', wide: true },
      { key: 'payload-override', path: ['payload', 'override'], kind: 'yaml', labelZH: '覆盖参数规则', labelEN: 'Override rules', wide: true },
      { key: 'payload-override-raw', path: ['payload', 'override-raw'], kind: 'yaml', labelZH: '覆盖原始参数规则', labelEN: 'Override raw rules', wide: true },
      { key: 'payload-filter', path: ['payload', 'filter'], kind: 'yaml', labelZH: '参数过滤规则', labelEN: 'Filter rules', wide: true },
    ],
  },
]

rawConfigSections.push({
  key: 'core-v8',
  labelZH: 'Core 高级配置', labelEN: 'Core Advanced',
  descriptionZH: '管理新版 Core 的持久化、会话、客户端适配与上游行为。对象字段使用 YAML，留空恢复默认。',
  descriptionEN: 'Manage current Core persistence, sessions, client compatibility, and upstream behavior. Object fields use YAML; leave empty to restore defaults.',
  v8Only: true,
  fields: [
    { key: 'usage-detail-max-records', path: ['observability', 'usage', 'usage-detail-max-records'], kind: 'number', labelZH: '内存用量明细上限（条）', labelEN: 'In-memory usage detail limit (records)', placeholder: '0', descriptionZH: '每个 Core 实例独立计数，0 为不限。调低上限会淘汰最早写入的明细，不改变累计用量、采集队列或 Helper 的历史账单。', descriptionEN: 'Per Core instance; 0 means unlimited. Lowering the limit evicts the oldest recorded details without changing lifetime counters, the collection queue or historical Helper bills.' },
    { key: 'cooldown-status-code', path: ['cooldown-status-code'], kind: 'number', labelZH: '冷却耗尽状态码', labelEN: 'Cooldown exhaustion status code', placeholder: '0', descriptionZH: '所有可用凭证都在冷却时返回给客户端的 HTTP 状态码；0 表示默认 429，可填写 400–599。', descriptionEN: 'HTTP status code returned to clients when all eligible credentials are cooling down. 0 uses 429; enter 400–599.' },
    { key: 'codex-compaction', path: ['client', 'codex', 'compaction'], kind: 'yaml-object', labelZH: 'Codex 压缩交接配置', labelEN: 'Codex compaction handoff', descriptionZH: '配置 prompt-profile（codex 或 legacy），以及可选的 summary-prompt 和 summary-prefix。', descriptionEN: 'Configure prompt-profile (codex or legacy), and optional summary-prompt and summary-prefix.', wide: true },
    booleanField('codex-video', ['codex-video'], 'Codex 视频读取', 'Codex video reads', '允许 Codex 客户端上传临时 MP4，并通过 Responses 读取服务端视频。', 'Allow Codex clients to upload temporary MP4 files and read server-side video through Responses.'),
    { key: 'codex-extra-user-agents', path: ['client', 'codex', 'extra-user-agents'], kind: 'string-list', labelZH: '额外 Codex 客户端 User-Agent', labelEN: 'Extra Codex client User-Agents', placeholder: 'orca_desktop', descriptionZH: '每行填写一个 User-Agent 或产品前缀；内置 Codex 客户端始终会被识别。', descriptionEN: 'Enter one User-Agent or product prefix per line. Built-in Codex clients remain recognized.', wide: true },
    { key: 'resource-allowlists', path: ['access', 'resource-allowlists'], kind: 'yaml-object', labelZH: '资源授权名单', labelEN: 'Resource allowlists', descriptionZH: '按认证文件、上游凭证 ID 或模型填写客户端 Key 的 ref，不填写明文密钥。资源值为 [] 时拒绝所有客户端。', descriptionEN: 'Map auth-files, upstream-api-keys or models to client key refs, not plaintext keys. An empty array denies every client for that resource.', wide: true },
    booleanField('auto-model-enabled', ['routing', 'auto-model', 'enabled'], '启用全局自动选模', 'Enable global auto model selection', '仅用于没有显式 auto 别名的请求。', 'Applies only when no explicit auto alias exists.'),
    { key: 'auto-model-candidates', path: ['routing', 'auto-model', 'candidates'], kind: 'string-list', labelZH: '自动选模候选顺序', labelEN: 'Auto model candidates', descriptionZH: '每行一个模型，按填写顺序选择。', descriptionEN: 'Enter one model per line in selection order.', wide: true },
    { key: 'streaming-send-keepalive-before-ft', path: ['requests', 'streaming', 'send-keepalive-before-ft'], kind: 'boolean', labelZH: '首 Token 前发送保活', labelEN: 'Send keepalive before first token', descriptionZH: '上游首 Token 尚未返回时也按保活间隔发送流式保活。', descriptionEN: 'Send streaming keepalives at the configured interval before the first upstream token arrives.', wide: true },
    { key: 'payload-replace', path: ['requests', 'payload', 'replace'], kind: 'yaml', labelZH: '请求文本替换规则', labelEN: 'Payload replacement rules', wide: true },
    booleanField('claude-oauth-create-key-scope', ['oauth', 'providers', 'claude', 'oauth-include-create-api-key'], 'Claude OAuth 请求创建密钥权限', 'Request the Claude OAuth key creation scope', '只影响后续 OAuth 登录。', 'Only applies to subsequent OAuth logins.', true),
    booleanField('kv-disabled', ['server', 'kv-store', 'disabled'], '禁用本地 KV', 'Disable local KV', '关闭本地 KV 持久化。', 'Disable local KV persistence.'),
    { key: 'kv-path', path: ['server', 'kv-store', 'path'], kind: 'string', labelZH: 'KV 文件路径', labelEN: 'KV file path', descriptionZH: '留空时使用认证目录中的 kv.db。', descriptionEN: 'Defaults to kv.db in the authentication directory.' },
    { key: 'kv-sync-mode', path: ['server', 'kv-store', 'sync-mode'], kind: 'select', labelZH: 'KV 同步模式', labelEN: 'KV sync mode', defaultValue: 'sync', options: [
      { value: 'sync', labelZH: '每次写入同步', labelEN: 'Sync each write' },
      { value: 'batch', labelZH: '批量同步', labelEN: 'Batch fsync' },
      { value: 'periodic', labelZH: '定时同步（可能丢失近期写入）', labelEN: 'Periodic sync (may lose recent writes)' },
    ], descriptionZH: 'local bbolt 的落盘方式。periodic 性能更好，但异常断电后可能需要删除 kv.db。', descriptionEN: 'Local bbolt durability mode. Periodic is faster but an abrupt crash may require removing kv.db.' },
    { key: 'kv-sync-interval', path: ['server', 'kv-store', 'sync-interval'], kind: 'string', labelZH: 'KV 定时同步间隔', labelEN: 'KV periodic sync interval', placeholder: '5s', descriptionZH: '仅 periodic 模式使用，最小 100ms。', descriptionEN: 'Used only by periodic mode; minimum 100ms.' },
    { key: 'kv-ttl-refresh-threshold', path: ['server', 'kv-store', 'ttl-refresh-threshold'], kind: 'decimal', labelZH: 'KV 刷新阈值', labelEN: 'KV refresh threshold', placeholder: '0', descriptionZH: '0 表示每次命中都刷新；0 到 1 之间时可跳过剩余 TTL 仍充足的滑动续期写入。', descriptionEN: '0 refreshes on every hit; values between 0 and 1 skip sliding-TTL writes while remaining TTL is still sufficient.' },
    booleanField('save-cooldown', ['routing', 'cooldown', 'save-cooldown-status'], '持久保存冷却状态', 'Persist cooldown state', '在凭证文件旁保存冷却状态。', 'Save cooldown state next to credential files.'),
    booleanField('session-subagents', ['routing', 'session-affinity-subagents'], '子代理继承会话亲和', 'Inherit session affinity for subagents', '启用会话亲和时，子代理优先继承父会话凭证。', 'When session affinity is enabled, subagents prefer their parent session credential.', true),
    { key: 'session-rebind', path: ['routing', 'session-affinity-rebind-on'], kind: 'select', labelZH: '会话重新绑定策略', labelEN: 'Session rebind policy', defaultValue: 'any', options: [
      { value: 'any', labelZH: '任意凭证故障', labelEN: 'Any credential failure' },
      { value: 'quota', labelZH: '仅配额故障', labelEN: 'Quota failures only' },
      { value: 'never', labelZH: '不自动重新绑定', labelEN: 'Never rebind' },
    ] },
    { key: 'routing-rebind-models', path: ['routing', 'session-affinity-rebind-on-models'], kind: 'string-list', labelZH: '允许重新绑定的模型', labelEN: 'Rebind model allowlist', descriptionZH: '每行一个模型名；填写后仅这些模型会在凭证故障时重新绑定会话。', descriptionEN: 'One model per line; when set, only these models may rebind sessions after a credential failure.', wide: true },
    { key: 'reasoning-policy', path: ['requests', 'reasoning-effort'], kind: 'yaml', labelZH: '推理强度策略', labelEN: 'Reasoning effort policy', wide: true },
    booleanField('multi-agent-v2', ['client', 'codex', 'optimize-multi-agent-v2'], 'Codex 多代理适配', 'Codex multi-agent compatibility', '适配 Codex 多代理请求与工具行为。', 'Adapt Codex multi-agent requests and tool behavior.'),
    booleanField('apply-patch', ['client', 'codex', 'enable-apply-patch'], 'Codex apply_patch 适配', 'Codex apply_patch compatibility', '启用 Core 的 apply_patch 客户端适配。', 'Enable Core apply_patch client compatibility.'),
    booleanField('show-commentary', ['client', 'claude', 'show-codex-commentary'], '保留 Codex commentary', 'Preserve Codex commentary', '向 Claude 客户端呈现 Codex commentary。', 'Expose Codex commentary to Claude clients.'),
    { key: 'search-result-cache', path: ['client', 'codex', 'web-search-result-cache'], kind: 'yaml-object', labelZH: '搜索结果回放缓存', labelEN: 'Search result replay cache', wide: true },
    { key: 'response-compression', path: ['server', 'response-compression'], kind: 'yaml-object', labelZH: '响应压缩配置', labelEN: 'Response compression', wide: true },
    { key: 'credential-concurrency', path: ['credentials', 'concurrency'], kind: 'yaml-object', labelZH: '凭证并发策略', labelEN: 'Credential concurrency policy', wide: true },
    { key: 'credential-in-flight', path: ['credentials', 'in-flight'], kind: 'yaml-object', labelZH: '在途请求策略', labelEN: 'In-flight request policy', wide: true },
    { key: 'codex-cache-affinity-strategy', path: ['upstream', 'codex', 'cache-affinity', 'strategy'], kind: 'select', labelZH: 'Codex 缓存亲和策略', labelEN: 'Codex cache affinity strategy', defaultValue: '', options: [
      { value: '', labelZH: '自动（沿用 Core 默认）', labelEN: 'Automatic (Core default)' },
      { value: 'client-aware', labelZH: '按客户端识别', labelEN: 'Client aware' },
      { value: 'stable-id', labelZH: '使用稳定 ID', labelEN: 'Stable ID' },
      { value: 'legacy', labelZH: '旧版策略', labelEN: 'Legacy' },
    ], descriptionZH: '控制 Codex 请求在凭证之间保持缓存亲和时使用的会话标识。', descriptionEN: 'Controls the session identity used to keep Codex cache affinity across credentials.' },
    { key: 'codex-zcode-context-usage', path: ['upstream', 'codex', 'zcode-context-usage'], kind: 'select', labelZH: 'ZCode 上下文用量处理', labelEN: 'ZCode context usage handling', defaultValue: '', options: [
      { value: '', labelZH: '自动（沿用 Core 默认）', labelEN: 'Automatic (Core default)' },
      { value: 'disabled', labelZH: '关闭', labelEN: 'Disabled' },
      { value: 'observe', labelZH: '仅观察', labelEN: 'Observe only' },
      { value: 'correct', labelZH: '检测并校正', labelEN: 'Detect and correct' },
    ], descriptionZH: '针对 ZCode 客户端声明上下文用量的兼容策略。', descriptionEN: 'Compatibility policy for context usage reported by ZCode clients.' },
    { key: 'codex-outbound-transport', path: ['upstream', 'codex', 'outbound', 'transport'], kind: 'select', labelZH: 'Codex 出站传输方式', labelEN: 'Codex outbound transport', defaultValue: '', options: [
      { value: '', labelZH: '自动（沿用 Core 默认）', labelEN: 'Automatic (Core default)' },
      { value: 'follow', labelZH: '跟随客户端', labelEN: 'Follow client' },
      { value: 'websocket', labelZH: 'WebSocket', labelEN: 'WebSocket' },
      { value: 'auto', labelZH: '自动选择', labelEN: 'Auto' },
    ], descriptionZH: '决定 Codex 请求使用 HTTP 还是 WebSocket 发往上游。', descriptionEN: 'Choose whether Codex requests reach upstream over HTTP or WebSocket.' },
    { key: 'codex-outbound-websocket-threshold-bytes', path: ['upstream', 'codex', 'outbound', 'websocket-threshold-bytes'], kind: 'number', labelZH: 'WebSocket 切换阈值（字节）', labelEN: 'WebSocket switch threshold (bytes)', placeholder: '786432', descriptionZH: '自动选择传输方式时，请求体达到该大小后优先切到 WebSocket。', descriptionEN: 'When auto-selecting transport, prefer WebSocket once the request body reaches this size.' },
    { key: 'codex-outbound-request-compression', path: ['upstream', 'codex', 'outbound', 'request-compression'], kind: 'select', labelZH: 'Codex 请求体压缩', labelEN: 'Codex request compression', defaultValue: '', options: [
      { value: '', labelZH: '自动（沿用 Core 默认）', labelEN: 'Automatic (Core default)' },
      { value: 'auto', labelZH: '自动压缩', labelEN: 'Auto' },
      { value: 'none', labelZH: '不压缩', labelEN: 'None' },
    ], descriptionZH: '控制发往 Codex 上游的请求体压缩策略。', descriptionEN: 'Control request body compression for Codex upstreams.' },
    { key: 'codex-outbound-accept-encoding', path: ['upstream', 'codex', 'outbound', 'accept-encoding'], kind: 'select', labelZH: 'Codex Accept-Encoding', labelEN: 'Codex Accept-Encoding', defaultValue: '', options: [
      { value: '', labelZH: '自动（沿用 Core 默认）', labelEN: 'Automatic (Core default)' },
      { value: 'official', labelZH: '官方格式', labelEN: 'Official' },
      { value: 'legacy', labelZH: '兼容格式', labelEN: 'Legacy' },
    ], descriptionZH: '选择 Codex 上游响应压缩声明格式。', descriptionEN: 'Choose the upstream response encoding announcement format for Codex.' },
    { key: 'codex-model-fallback', path: ['upstream', 'codex', 'model-fallback'], kind: 'yaml-object', labelZH: 'Codex 模型回退', labelEN: 'Codex model fallback', wide: true },
    { key: 'codex-continuity', path: ['upstream', 'codex', 'rate-limit-continuity'], kind: 'yaml-object', labelZH: 'Codex 限流连续性', labelEN: 'Codex rate-limit continuity', wide: true },
    { key: 'claude-timezone', path: ['upstream', 'claude', 'header-defaults', 'timezone'], kind: 'string', labelZH: 'Claude 时区', labelEN: 'Claude timezone' },
    booleanField('claude-upstream-compression', ['upstream', 'claude', 'upstream-request-compression'], 'Claude 上游请求压缩', 'Claude upstream request compression', '对 api.anthropic.com 的请求体启用 gzip 压缩。', 'Enable gzip request bodies for api.anthropic.com.'),
    booleanField('claude-caller-reminder', ['upstream', 'claude', 'cloak', 'caller-system-as-reminder'], 'Claude 调用方提示放入首轮用户消息', 'Place Claude caller prompts in first user message', '伪装 Claude 请求时，将调用方 system prompt 作为 system-reminder 放入首条用户消息。', 'Place caller system prompts into the first user message as system-reminder blocks when cloaking Claude requests.'),
    { key: 'claude-cloak-cache-ttl', path: ['upstream', 'claude', 'cloak', 'cache-ttl'], kind: 'select', labelZH: 'Claude 伪装缓存有效期', labelEN: 'Claude cloak cache TTL', defaultValue: '', options: [
      { value: '', labelZH: '沿用运行策略', labelEN: 'Inherit runtime policy' },
      { value: '5m', labelZH: '5 分钟', labelEN: '5 minutes' },
      { value: '1h', labelZH: '1 小时', labelEN: '1 hour' },
    ], descriptionZH: '控制 Claude 伪装请求的缓存有效期。', descriptionEN: 'Set the cache lifetime used by Claude cloak requests.' },
    { key: 'meta-connection-pool', path: ['upstream', 'meta', 'connection-pool'], kind: 'yaml-object', labelZH: 'Meta 连接池配置', labelEN: 'Meta connection pool', descriptionZH: '配置上游 HTTP/1.1 连接池的 enabled、idle-conn-timeout 和 max-idle-conns-per-host。', descriptionEN: 'Configure upstream HTTP/1.1 pooling with enabled, idle-conn-timeout and max-idle-conns-per-host.', wide: true },
    { key: 'google-ultra-client-id', path: ['oauth', 'providers', 'google-ultra', 'client-id'], kind: 'string', labelZH: 'Google AI Ultra OAuth Client ID', labelEN: 'Google AI Ultra OAuth Client ID', descriptionZH: '与 Client Secret、Client Version 同时配置后启用 Google AI Ultra 登录。', descriptionEN: 'Configure together with Client Secret and Client Version to enable Google AI Ultra login.' },
    { key: 'google-ultra-client-secret', path: ['oauth', 'providers', 'google-ultra', 'client-secret'], kind: 'string', secret: true, labelZH: 'Google AI Ultra OAuth Client Secret', labelEN: 'Google AI Ultra OAuth Client Secret' },
    { key: 'google-ultra-client-version', path: ['oauth', 'providers', 'google-ultra', 'client-version'], kind: 'string', labelZH: 'Google AI Ultra Client Version', labelEN: 'Google AI Ultra Client Version', descriptionZH: '作为 x-goog-api-client 和 User-Agent 使用的客户端版本标识。', descriptionEN: 'Client version used for x-goog-api-client and User-Agent.' },
    { key: 'models-catalog', path: ['models', 'catalog'], kind: 'string', labelZH: '通用模型目录', labelEN: 'General model catalog', descriptionZH: '可选的自定义模型目录地址，覆盖默认通用模型来源。', descriptionEN: 'Optional custom catalog URL overriding the default general model source.' },
    { key: 'models-codex-catalog', path: ['models', 'codex-catalog'], kind: 'string', labelZH: 'Codex 模型目录', labelEN: 'Codex model catalog', descriptionZH: '可选的 Codex 专用模型目录地址。', descriptionEN: 'Optional model catalog URL used specifically for Codex.' },
    { key: 'models-devin-catalog', path: ['models', 'devin-catalog'], kind: 'string', labelZH: 'Devin 模型目录', labelEN: 'Devin model catalog', descriptionZH: '可选的 Devin 专用模型目录地址。', descriptionEN: 'Optional model catalog URL used specifically for Devin.' },
    { key: 'antigravity-sensitive-words', path: ['oauth', 'providers', 'antigravity', 'sensitive-words'], kind: 'string-list', labelZH: 'Antigravity 敏感词', labelEN: 'Antigravity sensitive words', descriptionZH: '每行一个敏感词，在 Antigravity 请求中替换或移除。', descriptionEN: 'One sensitive word per line to replace or remove in Antigravity requests.', wide: true },
    { key: 'antigravity-sensitive-words-replace', path: ['oauth', 'providers', 'antigravity', 'sensitive-words-replace'], kind: 'yaml-object', labelZH: 'Antigravity 敏感词替换表', labelEN: 'Antigravity literal replacements', descriptionZH: 'YAML 映射：原词 → 替换文本。', descriptionEN: 'YAML mapping from original literal to replacement text.', wide: true },
    { key: 'antigravity-sensitive-patterns-replace', path: ['oauth', 'providers', 'antigravity', 'sensitive-patterns-replace'], kind: 'yaml', labelZH: 'Antigravity 正则替换规则', labelEN: 'Antigravity pattern replacements', descriptionZH: '规则数组，每项包含 pattern 与 replacement。', descriptionEN: 'Rule array with pattern and replacement entries.', wide: true },
    { key: 'devin-sensitive-words', path: ['oauth', 'providers', 'devin', 'sensitive-words'], kind: 'string-list', labelZH: 'Devin 敏感词', labelEN: 'Devin sensitive words', descriptionZH: '每行一个敏感词，在 Devin 请求中替换或移除。', descriptionEN: 'One sensitive word per line to replace or remove in Devin requests.', wide: true },
    { key: 'devin-sensitive-words-replace', path: ['oauth', 'providers', 'devin', 'sensitive-words-replace'], kind: 'yaml-object', labelZH: 'Devin 敏感词替换表', labelEN: 'Devin literal replacements', descriptionZH: 'YAML 映射：原词 → 替换文本。', descriptionEN: 'YAML mapping from original literal to replacement text.', wide: true },
    { key: 'devin-sensitive-patterns-replace', path: ['oauth', 'providers', 'devin', 'sensitive-patterns-replace'], kind: 'yaml', labelZH: 'Devin 正则替换规则', labelEN: 'Devin pattern replacements', descriptionZH: '规则数组，每项包含 pattern 与 replacement。', descriptionEN: 'Rule array with pattern and replacement entries.', wide: true },
  ],
})

const rawConfigFields = rawConfigSections.flatMap(section => section.fields)
const rawFieldByKey = new Map(rawConfigFields.map(field => [field.key, field]))

function fieldsFor(keys: string[]): CPAConfigFieldDefinition[] {
  return keys.map((key) => {
    const field = rawFieldByKey.get(key)
    if (!field) {
      throw new Error(`Unknown CPA config field: ${key}`)
    }
    return {
      ...field,
      advanced: field.advanced ?? (field.kind === 'yaml' || field.kind === 'yaml-object'),
    }
  })
}

export const cpaConfigGroups: Array<{
  key: CPAConfigSectionGroup
  labelZH: string
  labelEN: string
}> = [
  { key: 'foundation', labelZH: '基础设置', labelEN: 'Foundation' },
  { key: 'requests', labelZH: '请求与路由', labelEN: 'Requests & Routing' },
  { key: 'features', labelZH: '高级能力', labelEN: 'Advanced Features' },
]

export const cpaConfigSections: CPAConfigSectionDefinition[] = [
  {
    key: 'listener', group: 'foundation',
    labelZH: '服务监听', labelEN: 'Listener',
    descriptionZH: '设置监听地址、端口、请求体上限和 CPA 自身的 TLS。',
    descriptionEN: 'Configure the listener address, port, request body limit, and direct CPA TLS.',
    fields: fieldsFor(['host', 'port', 'max-request-body-bytes', 'tls-enable', 'tls-cert', 'tls-key']),
  },
  {
    key: 'management', group: 'foundation',
    labelZH: '管理面板', labelEN: 'Management',
    descriptionZH: '控制远程管理、管理密钥、控制面板与 GitHub Token。',
    descriptionEN: 'Control remote management, the management secret, the panel, and GitHub credentials.',
    fields: fieldsFor(['rm-allow-remote', 'rm-secret-key', 'rm-disable-panel', 'rm-disable-auto-update', 'rm-panel-repo', 'github-token']),
  },
  {
    key: 'access', group: 'foundation',
    labelZH: '客户端与认证', labelEN: 'Client & Auth',
    descriptionZH: '管理客户端 API 密钥、认证文件目录、自动刷新与 WebSocket 鉴权。',
    descriptionEN: 'Manage client API keys, auth storage, auto-refresh workers, and WebSocket authentication.',
    fields: fieldsFor(['auth-dir', 'api-keys', 'auth-auto-refresh-workers', 'ws-auth']),
  },
  {
    key: 'access-v8', group: 'foundation', v8Only: true,
    labelZH: '资源授权', labelEN: 'Resource Access',
    descriptionZH: '按认证文件、上游凭证 ID 或模型限制客户端 Key 可访问的资源。',
    descriptionEN: 'Restrict client keys to specific auth files, upstream credentials, or models.',
    fields: fieldsFor(['resource-allowlists']),
  },
  {
    key: 'oauth', group: 'foundation', v8Only: true,
    labelZH: 'OAuth 客户端', labelEN: 'OAuth Clients',
    descriptionZH: '配置 Google AI Ultra OAuth 应用及 Claude OAuth 权限范围。',
    descriptionEN: 'Configure Google AI Ultra OAuth credentials and Claude OAuth scope.',
    fields: fieldsFor(['google-ultra-client-id', 'google-ultra-client-secret', 'google-ultra-client-version', 'claude-oauth-create-key-scope']),
  },
  {
    key: 'logs', group: 'foundation',
    labelZH: '日志与调试', labelEN: 'Logs & Debug',
    descriptionZH: '控制调试日志、请求日志、文件日志及日志保留上限。',
    descriptionEN: 'Control debug output, request logging, file logs, and retention limits.',
    fields: fieldsFor(['debug', 'request-log', 'logging-to-file', 'logs-max-total-size', 'error-logs-max-files']),
  },
  {
    key: 'runtime', group: 'foundation',
    labelZH: '运行与用量统计', labelEN: 'Runtime & Usage',
    descriptionZH: '配置运行模式以及 CPA 的用量统计和 Redis 队列保留。',
    descriptionEN: 'Configure runtime mode, usage statistics, and Redis usage queue retention.',
    fields: fieldsFor(['commercial-mode', 'usage-statistics', 'redis-queue-retention']),
  },
  {
    key: 'usage-v8', group: 'foundation', v8Only: true,
    labelZH: '用量明细', labelEN: 'Usage Details',
    descriptionZH: '控制单个 Core 实例在内存中保留的请求明细数量。',
    descriptionEN: 'Control how many request details each Core instance retains in memory.',
    fields: fieldsFor(['usage-detail-max-records']),
  },
  {
    key: 'http', group: 'foundation',
    labelZH: '代理与连接', labelEN: 'Proxy & Connection',
    descriptionZH: '设置全局代理、TLS 握手超时和上游响应头透传。',
    descriptionEN: 'Configure the global proxy, TLS handshake timeout, and response header passthrough.',
    fields: fieldsFor(['proxy-url', 'tls-handshake-timeout-seconds', 'passthrough-headers']),
  },
  {
    key: 'models', group: 'foundation', v8Only: true,
    labelZH: '模型目录', labelEN: 'Model Catalog',
    descriptionZH: '为通用、Codex 与 Devin 分别指定可选的自定义模型目录。',
    descriptionEN: 'Set optional custom model catalog URLs for general, Codex, and Devin clients.',
    fields: fieldsFor(['models-catalog', 'models-codex-catalog', 'models-devin-catalog']),
  },
  {
    key: 'storage', group: 'foundation', v8Only: true,
    labelZH: 'KV 与响应压缩', labelEN: 'KV & Compression',
    descriptionZH: '管理本地 KV 持久化、同步模式、TTL 刷新和响应压缩。',
    descriptionEN: 'Manage local KV persistence, sync mode, TTL refresh, and response compression.',
    fields: fieldsFor(['kv-disabled', 'kv-path', 'kv-sync-mode', 'kv-sync-interval', 'kv-ttl-refresh-threshold', 'response-compression']),
  },
  {
    key: 'routing', group: 'requests',
    labelZH: '路由与会话', labelEN: 'Routing & Sessions',
    descriptionZH: '配置配额耗尽回退、路由策略、会话亲和和模型前缀。',
    descriptionEN: 'Configure quota fallback, routing strategy, session affinity, and model prefixes.',
    fields: fieldsFor(['quota-switch-project', 'quota-switch-preview', 'quota-antigravity', 'routing-strategy', 'routing-session-affinity', 'routing-session-ttl', 'force-model-prefix']),
  },
  {
    key: 'routing-v8', group: 'requests', v8Only: true,
    labelZH: '自动选模与冷却状态', labelEN: 'Auto Model & Cooldown State',
    descriptionZH: '配置全局自动选模、会话重新绑定、冷却状态持久化、冷却耗尽响应码和保活时机。',
    descriptionEN: 'Configure global auto model selection, session rebinding, cooldown persistence, cooldown exhaustion responses, and keepalive timing.',
    fields: fieldsFor(['auto-model-enabled', 'auto-model-candidates', 'session-subagents', 'session-rebind', 'routing-rebind-models', 'save-cooldown', 'cooldown-status-code', 'streaming-send-keepalive-before-ft']),
  },
  {
    key: 'retries', group: 'requests',
    labelZH: '重试与冷却', labelEN: 'Retries & Cooling',
    descriptionZH: '控制上游重试次数、重试凭证数量、瞬时错误冷却和凭证冷却开关。',
    descriptionEN: 'Control retry attempts, retry credential count, transient cooldown, and credential cooling.',
    fields: fieldsFor(['request-retry', 'max-retry-credentials', 'max-retry-interval', 'transient-cooldown', 'disable-cooling']),
  },
  {
    key: 'streaming', group: 'requests',
    labelZH: '流式保活', labelEN: 'Streaming Keepalive',
    descriptionZH: '配置流式/非流式保活间隔和流式启动重试。',
    descriptionEN: 'Configure streaming/non-stream keepalive intervals and streaming bootstrap retries.',
    fields: fieldsFor(['streaming-keepalive', 'streaming-bootstrap-retries', 'nonstream-keepalive']),
  },
  {
    key: 'credentials', group: 'requests', v8Only: true,
    labelZH: '凭证并发与在途限制', labelEN: 'Credential Concurrency',
    descriptionZH: '通过 YAML 配置凭证并发和在途请求策略。',
    descriptionEN: 'Configure credential concurrency and in-flight request policies as YAML.',
    fields: fieldsFor(['credential-concurrency', 'credential-in-flight']),
  },
  {
    key: 'multimedia', group: 'requests',
    labelZH: '图像生成', labelEN: 'Image Generation',
    descriptionZH: '选择是否禁用图像生成入口，并配置 GPT Image 2 基础模型。',
    descriptionEN: 'Choose whether image generation endpoints are disabled and set the GPT Image 2 base model.',
    fields: fieldsFor(['disable-image-generation', 'gpt-image-base-model']),
  },
  {
    key: 'payload-defaults', group: 'requests',
    labelZH: '请求体默认规则', labelEN: 'Payload Defaults',
    descriptionZH: '在请求发往上游前补充默认参数或原始 JSON 参数。',
    descriptionEN: 'Add default parameters or raw JSON values before requests reach upstream.',
    fields: fieldsFor(['payload-default', 'payload-default-raw']),
  },
  {
    key: 'payload-overrides', group: 'requests',
    labelZH: '请求体覆盖规则', labelEN: 'Payload Overrides',
    descriptionZH: '强制覆盖默认参数，或配置原始 JSON 覆盖规则。',
    descriptionEN: 'Force-override default parameters or configure raw JSON override rules.',
    fields: fieldsFor(['payload-override', 'payload-override-raw']),
  },
  {
    key: 'payload-filters', group: 'requests',
    labelZH: '请求体参数过滤', labelEN: 'Payload Filters',
    descriptionZH: '按模型或协议过滤不应发送给上游的请求参数。',
    descriptionEN: 'Filter request parameters that should not be sent upstream for matching models or protocols.',
    fields: fieldsFor(['payload-filter']),
  },
  {
    key: 'payload-v8', group: 'requests', v8Only: true,
    labelZH: '高级请求处理', labelEN: 'Advanced Request Processing',
    descriptionZH: '配置请求文本替换和推理强度策略（YAML）。',
    descriptionEN: 'Configure request text replacement and reasoning effort policies in YAML.',
    fields: fieldsFor(['payload-replace', 'reasoning-policy']),
  },
  {
    key: 'headers-claude', group: 'features',
    labelZH: 'Claude 请求头', labelEN: 'Claude Headers',
    descriptionZH: '覆盖发往 Claude 上游的客户端标识、版本和设备画像。',
    descriptionEN: 'Override client identity, versions, and device profile sent to Claude upstreams.',
    fields: fieldsFor(['claude-user-agent', 'claude-package-version', 'claude-runtime-version', 'claude-os', 'claude-arch', 'claude-timeout', 'claude-stabilize-profile']),
  },
  {
    key: 'claude-v8', group: 'features', v8Only: true,
    labelZH: 'Claude 上游策略', labelEN: 'Claude Upstream Policy',
    descriptionZH: '配置 Claude 时区、请求压缩、调用方提示与伪装缓存有效期。',
    descriptionEN: 'Configure Claude timezone, request compression, caller prompts, and cloak cache TTL.',
    fields: fieldsFor(['claude-timezone', 'claude-upstream-compression', 'claude-caller-reminder', 'claude-cloak-cache-ttl']),
  },
  {
    key: 'headers-codex', group: 'features',
    labelZH: 'Codex 请求头', labelEN: 'Codex Headers',
    descriptionZH: '覆盖 Codex 上游使用的 User-Agent 和 Beta Features。',
    descriptionEN: 'Override the User-Agent and beta feature headers sent to Codex upstreams.',
    fields: fieldsFor(['codex-user-agent', 'codex-beta-features']),
  },
  {
    key: 'codex-client-v8', group: 'features', v8Only: true,
    labelZH: 'Codex 客户端与出站', labelEN: 'Codex Client & Outbound',
    descriptionZH: '管理 Codex 身份适配、压缩交接、缓存亲和、上下文处理、视频读取、客户端识别和出站传输。',
    descriptionEN: 'Manage Codex identity adaptation, compaction handoff, cache affinity, context handling, video reads, client recognition, and outbound transport.',
    fields: fieldsFor([
      'codex-identity-confuse', 'multi-agent-v2', 'apply-patch', 'show-commentary', 'search-result-cache', 'codex-compaction', 'codex-video', 'codex-extra-user-agents',
      'codex-cache-affinity-strategy', 'codex-zcode-context-usage', 'codex-outbound-transport',
      'codex-outbound-websocket-threshold-bytes', 'codex-outbound-request-compression', 'codex-outbound-accept-encoding',
    ]),
  },
  {
    key: 'codex-retry-scope', group: 'features',
    labelZH: 'Codex 重试范围', labelEN: 'Codex Retry Scope',
    descriptionZH: '限定异常思考重试的处理方式、模型、思考等级、Token 与认证范围。',
    descriptionEN: 'Define the abnormal reasoning retry action and matching models, efforts, tokens, and auth kinds.',
    fields: fieldsFor(['codex-retry-action', 'codex-retry-enabled', 'codex-retry-models', 'codex-retry-efforts', 'codex-retry-tokens', 'codex-retry-auth-kinds', 'codex-retry-auth-ids']),
  },
  {
    key: 'codex-retry-delivery', group: 'features',
    labelZH: 'Codex 重试交付', labelEN: 'Codex Retry Delivery',
    descriptionZH: '配置流缓冲、最大重试次数、耗尽行为、结果交付与客户端用量汇总。',
    descriptionEN: 'Configure stream buffering, retry limits, exhausted behavior, result delivery, and client usage aggregation.',
    fields: fieldsFor(['codex-stream-buffer', 'codex-stream-buffer-max', 'codex-max-retries', 'codex-exhausted', 'codex-usage-aggregation', 'codex-delivery-policy', 'codex-fallback-policy']),
  },
  {
    key: 'codex-retry-hedging', group: 'features',
    labelZH: 'Codex 竞速重试', labelEN: 'Codex Hedged Retry',
    descriptionZH: '控制延迟并发请求、竞速模式和独立凭证要求。',
    descriptionEN: 'Control delayed concurrent attempts, hedging mode, and distinct credential requirements.',
    fields: fieldsFor(['codex-hedged-enabled', 'codex-hedged-mode', 'codex-hedge-delay', 'codex-hedge-distinct-auth']),
  },
  {
    key: 'upstream-v8', group: 'features', v8Only: true,
    labelZH: '其他上游策略', labelEN: 'Other Upstream Policies',
    descriptionZH: '配置 Codex 模型回退、限流连续性和 Meta 连接池（YAML）。',
    descriptionEN: 'Configure Codex model fallback, rate-limit continuity, and Meta connection pooling as YAML.',
    fields: fieldsFor(['codex-model-fallback', 'codex-continuity', 'meta-connection-pool']),
  },
  {
    key: 'compatibility', group: 'features',
    labelZH: '兼容入口与签名', labelEN: 'Compatibility & Signatures',
    descriptionZH: '控制 Gemini CLI 入口以及 Antigravity 签名缓存与绕过策略。',
    descriptionEN: 'Control the Gemini CLI endpoint and Antigravity signature cache/bypass behavior.',
    fields: fieldsFor(['gemini-cli-endpoint', 'antigravity-signature-cache', 'antigravity-signature-bypass']),
  },
  {
    key: 'sensitive-v8', group: 'features', v8Only: true,
    labelZH: '兼容性敏感词替换', labelEN: 'Sensitive Word Replacements',
    descriptionZH: '为 Antigravity 和 Devin 配置敏感词、字面替换表和正则替换规则。',
    descriptionEN: 'Configure sensitive words, literal replacements, and regex replacements for Antigravity and Devin.',
    fields: fieldsFor([
      'antigravity-sensitive-words', 'antigravity-sensitive-words-replace', 'antigravity-sensitive-patterns-replace',
      'devin-sensitive-words', 'devin-sensitive-words-replace', 'devin-sensitive-patterns-replace',
    ]),
  },
  {
    key: 'plugins', group: 'features',
    labelZH: '插件运行时', labelEN: 'Plugin Runtime',
    descriptionZH: '启用插件、设置预置插件目录、插件实例配置、插件源及认证规则。',
    descriptionEN: 'Enable plugins and configure the bundled plugin directory, plugin instances, sources, and auth rules.',
    fields: fieldsFor(['plugins-enabled', 'plugin-dir', 'plugin-configs', 'plugin-store-sources', 'plugin-store-auth']),
  },
]

export const cpaConfigFields = cpaConfigSections.flatMap(section => section.fields)
