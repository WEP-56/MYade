# myade · Agent 连接与管理落地文档

> 版本：v0.1（2026-12-10）
> 这是原始调研与规划；实际后端以 [02 · Agent 接入契约](02-agent-adapter-contract.md) 为准（统一宿主接口，而非强制统一 ACP；Windows 不强制依赖 npx）。
> 范围：**只覆盖连接与管理**（发现、安装、版本管理、进程与协议、能力协商、权限、事件归一化）。
> 不覆盖：视觉设计、画布、三栏布局 —— 这些后置。

---

## 0. 摘要（结论先行）

1. **接入统一走 ACP**。传输只有 stdio，framing 是 **JSONL（`\n` 分隔）**，不是 Content-Length。不为非第一方 agent 写任何分支或 vendor workaround。
2. **第一方 driver 只给三个**：codex、claude code、opencode。理由是这三个要吃到私有协议里的推理档位、权限模式与模型清单；其余全部走通用 ACP。
3. **安装与版本管理必须自建**。ACP Registry 只是一个静态 CDN JSON 清单，**没有官方安装器或安装协议**，客户端自己实现「下载 → 解压 → 校验 sha256 → 按 cmd/args/env 启动」。
4. **Windows 上 npx 是主路径**。`claude-acp`、`kiro` 的 binary 分布**没有任何 `windows-*` 目标**；`claude-agent-acp.exe` 未做 Authenticode 签名，会被 Windows Application Control 拦截。Node 依赖必须早决策。
5. **模型切换没有专用方法**。ACP **不存在 `session/set_model`**，模型走 `configOptions` + `session/set_config_option`；`session/set_mode` 虽在 v1 存在但官方标注将被移除，v2 已删。
6. **扩展能力走 MCP 注入**。`session/new.mcpServers` 是协议级注入点，**所有 agent 必须支持 stdio**；http/sse 取决于 `agentCapabilities.mcpCapabilities`。
7. **存储必须纯 Go**。mygo 是 "Pure Go, no cgo"，SQLite 只能用 `modernc.org/sqlite`（或 bbolt / JSON 文件）。

---

## 1. 目标与非目标

### 目标

- 发现本机已安装的 agent，识别版本与登录状态
- 从 ACP Registry 安装 agent，管理多版本（安装 / 固定 / 更新 / 回滚 / 清理）
- 以统一方式建立连接、创建会话、发送 prompt、接收事件
- 把不同 agent 的输出归一化成一套事件模型
- 诚实声明能力，缺失即降级，不伪造
- 权限请求可展示、可拒绝，原样透传 agent 的原生选项

### 非目标（本阶段不做）

- 画布、设计工具、MCP 工具的具体内容（只保证注入通道可用）
- 远程访问、多端同步、手机端
- Git worktree / checkpoint / PR 流程
- 跨 agent 的会话交接（portable handoff）

---

## 2. 事实基线

### 2.1 ACP 协议

来源：https://agentclientprotocol.com 、https://github.com/agentclientprotocol/agent-client-protocol （`schema/v1/schema.json`、`schema/v1/meta.json`、`schema/v2/schema.json`）

| 项 | 事实 |
|---|---|
| 传输 | **只有 stdio** 是正式定义的。Streamable HTTP / WebSocket 仍是 RFD，未进规范 |
| Framing | **JSONL**：`\n` 分隔，单条消息内 MUST NOT 含换行。agent 的 stdout 只能有 ACP 消息，stderr 可写日志 |
| 协议版本 | `protocolVersion` 是**单个整数**（uint16），当前稳定版 = **1**；v2 处于 **Preview** |
| 协商 | Client 发自己支持的最新版；Agent 支持则 MUST 原样返回，否则 MUST 返回它支持的最新版；Client 不支持 SHOULD 断开。v2 定义 `-32022 Unsupported protocol version`（带 `requested` / `supported`） |
| v2 额外约束 | request id MUST 是 string 或 integer（不能 null）；**不使用 JSON-RPC batch** |
| 能力缺省 | 「所有未在 `initialize` 请求中给出的能力一律视为 **UNSUPPORTED**」 |
| 错误码 | `initialize` 之前发任何请求 → `-32600`；未知 session → `-32002` + `data.sessionId` |
| 消息上限 | TS SDK 默认单条 32 MiB（`DEFAULT_MAX_MESSAGE_BYTES`），`LineBuffer` 容忍 CRLF |

**方法清单（v1）**

