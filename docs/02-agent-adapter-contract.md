# MYade Agent 接入契约（Adapter → 宿主 → 前端）

状态：桌面第一阶段真实桥接，2026-12-12。本文是现行接口和接入指南；[01：连接与管理](01-agent-connect-and-manage.md) 保留早期调研与远期计划。两者有冲突时，以本文与代码为准。MyGo 桌面通过宿主接入本机 Agent；聊天 composer 与 provider handoff 的边界见 [03：聊天输入框与 Provider 切换](03-composer-and-provider-switch.md)。

## 1. 架构决策

**统一 MYade 的调用与事件，而不是统一各家的线协议。** Codex 使用本机 `codex app-server`；Claude Code 使用内嵌 TypeScript 桥、官方 `@anthropic-ai/claude-agent-sdk` 和本机 Claude CLI。MYade 不实现模型、账号登录、Agent 工具执行或厂商沙箱。这里的“插件”是**编译期 Go 扩展点**：一份 adapter 自带注册信息，随应用编译；不是动态库、热插拔 SDK，也不是给第三方进程新增一套 MYade 协议。ACP 是可用的一种 adapter 后端，MCP 用来提供工具，两者都不取代 MYade 的宿主契约。

```text
MyGo 前端
  │ MYade 会话 ID + 用户选项；只消费归一化事件
  ▼
internal/agenthost     发现入口、会话绑定、回合/审批路由、取消、关闭
  │ Driver / Session
  ▼
internal/agent         codex.go / claude.go / pi.go / opencode.go / antigravity.go 及各自事件处理
  │ 各自的 RPC、审批 ID、协议适配、MCP 配置映射
  ▼
共用 Windows launcher，按协议使用 stdio/JSONL 或本机 HTTP 与 SSE
```

| 层 | 必须负责 | 不应知道 |
| --- | --- | --- |
| Adapter | 声明稳定 ID、显示名、启动命令；解析厂商协议；归一化文本与审批；映射取消、结束及会话 MCP | MyGo、窗口、工作区选择流程 |
| 宿主 | 枚举并被动查找 adapter；按 MYade 对话 ID 绑定 provider/CWD；串行化同一对话的回合；路由审批；拥有进程生命周期 | 厂商 RPC 方法名、原生 session/thread/turn ID、厂商分支 |
| 前端 | 取得真实目录和用户输入，消费文本、审批、结束结果；有窗口时自己把回调派回 UI 线程 | 厂商 argv、JSON-RPC、登录凭据、私有权限策略 |

## 2. 当前 v0 接口

定义见 [`internal/agent/agent.go`](../internal/agent/agent.go)；宿主实现见 [`internal/agenthost/host.go`](../internal/agenthost/host.go)。从前端调用 `Host`，不要绕过它直接实例化 provider。

- **发现**：`Providers()` 给出 `ID/Name/Protocol/DocsURL`、模型目录能力和可用权限模式，默认 Agent 排在首位；`Resolve(id)` 找出 adapter 的入口文件，不启动程序、不检查登录。当前一个 provider ID 对应一份配置；将来有多实例时，用实例 ID 做路由，不把账号字段塞进前端或协议层。
- **运行**：`Start(conversationID, providerID, cwd, text, onEvent, onFinish)` 接受回合后立即返回。第一次发送才启动连接；后续回合复用同一对话的连接。回调在后台，请尽快归队列，不要同步等待 UI。`onFinish(nil)` 代表成功，`context.Canceled` 代表取消，其它错误展示为失败。同步返回错误表示未接受回合，不会再调用 `onFinish`。
- **模型、活动与审批**：`StartWithSettings` 以 `Settings` 传入选中的模型及思考强度，仅 `ConfigurableSession` 可接收非空设置；活动按 ID 更新，由视图归组。`Event.Text` 是增量；`Event.Approval` 具有宿主可用的请求 ID 与可选项，前端不得用标题推断原生行为。`Respond(conversationID, approvalID, optionID)` 可能写管道，不要堵住 UI 线程；不得补发或自动批准。`Method` 只供诊断，不能作为 UI 行为分派条件。
- **生命周期**：`Cancel(conversationID)` 停本轮，能确认停止时保留连接；连接挂死、取消超时或状态不明时关闭，不自动重发 prompt。`Drop` 丢弃一个已打开的连接，`Close` 关闭全部。已断开的会话不悄悄变成新会话；当前由用户新开。清理后仍可能收到先前已投递的回调，调用者应用自己的一次性运行标识丢掉过期更新。
- **MCP**：统一配置为命名的 stdio `MCPServer`。Codex adapter 转为 `thread/start.config` 覆盖项，Claude adapter 转为 SDK `options.mcpServers`，由 SDK 在初始化时经 stdin 交给 CLI。这是运行时注入入口，不是自带 MCP 服务；不写用户全局配置，也不自动添加服务。只配置可信命令，目前不保证上游策略一定接受或加载成功。