| 方向 | 类型 | 方法 |
|---|---|---|
| Client → Agent | 请求 | `initialize`、`authenticate`、`session/new`、`session/load`、`session/resume`、`session/prompt`、`session/set_mode`、`session/set_config_option`、`session/set_title`、`session/list`、`session/delete`、`session/close`、`logout`、`auth/status` |
| Client → Agent | 通知 | `session/cancel` |
| Agent → Client | 请求 | `session/request_permission`、`fs/read_text_file`、`fs/write_text_file`、`terminal/create`、`terminal/output`、`terminal/release`、`terminal/wait_for_exit`、`terminal/kill`、`elicitation/create` |
| Agent → Client | 通知 | `session/update`、`elicitation/complete`、`auth/status_update` |
| 协议级 | 通知 | `$/cancel_request`（params `{requestId}`） |

**v2 差异（必须做双版本兼容）**

- `fs/*` 与 `terminal/*` **全部移除**（agent 自管文件与终端）
- `authenticate` → `auth/login`；`logout` → `auth/logout`
- `session/load` 移除，改用 `session/resume` + `replayFrom`
- `session/set_mode` 移除（走 `session/set_config_option`）
- 新增 `tool_call/cancel`、`terminal/cancel`

**initialize**

- 请求 params：`protocolVersion`（required）、`clientCapabilities`、`clientInfo`、`_meta`
- 响应 result：`protocolVersion`（required）、`agentCapabilities`、`authMethods`、`agentInfo`、`_meta`
- `clientCapabilities`：`fs{readTextFile, writeTextFile}`、`terminal`(bool)、`session{compaction, configOptions, notices, …}`、`subagents`、`plan`、`auth{terminal}`、`elicitation{form, url}`
- `agentCapabilities`：`loadSession`、`promptCapabilities{image, audio, embeddedContext}`、`mcpCapabilities{http, sse}`、`sessionCapabilities{list, delete, additionalDirectories, systemPrompt, title, resume, close}`、`auth`
- `authMethods[]`：`type: "terminal"`（需 client 广告 `auth.terminal: true`）或缺省 `"agent"`（走 `authenticate`）

**session/new**

- params：`cwd`（required，**必须绝对路径**）、`mcpServers`（required 数组）、`additionalDirectories`、`systemPrompt`、`_meta`
- result：`sessionId`（required）、`modes`、`configOptions`

**session/update** —— 19 个变体：
`user_message_chunk`、`agent_message_chunk`、`agent_thought_chunk`、`tool_call`、`tool_call_update`、`plan`、`plan_update`、`plan_removed`、`available_commands_update`、`current_mode_update`、`config_option_update`、`session_info_update`、`usage_update`、`notice`、`compaction_update`、`compaction_summary_chunk`、`subagent_update`、`session_message`、`session_message_chunk`

**ToolCall**

- 必填：`toolCallId`、`title`；可选：`name`、`kind`、`status`、`content`、`locations`、`rawInput`、`rawOutput`
- `ToolCallUpdate`：**只有 `toolCallId` 必填**，其余是 patch
- `ToolKind`：`read|edit|delete|move|search|execute|think|fetch|switch_mode|other`
- `ToolCallStatus`：`pending|in_progress|completed|failed`（v2 增 `cancelled` / `paused`）
- `ToolCallContent.type`：`content|diff|terminal|session`
- `ToolCallLocation{path, line}`，行号 1-based

**权限**

- `session/request_permission` params（全部 required）：`sessionId`、`toolCall`（**类型是 `ToolCallUpdate`，不是完整 ToolCall**）、`options`
- `PermissionOption`：`optionId`、`name`、`kind`（均 required）；kind ∈ `allow_once|allow_always|reject_once|reject_always`
- 响应：`{"outcome":{"outcome":"selected","optionId":"..."}}` 或 `{"outcome":{"outcome":"cancelled"}}`
- 「Agent 拥有记忆决策的所有权，`kind` 只是 UI 提示」
- 发 `session/cancel` 后，**必须**对所有挂起的 `session/request_permission` 回 `cancelled`

**模式与模型**

- `modes`（v1 遗留）：`{currentModeId, availableModes:[{id,name,description}]}`，用 `session/set_mode {sessionId, modeId}` 切换，agent 可推 `current_mode_update`
- **不存在 `session/set_model`**（v1/v2 schema 中均无）
- `session/set_config_option` params：`sessionId`、`configId` + `{type:"boolean", value:bool}` 或 `{value:"<valueId>"}`
- `SessionConfigOption`：`id`、`name` 必填；`description`、`category`、`type: select|boolean`、`currentValue`、`options`
- `category` 枚举：`mode|model|model_config|speed|thought_level|<任意字符串>`
- boolean 选项需 client 广告 `session.configOptions.boolean: {}`
- 官方明确：configOptions 优先，modes「will be removed in a future version」

**MCP 注入**

`session/new.mcpServers`（以及 `session/load` / `session/resume`）元素 `McpServer`：

| type | 字段 | 条件 |
|---|---|---|
| stdio（缺省，无 `type` 字段） | `name`、`command`（绝对路径）、`args`（**required 数组**）、`env`（**required `EnvVariable[]`**） | 所有 agent MUST 支持 |
| `http` | `name`、`url`、`headers` | 需 `agentCapabilities.mcpCapabilities.http` |
| `sse` | 同上 | 需 `mcpCapabilities.sse` |

### 2.2 ACP Registry

来源：https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json 、https://github.com/agentclientprotocol/registry （`FORMAT.md`、`registry/agent.schema.json`）

- **机制**：静态 CDN JSON 清单，无官方安装 CLI 或协议。顶层 `{version, agents[], extensions[]}`，另有 JetBrains 专用变体（`registry-for-jetbrains.json` / `-preview.json` / `-air.json`）
- **条目必填**：`id`（`^[a-z][a-z0-9-]*$`）、`name`、`version`（严格 semver）、`description`、`distribution`；`license_url` 也必填（仅 `dimcode` 豁免）
- **条目可选**：`repository`、`website`、`authors[]`、`license`、`icon`
- **`distribution`**（至少一种）：

| 类型 | 字段 |
|---|---|
| `binary` | 按平台键 `darwin-aarch64` / `darwin-x86_64` / `linux-aarch64` / `linux-aarch64-musl` / `linux-x86_64` / `linux-x86_64-musl` / `windows-aarch64` / `windows-x86_64`；每项 `{archive(required), cmd(required), sha256(可选, 64 hex), args[], env{}}` |
| `npx` | `{package(required, 必须钉死版本, @latest 会被 CI 拒绝), args[], env{}}` |
| `uvx` | 同上 |

- **归档格式**：`.zip` / `.tar.gz` / `.tgz` / `.tar.bz2` / `.tbz2` / 裸二进制。**不支持** `.dmg` `.pkg` `.deb` `.rpm` `.msi` `.appimage`
- **`preview` 块**只用于生成 jetbrains-preview，从 `registry.json` 中剥离
- **更新频率**：registry 仓库 cron **每小时**自动更新并提交 main
- **实测条目**（2026-12 快照）：

| id | version | distribution |
|---|---|---|
| `codex-acp` | 2.13.0 | npx `@agentclientprotocol/codex-acp@2.13.0` |
| `claude-acp` | 0.116.0 | binary（**仅 darwin/linux**）+ npx |
| `opencode` | 2.5.0 | binary（**含 windows**），args `["acp"]` |
| `pi-acp` | 0.0.36 | npx |
| `gemini` | 0.73.0 | npx `--acp` |

### 2.3 T3 Code 的做法（借鉴对象）

来源：`pingdotgg/t3code` 的 `docs/internals/03_providers.md`、`docs/user/providers-acp.md`、`docs/user/install.md`

- **三层**：driver（集成种类）→ provider instance（配置/凭据/生命周期）→ adapter（协议翻译）
- 「Orchestration and clients read declared capabilities, never provider names」
- 「Route by provider instance, not driver kind」—— 会话状态、目录、凭据属于 instance，同一 driver 的两个账号不共享可变状态；**剥离 instance 未配置的环境凭据**
- 非第一方 agent **严格按 ACP spec**，共享 ACP adapter 里不加 agent-id 判断、vendor 扩展或 driver 专用 workaround；「现有例外不构成先例」
- 专用 ACP flavor 只保留给第一方 driver；native adapter 只用于非 ACP 协议
- Registry agent 装到 `<t3-home>/tools/<agent-id>/<version>/`，**提供 sha256 时校验**；后台检查更新，下次 provider refresh 时安装；**Executable override** 可用本机二进制
- 本地 ACP 命令：可执行路径 + **逐行字面参数（不做 shell 展开）** + 显示名
- **健康检查必须被动**：后台状态与模型探测不得开启会话（会启 MCP server、跑 hook、触发登录流程）
- **更新只走可证明归属的安装器**（从解析出的可执行路径证明归属）；模糊 / 固定 / 只读安装（如 Nix）只能手动
- **不伪造权限模式**：只暴露 provider 原生强制的模式；未提供的模式回落 Supervised；原生审批与问题选项 ID 原样透传；每个请求都必须可拒绝
- 已知陷阱：Lazy config advertisement（选项在会话打开后才广告）、`"Default"` 是哨兵不是 model id、Early Stop（provider 注册 prompt 前取消会被忽略或搁置会话）、Terminal settlement（每条终止路径都要结清打开的 tool call / subagent / 挂起请求）、usage limit 要分类为 `usage_limit`、符号链接工作区
- 测试要求：用真实 provider 录制的 **replay fixture** 回放，不用手写协议帧