启动时并行检查已启用 Agent 的版本并预读默认 Agent 的模型；首次引导完成前只检查安装情况，不预读模型。其他目录在选择时读取。目录、错误和加载状态按 Agent 分开，聊天中优先显示各自会话返回的目录。元数据探测在用户主目录进行，限时 8 秒，不发送提示词，不注入工作区 MCP。Claude 探测仅加载用户级设置，关闭会话持久化和外部 MCP 配置。探测失败可以重开选择器重试，或使用 Agent 默认值。

Codex 首轮及后续回合都可选模型、推理强度和权限。请求批准走工作区沙箱和用户审批。帮我批准走同一沙箱并由 Codex 自动审查。完全访问须在界面二次确认，取消沙箱且不请求批准。更改权限从下一轮生效，不改变正在运行的回合。新建草稿或更换工作区恢复为请求批准。

Claude Code 支持选择模型、SDK 返回的思考强度，以及请求批准和仅规划模式。工具审批可允许一次或拒绝，撤回后卡片过期。`AskUserQuestion` 支持单选、多选和自填，逐题收齐后按问题全文回传答案，取消任一题会拒绝整次请求。`ExitPlanMode` 展示计划并等待确认，缺少正文时会明确提示。选择继续规划会拒绝退出，同意后本回合转为默认审批权限，下一轮仍按输入框设置启动。

**Agent Hub / 设置 → Agent 管理**复用 Provider 的入口和官方指南链接。开关按 ID 存储在本机偏好中，旧版没有停用记录时保留所有 Agent。停用不修改安装、MCP、Skills 或历史；不再启动新回合、探测目录、回填外部历史或发起新委派。当前回合可以完成，待发消息转为手动确认。全部停用时可在输入框进入管理页重新启用。

手动检查运行有时限的 `--version`，显示本机路径和版本；Claude 另检查内嵌资源及系统 Node.js 版本。检查不发送提示词、不检查登录、不联网比较最新版本，安装和升级均交给用户按官方文档操作。当前不在应用内安装、更新或登录。

Codex 的 `item/tool/requestUserInput` 按题展示，收齐答案后一次应答，撤回时使当前卡片失效。`isBlocking` 决定是否显示等待状态。保密输入使用遮罩，MYade 不将输入值写入回答卡片。异步消息中的 `questions` 通过 `Approval.FollowUp` 分组，用户可点选、自填或取消整组。运行中由宿主 `PrepareSteer` 锁定当前回合，再从后台发送回答。正常结束后仍可在原会话续答，保留输入框草稿。

重启时未完成的回合标为已停止，未答问题失效。同一 Agent 重连使用本机保存的原生会话 ID，不靠摘要恢复。适配器用 `NativeSession.NativeID()` 提供不透明句柄；若首轮才获知，另发 `Event.NativeID`。收到非空 `Config.NativeID` 必须恢复指定的会话，不支持、找不到或被占用时直接报错，不得新建替代会话。可读历史的适配器用 `Event.NativeTurnID` 标识原生回合，须同批或先提供会话 ID。`agent.HistoryReader` 返回只读入口；首行必须匹配上次回合 ID，之后按时间顺序返回 `NativeTurn`。遇到未完成回合（`incomplete`）或确认仍在运行的任务（`inProgress`）就停止推进。不得发起模型请求、重放审批或加载正文引用的文件。跨 Agent 交接仍使用历史投影，具体见 [输入框与交接](03-composer-and-provider-switch.md)。