---

## 3. 总体架构

```
┌──────────────────────────────────────────────────────────┐
│  原生 UI（mygo ui 包）  —— 后续设计任务                     │
│  项目树 / 会话 / 审批卡 / 右栏面板                           │
└───────────────▲──────────────────────────┬───────────────┘
                │ 信号 + c.Post            │ 命令
┌───────────────┴──────────────────────────▼───────────────┐
│  orchestration（编排层）                                    │
│  只读 capabilities，从不读 provider 名                      │
├──────────────────────────────────────────────────────────┤
│  session / turn / event 归一化（TurnItem union）            │
├──────────────────────────────────────────────────────────┤
│  adapter 边界                                              │
│  ┌──────────────┐ ┌──────────────┐ ┌───────────────────┐  │
│  │ 通用 ACP      │ │ 第一方 driver │ │ 本地 ACP 命令      │  │
│  │ adapter      │ │ codex/claude │ │ （用户自填）        │  │
│  │ （严格 spec） │ │ /opencode    │ │                   │  │
│  └──────────────┘ └──────────────┘ └───────────────────┘  │
├──────────────────────────────────────────────────────────┤
│  registry / installer / version store                      │
│  发现 · 安装 · 校验 · 多版本 · 更新 · 清理                    │
├──────────────────────────────────────────────────────────┤
│  process host（子进程管理，Windows 专项）                     │
└──────────────────────────────────────────────────────────┘
```

### 目录结构（建议）

```
myade/
  cmd/myade/            main.go
  internal/
    agent/              身份模型：driver / instance / adapter 接口
    acp/                通用 ACP adapter（严格 spec，零 agent 分支）
    drivers/
      codex/            第一方：codex app-server
      claude/           第一方：claude（stream-json 或 claude-agent-acp）
      opencode/         第一方：opencode
    registry/           Registry 清单拉取、缓存、解析
    installer/          binary / npx / uvx 三种安装器
    versions/           版本存储、pin、回滚、清理
    proc/               子进程宿主（Windows 专项）
    session/            会话与 turn 状态机
    events/             统一事件模型（TurnItem）
    store/              持久化（纯 Go SQLite）
    mcp/                MCP server 注入（画布等扩展的入口）
  ui/                   mygo 原生 UI（后置）
  docs/
```

---

## 4. 身份模型

沿用 T3 的三层，但**收窄**：

| 层 | 含义 | myade 的规则 |
|---|---|---|
| **driver** | 集成种类 | 通用 ACP + 三个第一方（codex / claude / opencode）。新增 driver 需要显式决策 |
| **instance** | 一份具体配置：可执行路径、参数、环境变量、账号 | 会话状态、模型目录、凭据**属于 instance**；同一 driver 的两个 instance 不共享可变状态；剥离 instance 未配置的环境凭据 |
| **adapter** | 协议翻译 | 通用 ACP adapter 里**禁止**按 agent-id 分支 |

**App ID 是主键，provider ID 是引用。** 不要在全局匹配原生 provider ID；不要让子 provider 的 turn 完成事件关闭父 run。

---

## 5. Agent 来源与生命周期

### 5.1 三类来源

| 来源 | 发现方式 | 版本来源 | 启动方式 |
|---|---|---|---|
| **A. 本机已装 CLI**（codex / claude / opencode / pi …） | `exec.LookPath` 探测二进制 | `<cli> --version` | 第一方 driver 或其 ACP 包装 |
| **B. ACP Registry** | 拉 CDN 清单 | registry 条目的 `version` | 按 `distribution` 安装后启动 |
| **C. 本地 ACP 命令**（用户自填） | 用户输入 | 无（视为不透明） | 直接 spawn，不做 shell 展开 |

### 5.2 生命周期

```
未发现 ──探测──▶ 已发现 ──安装──▶ 已安装(多版本) ──选中──▶ 活跃
   ▲                │                    │                  │
   └────────────────┴────── 卸载/清理 ◀───┴──── 停止 ◀──────┘
```

**探测（必须被动）**：

- 只做 `LookPath` + `--version` + 必要时 spawn 进程跑 `initialize` + `auth/status`
- **绝不**调 `session/new`（会启 MCP server、跑 hook、触发登录流程）
- 每个 provider 有独立探测超时（参考 T3 的 `T3CODE_*_PROBE_TIMEOUT_MS`）
- 探测结果缓存，带 TTL（monocode 用 30s）

### 5.3 安装（三种 distribution）

**binary**

1. 取 `distribution.binary["windows-x86_64"]`（或 `windows-aarch64`）
2. 下载 `archive` 到临时目录
3. `sha256` 存在则**必须**校验，不匹配即中止并保留现场
4. 解压（支持 `.zip` / `.tar.gz` / `.tgz` / `.tar.bz2` / `.tbz2` / 裸二进制）
5. 落到 `<data>/agents/<agent-id>/<version>/`
6. 记录 `cmd`（相对路径）、`args`、`env`

**npx / uvx**

registry 只给 `package`（必须钉死版本）+ `args` + `env`，**不给 cmd**。两条路：

- **B1（推荐）物化安装**：`npm install --prefix <data>/agents/<id>/<version>/ <package>`，之后直接执行该目录下的 bin。离线可用、版本确定、可校验
- **B2 运行时解析**：`npx --yes <package> <args...>`。零安装，但依赖 npx 缓存、首次启动慢、离线不可用

**待验证**：`npx` / `uvx` 在 Windows 上是 `.cmd` shim，Go 直接 `exec` 会失败，需要显式 `npx.cmd` 或经 shell。ACP 官方文档与 issue 中**未查到明确说明**，需要在 M0 实测。

### 5.4 版本管理

| 能力 | 设计 |
|---|---|
| 多版本共存 | `<data>/agents/<id>/<version>/` 平铺，不覆盖 |
| 当前版本 | instance 记录 `selectedVersion`；可在会话中途切换（下次 spawn 生效） |
| 固定（pin） | instance 级 `pinnedVersion`，更新时跳过 |
| 更新 | 后台拉 registry 比对 semver；有更新时**下次 provider refresh** 安装，不打断运行中的会话 |
| 回滚 | 保留最近 N 个版本（N 默认 2），一键切回上一版 |
| 清理 | 卸载不再被任何 instance 引用的版本；正在运行的不删 |
| Executable override | instance 可指定本机二进制路径，完全绕过 registry 安装 |
| 归属与自动更新 | 只对**可证明归属**的安装启用自动更新（从解析出的可执行路径证明）；模糊 / 固定 / 只读安装（如 Nix、Chocolatey、固定版本的 mise）只能手动 |
| 更新通道 | 支持包管理器（npm / pnpm / Yarn / Bun / Volta）与 CLI 自带 updater；其余手动 |

### 5.5 信任与安全

- Registry agent 是**第三方代码**，安装前展示来源、仓库、许可证
- `sha256` 缺失时明确提示「未校验」
- **Windows 未签名 exe**：Application Control 可能拦截（`claude-agent-acp.exe` 就是这种情况）。策略：检测到拦截时自动回退到 npx 分布
- 凭据**留在 agent 自己的 store 里**，myade 不读取、不复制；改变共享登录会让该 agent 运行中的线程停止（保留历史）
- 附件永远不拷进项目工作区（不绕过 provider 的沙箱与审批规则）

---

## 6. 连接层实现要点

### 6.1 传输与 framing

- **JSONL**，`\n` 分隔。Go 侧用 `json.Encoder` 但**必须关闭缩进**，并保证单条消息内无换行
- 读取侧要容忍 `\r\n`（Windows 下 agent 可能吐 CRLF）
- 单条消息上限设 32 MiB（与 TS SDK 对齐），超限按协议错误处理
- **stdout 只能有 ACP 消息**；stderr 单独管道，只当日志。spawn npx/uvx 时若经 shell 或 `.cmd` shim，banner/日志极易污染 stdout
- request id 用 string 或 integer，**不要用 null**；不使用 JSON-RPC batch

### 6.2 握手

```
spawn → initialize{protocolVersion, clientCapabilities, clientInfo}
      ← {protocolVersion, agentCapabilities, authMethods, agentInfo}
```

- Client 发自己支持的最新版；agent 返回它支持的版本；不支持则断开（v2 有 `-32022`）
- **能力必须显式声明**，缺省 = 不支持：
  - 不广告 `fs.readTextFile` / `fs.writeTextFile` / `terminal`，agent 就不会调用
  - 不广告 `session.configOptions.boolean`，agent 就不会给 boolean 选项
  - 不广告 `auth.terminal`，agent 就不会用终端登录
- v1 / v2 双支持：优先协商 v2 Preview，失败回落 v1（v2 移除了 `fs/*`、`terminal/*`、`session/set_mode`、`session/load`，adapter 必须两套都能跑）

### 6.3 会话

- `session/new`：`cwd` **必须绝对路径**；`mcpServers` **必须给数组**（空也要 `[]`）；`args` 与 `env` 是 required 数组，漏了会 `-32602`
- `session/prompt` 之后仍要继续接收 `session/update`，直到 prompt 响应返回 `stopReason`
- `session/cancel` 是通知：发出后必须对所有挂起的 `session/request_permission` 回 `cancelled`，最终 `stopReason` 应为 `cancelled`（不是 error）
- 会话恢复：v1 用 `session/load`（需 `agentCapabilities.loadSession`），v2 用 `session/resume` + `replayFrom`