### Agent 返回的媒体附件

参照 Paseo 的 Pi、Claude 和 OpenCode v2 适配器，成功的工具活动之后按内容块单独发送 `Event.Media`，按回合、工具调用和块位置去重。只读明确的二进制字段，不从正文、Markdown、路径或远程链接猜测图片。不把 Base64 塞进工具详情或历史正文。

| 协议依据 | 接收范围 |
| --- | --- |
| Pi 1.9.1（`pi-agent-core`、`pi-ai`） | `tool_execution_end.result.content[]` 中的 `{type:"image", mimeType, data}`；忽略进度、结构化副本和结束消息的重复内容。 |
| Claude Agent SDK 0.3.346 | 当前主会话的 `user.message.content[]` 内，只有 `tool_result.content[]` 中的 `image.source`（`type:"base64", media_type, data`）。不把用户发出的图片、回放或子会话当成新输出。 |
| OpenCode `@opencode/client` 2.5.1 | 本会话 `session.tool.success.data.content[]` 中的 `{type:"file", mime, uri}`，要求 Base64 data URI 与 MIME 一致。支持图片及 MP4、WebM 视频文件；不表示模型具备视频生成能力，也不保证内嵌播放。 |
| Antigravity 的标准 ACP v1 路径（`@agentclientprotocol/sdk` 2.12.0） | 仅当前会话、活动回合内的 `agent_message_chunk.content` 或已完成工具的 `content[].content`。接收 `image{mimeType,data}` 与 `resource.resource{mimeType,blob}` 内嵌媒体。不解析资源地址，也不接用户回显、思考块或工具中间状态。 |

图片限 PNG、JPEG、GIF、WebP，单张 16 MiB；视频单件 32 MiB。每轮最多 12 件、解码后合计 48 MiB。传输帧另有限制（Pi / ACP JSONL 32 MiB、OpenCode SSE 48 MiB），同帧大批文件可能先触发协议限制。

离线验证：重建 `internal/agent/claude-bridge` 后执行 `go test ./internal/agent -run ToolMedia -count=1 -v`。Pi 和 OpenCode 使用事件样本，ACP 对照 Kettu 的 `acp/mapper.test.ts` 和协议类型验证（未实测 agy CLI 是否返回上述内容）；Claude 使用内嵌 SDK 与模拟 CLI。未调用付费模型，不代表每个本机插件都会返回这些内容块。

### 回合内插话

适配器在当前回合可以接收文字时发送 `SteerReady`。宿主通过 `PrepareSteer` 捕获当前回合，后台执行发送。Codex 使用 `turn/steer` 和原回合 ID，Claude Code 向当前 SDK 输入流写入 `priority: "next"`，Pi 使用 `steer`，OpenCode v2 使用 `delivery: "steer"`。Antigravity 在同一 ACP 会话追加提示，旧请求返回后继续监听新请求，直到最终回复或取消。客户端接受补充后，模型通常在下一次推理时看到内容。

本机验证使用已安装的五个 CLI 和回环模型服务，覆盖输入框发送、同一回合内收到补充后的回复和插话后停止。