### 6.4 模型与模式

- **模型走 `configOptions`**：`session/set_config_option {sessionId, configId, value}`。**不要实现 `session/set_model`**（协议里不存在）
- `session/set_mode` 为了兼容老 agent 仍要实现，但新代码优先用 `configOptions` 里 `category: "mode"` 的选项
- **Lazy config advertisement**：选项常在会话打开或模型运行后才广告。要等广告完成再应用设置；agent 没提供的选项**跳过**，不要报错
- **`"Default"` 是哨兵，不是 model id**：绝不能发给 provider，应清除或重置会话的模型选择

### 6.5 权限

- 请求 params 的 `toolCall` 类型是 **`ToolCallUpdate`**（只有 `toolCallId` 必填），不是完整 `ToolCall`
- 选项 `optionId` **原样透传**，不映射成自己的枚举；`kind` 只是 UI 提示，记忆决策的所有权在 agent
- 每个请求都必须可拒绝（至少提供 `reject_once` 语义）
- agent 挂起审批时用户输入 = 带反馈的拒绝
- 不伪造权限模式：只暴露 provider 原生强制的模式；未提供的模式回落 Supervised

### 6.6 fs / terminal（仅 v1）

- v1 下 client 要实现 `fs/read_text_file`、`fs/write_text_file`、`terminal/*`
- v2 下这些方法**已移除**，由 agent 自管。adapter 必须按协商结果决定是否注册这些 handler
- 路径用 agent 机器的原生语法；`git_patch` 的路径必须与 `changes` 条目完全一致（registry issue #2650：Windows 上 `$ROOT/` 配方会产出 `C:\repo/src/a.rs` 这种混合分隔符）

### 6.7 MCP 注入（扩展入口）

- 每个会话在 `session/new.mcpServers` 里注入 myade 自带的 MCP server（stdio），画布等扩展能力都挂在这里
- http / sse 形式取决于 `agentCapabilities.mcpCapabilities`，没有就退回 stdio
- 注入的 server 不可达时，turn 仍要能继续跑（不能因为扩展挂了就卡住主流程）

---

## 7. 统一事件模型

所有 agent 的输出收敛成一个 `TurnItem` union，前端只认归一化后的事件。

**建议的 TurnItem 种类**（对齐 ACP 的 `session/update` 变体 + T3 的模型）：

```
user_message | assistant_message | reasoning | tool_call | plan | todo_list
| file_change | command_execution | approval_request | question
| notice | usage | compaction | subagent | error | checkpoint
```

**归一化规则**

- `agent_message_chunk` / `agent_thought_chunk` → 流式 delta，只推给正在看该行的客户端；**不持久化 delta**
- `tool_call` + `tool_call_update` → 按 `toolCallId` 合并成一条，update 是 patch
- `tool_call.content.type` → `diff` 归到 `file_change`，`terminal` 归到 `command_execution`，`content` 归到 `tool_call` 正文
- `plan` / `plan_update` / `plan_removed` → `plan`（同一份可覆盖）
- `available_commands_update` → 更新 composer 的 `/` 与 `$` 菜单
- `current_mode_update` / `config_option_update` → 更新会话设置状态
- `usage_update` → `usage`；配额/限流错误分类为 `usage_limit`（带 reset 时间），不要当通用失败

**终止结算（Terminal settlement）**：完成、Stop、provider 报错、进程退出 —— 每条终止路径都要结清打开的 tool call、subagent 与挂起请求。

**Early Stop**：在 provider 注册 prompt 之前取消会被忽略或搁置会话。取消要 gate 在 provider 的 turn-started 信号上。

**Work outliving a turn**：后台任务、subagent、provider 发起的续跑可能在 turn 结算后才上报。按 subagent 路由更新（不是按当前 run），必要时请求续跑，并报告挂起的后台工作，避免空闲清理杀掉会话。

---

## 8. 能力矩阵与降级

**原则**：只声明 provider 真正支持的；能力开着却在运行时失败 = bug。