```powershell
$env:MYADE_STEER_TEST = 'all'
try { go test ./internal/app -run '^TestDesktopSteerLocal

### Pi

Pi 使用本机 `pi --mode rpc --no-session`，可用 `MYADE_PI_PATH` 指定入口。已在 Windows 的 Pi 1.9.1 验证。每个对话复用一个进程，工具沿用 Pi 本机权限，界面隐藏权限菜单。模型标识为 `provider/id`，当前模型的推理强度以 Pi 返回值为准。模型探测禁用项目文件与 MCP，保留用户扩展提供的模型。

Pi 的 `prompt` 可在扩展预处理时提出问题。`handled` 表示扩展已消费输入，普通回合等待 `agent_settled`，中途的 `agent_end` 仍可能触发重试或压缩。取消时清空待执行队列、停止重试并中止执行。扩展确认、选择、输入和编辑走提问卡片，文本回答用 `value:` 前缀区分取消操作，历史只保存提交状态。状态和文字组件映射为活动，扩展建议只自动写入空白的当前草稿。仅在 Pi 终端内渲染的自定义组件不在 RPC 中提供。

设置 `MYADE_MCP_SERVERS` 后，适配器给当前 Pi 进程加载一个临时扩展，通过 `pi.registerMcpServer` 注册服务。脚本不含服务器配置，Pi 自有的同名配置优先。启用 MCP 时，Windows 批处理入口要求临时脚本路径符合宿主的安全参数限制。

### OpenCode

使用本机 OpenCode v2，已在 Windows 的 2.5.1 上验证。可用 `MYADE_OPENCODE_PATH` 指定入口。每个对话独享一个 `opencode serve --hostname 127.0.0.1 --port 0` 进程，使用随机口令。模型探测启动短期服务，等工作目录的插件就绪后读取已启用的聊天模型，包含 CLI 提供的内置免费模型。无需在 MYade 另行登录，目录随本机配置变化。

请求批准和仅规划分别使用 OpenCode 的 build 和 plan，实际工具权限由 OpenCode 决定。模型变体对应推理强度。MCP 通过当前服务的工作目录接口添加。每轮先订阅 SSE，再提交消息。按会话 ID 过滤事件，单步失败保留重试信息，以 execution 结束事件确定整轮结果。工具请求支持允许本次和拒绝，表单按字段收集后统一回复，多选按行输入。取消会等待服务确认，无法确认时关闭连接。

### Antigravity（反重力）

入口为本机 `agy acp --stdio`，通过 ACP v1 的 JSON-RPC 连接。可用 `MYADE_AGY_PATH` 指定可执行文件的绝对路径。Windows 也会查找 `%LOCALAPPDATA%\agy\bin`。Agent Hub 提供官方安装指引和版本检测，登录用 `agy login`，更新用 `agy update`。握手成功只说明本机 CLI 可以建会话。

模型、思考强度与权限读取 `session/new` 的 `configOptions`。目录探测在临时会话关闭默认定制项，逐个选择模型读取它提供的强度。正式对话只在发送前应用所选配置，按模型、强度、模式的顺序等待确认。输入框“默认”沿用会话当前值，工具栏显示实际返回的值。输入 `/` 可筛选会话公布的命令，点击后可补充参数，按发送才执行。

| 控件 | ACP 模式 | 实际语义 |
| --- | --- | --- |
| 请求批准 | `default` | 由 agy 本机策略决定何时询问。工作区内新建文件可能直接执行。 |
| 自动接受编辑 | `accept-edits` | 允许工作区内编辑，命令等操作仍可能触发审批。 |
| 先规划 | `plan` | 先制定计划，仍可能执行工具。 |

命名的 stdio MCP 服务经 `session/new.mcpServers` 注入，仅用于当前会话。工具卡按调用 ID 合并进度、结果和文件变更行数。执行计划单独归类，思考只显示状态。审批按服务端给出的选项回传原始选项 ID。原生提问通过 `elicitation/create` 逐题呈现，支持单选、多选、布尔、整数、数值和文本。多选用选项 ID 区分重名与带逗号的选项，自填内容按原生表单字段单独传回。取消任一题会取消整组，不支持的表单会提示并取消。

停止发送 `session/cancel`，撤回未决审批和问题，确认后可在原连接继续。超时关闭连接，不重放输入。工具结束后相应卡片失效。上下文占用取自 `usage_update`，会话累计量按回合结果累加。

Windows 上的 agy 1.5.29 自行处理 HTTP 429 和 503 重试，ACP 没有逐次通知。适配器通过启动时间和子进程 PID 匹配 agy 默认日志，仅在回合中读取新增的模型重试记录。临时状态显示状态码、原因分类、次数和本次等待时长，不复制日志原文，也不重新发送请求。日志缺失或格式不匹配时仅使用 ACP 事件。若请求或执行器错误以警告文本和 `end_turn` 一起返回，适配器会合并分片并将回合标为失败。

### 状态与错误

Adapter 将等待、重试、思考和压缩进度映射到 `Event.Status`。最新状态替换前一条，恢复输出或结束时清空。需要保留的警告和压缩结果走 `Event.Notice`。计划和工具活动按 ID 更新，审批撤回通过 `WithdrawnApproval` 关联原卡片。用量快照 `Usage` 在会话内更新，上下文占用和累计用量分开显示。

Claude 按 `is_error` 和结果类型共同判断失败，保留 HTTP 状态、助手错误及结果详情。Codex 的 `error.willRetry` 只标记重试，最终状态取自 `turn/completed`。重试由 Agent 控制，宿主不重新发送用户输入。接入新 Agent 时应验证限流重试、恢复、最终失败、停止以及敏感字段过滤。

## 3. 新增一种 Agent：正常情况下只新增一个 Go 文件

1. 读厂商**公开的程序化控制文档**，确认握手、创建会话、流式响应、审批、取消和关闭。优先复用稳定协议；不要解析终端 UI 文本。若必须新增 transport，在 adapter 内接好，并保持宿主接口不变。
2. 在 `internal/agent/` 新增 `<provider>.go`，实现 `Driver.Open` 与 `Session`，用同文件的 `init` 调用 `register(Provider{...})`。`Provider.ID` 不用展示名或进程名；新增 ID 不应改宿主 switch、前端 switch 。需要模型切换时实现 `CatalogDriver` 和 `ConfigurableSession`，并在 `Provider.Permissions` 声明支持的权限。未单独配置图标的 Agent 使用通用图标。
3. 将厂商字段、请求与锁定的版本约定留在 adapter 内。`Open` 应有超时，半途失败必须清理；`Prompt` 只报告本轮所属的流和审批，不持有锁调用业务回调；`Respond` 只答仍待处理且实际可选的原生请求；`Close` 可重复调用。Windows 启动走共享 `spawn`，用户输入经协议，不拼进 shell。
4. 加 fixture：至少有握手、流式增量、陌生会话事件隔离、审批拒绝、已确认取消、取消后继续发送。然后用真实 Windows 安装验一次；对 `.cmd`、带空格/中文目录、进程树及策略拦截，单独记录验证结果。fixture 通过不等于真实 Agent、真实模型或 MCP 调用已验证。

## 4. 构建与验证

Claude 桥参考 Kettu 的 `src/agent-host/agents/claude-code.ts` 和 Paseo 的 `packages/server/src/server/agent/providers/claude/agent.ts`。每个会话保持一个 SDK Query，Go 端负责进程及回合生命周期。Node.js 20+ 和 Claude Code 使用本机安装。`npm ci` 默认跳过 SDK 可选的 CLI 二进制包。首次构建或依赖变化后执行安装，修改桥后重新生成，再编译 Go。

```powershell
npm --prefix internal/agent/claude-bridge ci --ignore-scripts
go generate ./internal/agent
go build .
```

生成的 `dist/bridge.mjs` 由 Go 内嵌，不提交。没有生成桥时仍能构建和使用其他 Agent，Claude 在管理页报告缺失，依赖桥的测试会跳过。运行时临时脚本在握手结束后删除，应用无需携带 `node_modules`。

```powershell
$env:CGO_ENABLED = '0'
go test ./...

# 真实进程，默认只握手/建会话，不发送 prompt。使用当前机器上的安装。
$env:MYADE_SMOKE_PROVIDER = 'codex'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1

# 本机 Codex CLI 连接本地模拟 Responses API，验证异步提问与回答。
go test ./internal/agent -run '^TestCodexLocalQuestions$' -v -count=1

$env:MYADE_SMOKE_PROVIDER = 'claude-code'
$env:MYADE_CLAUDE_CLI_PATH = 'C:\path\to\claude.exe'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1

# 本机 Claude CLI 连接本地模拟 Messages API，在临时目录验证提问、写入审批、退出规划和中断。
go test ./internal/agent -run '^TestClaudeLocalQuestions$' -v -count=1

# 本机 Pi 握手及隔离的本地 HTTP 模型测试，不请求真实模型。
$env:MYADE_SMOKE_PROVIDER = 'pi'
go test ./internal/agent -run '^(TestLocalProviderHandshake|TestPiLocalFixture)$' -v -count=1

# OpenCode 本机握手及本地模拟模型测试
$env:MYADE_SMOKE_PROVIDER = 'opencode'
go test ./internal/agent -run '^(TestLocalProviderHandshake|TestOpenCodeLocalFixture)$' -v -count=1

# Antigravity 本机握手及真实 CLI + 临时用户目录 + 本地模拟 Gemini 服务
$env:MYADE_SMOKE_PROVIDER = 'antigravity'
go test ./internal/agent ./internal/app -run '^(TestLocalProviderHandshake|TestAntigravityLocalFixture|TestAntigravityDesktopLocal|TestAntigravityControls|TestAntigravityHub)$' -v -count=1