| 能力 | 探测来源 | 缺失时 |
|---|---|---|
| 流式输出 | 实践中所有 agent | 退化为整段返回 |
| 工具调用 | `session/update` 是否出现 `tool_call` | 只显示文本 |
| 审批 | 是否收到 `session/request_permission` | 无审批 UI（agent 自批） |
| 模式（modes） | `session/new` 的 `modes` | 不显示模式选择器 |
| 配置项 | `session/new` 的 `configOptions` | 不显示对应控件 |
| 模型选择 | `configOptions` 中 `category: "model"` | 不显示模型选择器 |
| 会话恢复 | `agentCapabilities.loadSession` / `sessionCapabilities.resume` | 每次开新会话 |
| 会话列表 | `sessionCapabilities.list` | 不显示原生会话导入 |
| 图片/音频 | `promptCapabilities.image` / `audio` | 禁用对应附件 |
| MCP http/sse | `mcpCapabilities.http` / `sse` | 退回 stdio |
| 计划卡片 | 是否产生 `plan` | 不显示 plan 模式 |
| fork / rollback / steering / subagent | 各自能力位 | 关闭对应编排特性 |

**降级而不是特殊处理**：上游 ACP agent 偏离或缺少规范的一部分时，让编排层通过 capabilities 降级，**不要**在共享 ACP adapter 里为它加分支。

---

## 9. 权限模式

沿用业界事实标准的四档（与 T3、monocode 一致）：

```
supervised  <  auto-accept-edits  <  auto  <  full-access
```

- per-thread 设置，有 `maxRuntimeMode` 上限
- **不伪造**：只暴露 provider 原生强制的模式；未提供的存储模式回落 `supervised`
- 映射到 ACP：不是设置 agent 的 mode，而是**myade 侧按模式自动应答 `session/request_permission`**
  - `supervised`：全部展示审批卡
  - `auto-accept-edits`：工作区内的编辑自动批准，其余询问
  - `auto` / `full-access`：自动批准
- 文件读取与搜索不等待审批
- 高危动作（pre-push 之类的 hook）即使在 `full-access` 下也逐次询问，且不提供 always allow

---

## 10. 存储

**约束**：mygo 是 Pure Go / no cgo → **不能用 cgo 版 SQLite**。

| 方案 | 说明 |
|---|---|
| `modernc.org/sqlite` | 纯 Go SQLite，功能完整，推荐 |
| `go.etcd.io/bbolt` | 纯 Go KV，简单但无 SQL |
| JSON 文件 | 只适合配置，不适合 transcript |

**建议表**（对齐 monocode 的做法）：

```sql
agents(id, source, name, homepage, created_at)
agent_versions(agent_id, version, distribution, install_path, sha256, installed_at)
instances(id, driver, agent_id, selected_version, pinned_version,
          executable_override, args_json, env_json, created_at)
sessions(id, project_id, instance_id, cwd, title, provider_session_id,
         runtime_mode, blocks_json, created_at, updated_at)
```

- transcript 以 `blocks_json` 整体存 JSON（`Block.role` ∈ user / assistant / image / reasoning / tool / approval / tasks / plan / system / handoff）
- 大工具输出延迟加载（`detailOmitted` + `loadToolDetail`）
- 数据放 `mygo.App.Path(mygo.PathUserData)` 下；缓存放 `PathCache`

---

## 11. Windows 专项清单

| 项 | 做法 |
|---|---|
| spawn 不弹窗 | `syscall.SysProcAttr{CreationFlags: CREATE_NO_WINDOW}`（T3 issue #51199：ACP 初始化会弹 Windows Terminal 抢焦点） |
| `.cmd` shim | npx / uvx 在 Windows 是 `.cmd`，直接 `exec` 失败。需要显式 `npx.cmd` 或经 shell —— **M0 实测** |
| 参数不做 shell 展开 | 本地 ACP 命令的 args 逐行字面传递（T3 的规则），避免注入与引号问题 |
| stdout / stderr 严格分离 | 经 shell 或 shim 时 banner 极易污染 JSONL |
| 编码 | 强制 UTF-8；读取侧容忍 CRLF |
| 路径 | `cwd` 必须绝对路径；统一 canonicalize；**测试符号链接路径**（provider 比较 canonical path，cwd 处理不一致会炸） |
| 未签名 exe | Application Control 拦截时自动回退 npx 分布 |
| 归档格式 | Windows 用 ZIP；ZIP 在 macOS/Linux 会丢符号链接（registry issue #471），跨平台注意 |
| ARM64 | 显式判断 `windows-aarch64`，不要选错 runtime |
| 沙箱 | T3 在 Windows 上 Cursor SDK 无文件系统沙箱，导致 Auto / Supervised 无隔离、Auto-accept edits 无法启动。**myade 必须诚实**：provider 没有沙箱就不要声称有 |
| 辅助功能 | WebView2 把页面的 a11y 元素放在自己的窗口里，不嵌套在原生 UI 树内（若用 webview） |

---

## 12. Go 接口草案