# 可选在线验收会向当前配置的服务发送一条测试消息，可能消耗额度
$env:MYADE_AGY_ONLINE = '1'
try { go test ./internal/agent -run '^TestAntigravityOnline$' -count=1 -v } finally { Remove-Item Env:MYADE_AGY_ONLINE }
```

可选变量：`MYADE_CODEX_PATH` 指向实际 `codex.exe` 或受支持的 `.cmd`；`MYADE_CLAUDE_CLI_PATH` 覆盖 Claude CLI 路径。Claude 显式使用本机 CLI；该变量未设置时也会尝试 `CLAUDE_CODE_EXECUTABLE`、PATH 和常见 Windows 安装位置。Windows 上传给 Claude SDK 的必须是原生 `.exe`。`MYADE_MCP_SERVERS` 值为 JSON 数组，如 `[ { "name": "myade-preview", "command": "<可信 MCP 可执行文件的绝对路径>", "args": [], "env": {} } ]`。不用时不设置。源码不会打印原始协议或 stderr。

宿主向聊天界面提供的展示快照与动作边界见 [聊天时间线与交互](04-chat-timeline.md)。
 -count=1 -v } finally { Remove-Item Env:MYADE_STEER_TEST }
```

### Pi

Pi 使用本机 `pi --mode rpc --no-session`，可用 `MYADE_PI_PATH` 指定入口。已在 Windows 的 Pi 1.9.1 验证。每个对话复用一个进程，工具沿用 Pi 本机权限，界面隐藏权限菜单。模型标识为 `provider/id`，当前模型的推理强度以 Pi 返回值为准。模型探测禁用项目文件与 MCP，保留用户扩展提供的模型。

Pi 的 `prompt` 可在扩展预处理时提出问题。`handled` 表示扩展已消费输入，普通回合等待 `agent_settled`，中途的 `agent_end` 仍可能触发重试或压缩。取消时清空待执行队列、停止重试并中止执行。扩展确认、选择、输入和编辑走提问卡片，文本回答用 `value:` 前缀区分取消操作，历史只保存提交状态。状态和文字组件映射为活动，扩展建议只自动写入空白的当前草稿。仅在 Pi 终端内渲染的自定义组件不在 RPC 中提供。

设置 `MYADE_MCP_SERVERS` 后，适配器给当前 Pi 进程加载一个临时扩展，通过 `pi.registerMcpServer` 注册服务。脚本不含服务器配置，Pi 自有的同名配置优先。启用 MCP 时，Windows 批处理入口要求临时脚本路径符合宿主的安全参数限制。

### OpenCode

使用本机 OpenCode v2，已在 Windows 的 2.5.1 上验证。可用 `MYADE_OPENCODE_PATH` 指定入口。每个对话独享一个 `opencode serve --hostname 127.0.0.1 --port 0` 进程，使用随机口令。模型探测启动短期服务，等工作目录的插件就绪后读取已启用的聊天模型，包含 CLI 提供的内置免费模型。无需在 MYade 另行登录，目录随本机配置变化。

请求批准和仅规划分别使用 OpenCode 的 build 和 plan，实际工具权限由 OpenCode 决定。模型变体对应推理强度。MCP 通过当前服务的工作目录接口添加。每轮先订阅 SSE，再提交消息。按会话 ID 过滤事件，单步失败保留重试信息，以 execution 结束事件确定整轮结果。工具请求支持允许本次和拒绝，表单按字段收集后统一回复，多选按行输入。取消会等待服务确认，无法确认时关闭连接。

### Antigravity（反重力）

入口为本机 `agy acp --stdio`，通过 ACP v1 的 JSON-RPC 连接。可用 `MYADE_AGY_PATH` 指定可执行文件的绝对路径。Windows 也会查找 `%LOCALAPPDATA%\agy\bin`。Agent Hub 提供官方安装指引和版本检测，登录用 `agy login`，更新用 `agy update`。握手成功只说明本机 CLI 可以建会话。

模型、思考强度与权限读取 `session/new` 的 `configOptions`。目录探测在临时会话关闭默认定制项，逐个选择模型读取它提供的强度。正式对话只在发送前应用所选配置，按模型、强度、模式的顺序等待确认。输入框“默认”沿用会话当前值，工具栏显示实际返回的值。输入 `/` 可筛选会话公布的命令，点击后可补充参数，按发送才执行。

| 控件 | ACP 模式 | 实际语义 |
| --- | --- | --- |
| 请求批准 | `default` | 由 agy 本机策略决定何时询问。工作区内新建文件可能直接执行。 |
| 自动接受编辑 | `accept-edits` | 允许工作区内编辑，命令等操作仍可能触发审批。 |
| 先规划 | `plan` | 先制定计划，仍可能执行工具。 |

命名的 stdio MCP 服务经 `session/new.mcpServers` 注入，仅用于当前会话。工具卡按调用 ID 合并进度、结果和文件变更行数。执行计划单独归类，思考只显示状态。审批按服务端给出的选项回传原始选项 ID。原生提问通过 `elicitation/create` 逐题呈现，支持单选、多选、布尔、整数、数值和文本。多选用选项 ID 区分重名与带逗号的选项，自填内容按原生表单字段单独传回。取消任一题会取消整组，不支持的表单会提示并取消。

停止发送 `session/cancel`，撤回未决审批和问题，确认后可在原连接继续。超时关闭连接，不重放输入。工具结束后相应卡片失效。上下文占用取自 `usage_update`，会话累计量按回合结果累加。

Windows 上的 agy 1.5.29 自行处理 HTTP 429 和 503 重试，ACP 没有逐次通知。适配器通过启动时间和子进程 PID 匹配 agy 默认日志，仅在回合中读取新增的模型重试记录。临时状态显示状态码、原因分类、次数和本次等待时长，不复制日志原文，也不重新发送请求。日志缺失或格式不匹配时仅使用 ACP 事件。若请求或执行器错误以警告文本和 `end_turn` 一起返回，适配器会合并分片并将回合标为失败。

### 状态与错误

Adapter 将等待、重试、思考和压缩进度映射到 `Event.Status`。最新状态替换前一条，恢复输出或结束时清空。需要保留的警告和压缩结果走 `Event.Notice`。计划和工具活动按 ID 更新，审批撤回通过 `WithdrawnApproval` 关联原卡片。用量快照 `Usage` 在会话内更新，上下文占用和累计用量分开显示。

Claude 按 `is_error` 和结果类型共同判断失败，保留 HTTP 状态、助手错误及结果详情。Codex 的 `error.willRetry` 只标记重试，最终状态取自 `turn/completed`。重试由 Agent 控制，宿主不重新发送用户输入。接入新 Agent 时应验证限流重试、恢复、最终失败、停止以及敏感字段过滤。

## 3. 新增一种 Agent：正常情况下只新增一个 Go 文件

1. 读厂商**公开的程序化控制文档**，确认握手、创建会话、流式响应、审批、取消和关闭。优先复用稳定协议；不要解析终端 UI 文本。若必须新增 transport，在 adapter 内接好，并保持宿主接口不变。
2. 在 `internal/agent/` 新增 `<provider>.go`，实现 `Driver.Open` 与 `Session`，用同文件的 `init` 调用 `register(Provider{...})`。`Provider.ID` 不用展示名或进程名；新增 ID 不应改宿主 switch、前端 switch 。需要模型切换时实现 `CatalogDriver` 和 `ConfigurableSession`，并在 `Provider.Permissions` 声明支持的权限。未单独配置图标的 Agent 使用通用图标。
3. 将厂商字段、请求与锁定的版本约定留在 adapter 内。`Open` 应有超时，半途失败必须清理；`Prompt` 只报告本轮所属的流和审批，不持有锁调用业务回调；`Respond` 只答仍待处理且实际可选的原生请求；`Close` 可重复调用。Windows 启动走共享 `spawn`，用户输入经协议，不拼进 shell。
4. 加 fixture：至少有握手、流式增量、陌生会话事件隔离、审批拒绝、已确认取消、取消后继续发送。然后用真实 Windows 安装验一次；对 `.cmd`、带空格/中文目录、进程树及策略拦截，单独记录验证结果。fixture 通过不等于真实 Agent、真实模型或 MCP 调用已验证。