```go
// 身份
type DriverID string

type Instance struct {
    ID              string
    Driver          DriverID
    AgentID         string      // registry id 或本地名
    SelectedVersion string
    PinnedVersion   string
    ExecOverride    string      // 本机二进制路径，绕过 registry
    Args            []string
    Env             []EnvVar
}

// 能力：编排层只读这个
type Capabilities struct {
    Streaming      bool
    ToolCalls      bool
    Approvals      bool
    Modes          bool
    ConfigOptions  bool
    ModelSelection bool
    LoadSession    bool
    ResumeSession  bool
    ListSessions   bool
    ImagePrompt    bool
    AudioPrompt    bool
    MCPHTTP        bool
    MCPSSE         bool
    Plan           bool
    Subagents      bool
}

type Adapter interface {
    Start(ctx context.Context) error
    Stop() error
    Caps() Capabilities

    NewSession(ctx context.Context, req SessionRequest) (Session, error)
    LoadSession(ctx context.Context, id string) (Session, error)
    ListSessions(ctx context.Context) ([]SessionInfo, error)
}

type SessionRequest struct {
    CWD                  string   // 绝对路径
    MCPServers           []MCPServer
    AdditionalDirectories []string
    SystemPrompt         string
}

type Session interface {
    ID() string
    Prompt(ctx context.Context, blocks []ContentBlock) error
    Cancel() error
    SetConfigOption(configID string, value ConfigValue) error
    SetMode(modeID string) error   // v1 兼容
    Close() error

    Events() <-chan TurnItem     // 归一化后的事件流
    Approve(reqID string, optionID string) error
    Deny(reqID string, reason string) error
}

// Registry 与安装
type Registry struct{ Version string; Agents []RegistryAgent }

type RegistryAgent struct {
    ID, Name, Version, Description string
    License, LicenseURL, Repository, Website string
    Distribution Distribution
}

type Distribution struct {
    Binary map[string]BinaryTarget  // key: windows-x86_64 等
    NPX    *PackageTarget
    UVX    *PackageTarget
}

type BinaryTarget struct {
    Archive string
    Cmd     string
    SHA256  string
    Args    []string
    Env     map[string]string
}

type PackageTarget struct {
    Package string
    Args    []string
    Env     map[string]string
}

type Installer interface {
    Install(ctx context.Context, a RegistryAgent, version string) error
    Uninstall(agentID, version string) error
    Verify(agentID, version string) (ok bool, err error)
}
```

---

## 13. 里程碑

| 阶段 | 目标 | 验收 |
|---|---|---|
| **M0** | 通用 ACP adapter + 一个 agent 跑通最小闭环 | 用 `opencode`（registry 有 windows 二进制）完成：spawn → initialize → session/new → prompt → 收到 `tool_call` → 审批一次 → turn 结束 |
| **M1** | Registry 拉取 + 安装 + 版本管理 | 能装 binary 与 npx 两种分布；sha256 校验；多版本共存；pin；回滚；清理 |
| **M2** | 统一事件模型 + 权限四档 + 能力降级 | 换第二个 agent 时前端零改动；缺失能力时优雅降级 |
| **M3** | 第一方 driver：codex、claude code、opencode | 吃到私有协议里的推理档位、模型清单、权限模式 |
| **M4** | MCP 注入通道 | 自带 MCP server 注入每个会话；server 不可达时 turn 仍能跑 |
| **M5** | 多 instance、健康检查、更新、清理 | 同 driver 双账号互不干扰；被动探测不启会话；后台更新不打断运行中的会话 |

**M0 的实测项**（会决定后续设计）：

1. `npx` / `uvx` 在 Windows 上怎么 spawn（`.cmd` shim）
2. v2 Preview 的协商与回落行为
3. WebView2 / 进程 stdout 污染的实际风险
4. 未签名 exe 被 Application Control 拦截时的表现

---

## 14. 未决问题

1. **Node 依赖**：Windows 上多数 registry agent 只有 npx 路径。是要求用户装 Node、随应用打包 Node runtime，还是优先走 binary 分布？
2. **npx 物化 vs 运行时解析**：B1（离线可用、版本确定）还是 B2（零安装）？建议 B1，但要实测安装耗时。
3. **第一方 driver 的边界**：codex 走 `codex app-server`（JSON-RPC）还是直接用 registry 的 `codex-acp`？前者能吃到更多私有能力，后者少维护一套。
4. **v2 Preview 何时转正**：现在就要双版本兼容，还是先只做 v1？
5. **会话交接（portable handoff）**：本阶段不做，但事件模型要预留。
6. **事件日志有界 vs 可重建**：T3 的有界事件日志导致 projection 不可重建，删除/清理逻辑变危险。若做多端同步，「缺失 ≠ 已删除」必须是硬约束。