## 4. 构建与验证

Claude 桥参考 Kettu 的 `src/agent-host/agents/claude-code.ts` 和 Paseo 的 `packages/server/src/server/agent/providers/claude/agent.ts`。每个会话保持一个 SDK Query，Go 端负责进程及回合生命周期。Node.js 20+ 和 Claude Code 使用本机安装。`npm ci` 默认跳过 SDK 可选的 CLI 二进制包。首次构建或依赖变化后执行安装，修改桥后重新生成，再编译 Go。

```powershell
npm --prefix internal/agent/claude-bridge ci --ignore-scripts
go generate ./internal/agent
go build .
```

生成的 `dist/bridge.mjs` 由 Go 内嵌，不提交。没有生成桥时仍能构建和使用其他 Agent，Claude 在管理页报告缺失，依赖桥的测试会跳过。运行时临时脚本在握手结束后删除，应用无需携带 `node_modules`。

```powershell
$env:CGO_ENABLED = '0'
go test ./...

# 真实进程，默认只握手/建会话，不发送 prompt。使用当前机器上的安装。
$env:MYADE_SMOKE_PROVIDER = 'codex'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1

# 本机 Codex CLI 连接本地模拟 Responses API，验证异步提问与回答。
go test ./internal/agent -run '^TestCodexLocalQuestions$' -v -count=1

$env:MYADE_SMOKE_PROVIDER = 'claude-code'
$env:MYADE_CLAUDE_CLI_PATH = 'C:\path\to\claude.exe'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1

# 本机 Claude CLI 连接本地模拟 Messages API，在临时目录验证提问、写入审批、退出规划和中断。
go test ./internal/agent -run '^TestClaudeLocalQuestions$' -v -count=1

# 本机 Pi 握手及隔离的本地 HTTP 模型测试，不请求真实模型。
$env:MYADE_SMOKE_PROVIDER = 'pi'
go test ./internal/agent -run '^(TestLocalProviderHandshake|TestPiLocalFixture)$' -v -count=1

# OpenCode 本机握手及本地模拟模型测试
$env:MYADE_SMOKE_PROVIDER = 'opencode'
go test ./internal/agent -run '^(TestLocalProviderHandshake|TestOpenCodeLocalFixture)$' -v -count=1

# Antigravity 本机握手及真实 CLI + 临时用户目录 + 本地模拟 Gemini 服务
$env:MYADE_SMOKE_PROVIDER = 'antigravity'
go test ./internal/agent ./internal/app -run '^(TestLocalProviderHandshake|TestAntigravityLocalFixture|TestAntigravityDesktopLocal|TestAntigravityControls|TestAntigravityHub)$' -v -count=1

# 可选在线验收会向当前配置的服务发送一条测试消息，可能消耗额度
$env:MYADE_AGY_ONLINE = '1'
try { go test ./internal/agent -run '^TestAntigravityOnline$' -count=1 -v } finally { Remove-Item Env:MYADE_AGY_ONLINE }
```

可选变量：`MYADE_CODEX_PATH` 指向实际 `codex.exe` 或受支持的 `.cmd`；`MYADE_CLAUDE_CLI_PATH` 覆盖 Claude CLI 路径。Claude 显式使用本机 CLI；该变量未设置时也会尝试 `CLAUDE_CODE_EXECUTABLE`、PATH 和常见 Windows 安装位置。Windows 上传给 Claude SDK 的必须是原生 `.exe`。`MYADE_MCP_SERVERS` 值为 JSON 数组，如 `[ { "name": "myade-preview", "command": "<可信 MCP 可执行文件的绝对路径>", "args": [], "env": {} } ]`。不用时不设置。源码不会打印原始协议或 stderr。

宿主向聊天界面提供的展示快照与动作边界见 [聊天时间线与交互](04-chat-timeline.md)。
