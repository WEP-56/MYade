# MYade Agent 接入契约（Adapter → 宿主 → 前端）

状态：桌面第一阶段真实桥接，2026-12-11。本文是现行接口和接入指南；[01：连接与管理](01-agent-connect-and-manage.md) 保留早期调研与远期计划。两者有冲突时，以本文与代码为准。MyGo 桌面通过宿主接入本机 Agent；聊天 composer 与 provider handoff 的边界见 [03：聊天输入框与 Provider 切换](03-composer-and-provider-switch.md)。

## 1. 架构决策

**统一 MYade 的调用与事件，而不是统一各家的线协议。** Codex 使用本机 `codex app-server`；Claude Code 使用外置 `claude-agent-acp` 与已安装的 Claude CLI。MYade 不实现模型、账号登录、Agent 工具执行或厂商沙箱。这里的“插件”是**编译期 Go 扩展点**：一份 adapter 自带注册信息，随应用编译；不是动态库、热插拔 SDK，也不是给第三方进程新增一套 MYade 协议。ACP 是可用的一种 adapter 后端，MCP 用来提供工具，两者都不取代 MYade 的宿主契约。

```text
MyGo 前端
  │ MYade 会话 ID + 用户选项；只消费归一化事件
  ▼
internal/agenthost     发现入口、会话绑定、回合/审批路由、取消、关闭
  │ Driver / Session
  ▼
internal/agent         codex.go / claude.go / 以后每家一份
  │ 各自的 RPC、审批 ID、协议适配、MCP 配置映射
  ▼
共用 stdio/JSONL 与 Windows launcher → 用户设备上的工具
```

| 层 | 必须负责 | 不应知道 |
| --- | --- | --- |
| Adapter | 声明稳定 ID、显示名、启动命令；解析厂商协议；归一化文本与审批；映射取消、结束及会话 MCP | MyGo、窗口、工作区选择流程 |
| 宿主 | 枚举并被动查找 adapter；按 MYade 对话 ID 绑定 provider/CWD；串行化同一对话的回合；路由审批；拥有进程生命周期 | 厂商 RPC 方法名、原生 session/thread/turn ID、厂商分支 |
| 前端 | 取得真实目录和用户输入，消费文本、审批、结束结果；有窗口时自己把回调派回 UI 线程 | 厂商 argv、JSON-RPC、登录凭据、私有权限策略 |

## 2. 当前 v0 接口

定义见 [`internal/agent/agent.go`](../internal/agent/agent.go)；宿主实现见 [`internal/agenthost/host.go`](../internal/agenthost/host.go)。从前端调用 `Host`，不要绕过它直接实例化 provider。

- **发现**：`Providers()` 给出 `ID/Name/Protocol`；`Resolve(id)` 找出 adapter 的入口文件，不启动程序、不检查登录。当前一个 provider ID 对应一份配置；将来有多实例时，用实例 ID 做路由，不把账号字段塞进前端或协议层。
- **运行**：`Start(conversationID, providerID, cwd, text, onEvent, onFinish)` 接受回合后立即返回。第一次发送才启动连接；后续回合复用同一对话的连接。回调在后台，请尽快归队列，不要同步等待 UI。`onFinish(nil)` 代表成功，`context.Canceled` 代表取消，其它错误展示为失败。同步返回错误表示未接受回合，不会再调用 `onFinish`。
- **模型、活动与审批**：`StartWithSettings` 以 `Settings` 传入选中的模型及思考强度，仅 `ConfigurableSession` 可接收非空设置；活动按 ID 更新，由视图归组。`Event.Text` 是增量；`Event.Approval` 具有宿主可用的请求 ID 与可选项，前端不得用标题推断原生行为。`Respond(conversationID, approvalID, optionID)` 可能写管道，不要堵住 UI 线程；不得补发或自动批准。`Method` 只供诊断，不能作为 UI 行为分派条件。
- **生命周期**：`Cancel(conversationID)` 停本轮，能确认停止时保留连接；连接挂死、取消超时或状态不明时关闭，不自动重发 prompt。`Drop` 丢弃一个已打开的连接，`Close` 关闭全部。已断开的会话不悄悄变成新会话；当前由用户新开。清理后仍可能收到先前已投递的回调，调用者应用自己的一次性运行标识丢掉过期更新。
- **MCP**：统一配置为命名的 stdio `MCPServer`。Codex adapter 转为 `thread/start.config` 覆盖项，ACP adapter 转为 `session/new.mcpServers`。这是运行时注入入口，不是自带 MCP 服务；不写用户全局配置，也不自动添加服务。只配置可信命令，目前不保证上游策略一定接受或加载成功。

桌面启动动画与后台同步共用同一生命周期：并行检查本机程序版本以及读取 Codex 模型目录。Codex 的元数据进程只做握手和 `model/list`，不创建对话、不发送提示词、不注入工作区 MCP。启动同步请求设 8 秒期限，不因探测失败阻止进入主界面。新建 Codex 对话时重新读取目录，读取中暂缓首轮发送；读取失败可在选择器重试，或明确使用 Agent 默认设置。Claude Code 当前只检查 CLI / 桥接器，尚未主动读取其模型列表。

Codex 首轮及后续回合都可选模型、推理强度和权限。权限按 Paseo 模式映射：请求批准走工作区沙箱和用户审批；帮我批准走同一沙箱并由 Codex 自动审查；完全访问须在界面二次确认，取消沙箱且不请求批准。更改权限从下一轮生效，不改变正在运行的回合。新建草稿或更换工作区恢复为请求批准。Claude ACP 暂沿用其默认设置。

**Agent Hub / 设置 → Agent 管理**复用 Provider 的入口和官方指南链接。手动检查运行有时限的 `--version`，显示本机路径和版本；Claude 单独检查 CLI 与 ACP 桥。检查不发送提示词、不检查登录、不联网比较最新版本，安装和升级均交给用户按官方文档操作。当前不在应用内安装、更新或登录。

重启后历史只读，不恢复厂商会话。真实插话、询问、撤回、附件和 MYade 自带 MCP 服务还未接通；不把演练动作冒充厂商能力。

## 3. 新增一种 Agent：正常情况下只新增一个 Go 文件

1. 读厂商**公开的程序化控制文档**，确认握手、创建会话、流式响应、审批、取消和关闭。优先复用稳定协议；不要解析终端 UI 文本。若必须新增 transport，在 adapter 内接好，并保持宿主接口不变。
2. 在 `internal/agent/` 新增 `<provider>.go`，实现 `Driver.Open` 与 `Session`，用同文件的 `init` 调用 `register(Provider{...})`。`Provider.ID` 不用展示名或进程名；新增 ID 不应改宿主 switch、前端 switch 或给通用 ACP 塞厂商特判。
3. 将厂商字段、请求与锁定的版本约定留在 adapter 内。`Open` 应有超时，半途失败必须清理；`Prompt` 只报告本轮所属的流和审批，不持有锁调用业务回调；`Respond` 只答仍待处理且实际可选的原生请求；`Close` 可重复调用。Windows 启动走共享 `spawn`，用户输入经协议，不拼进 shell。
4. 加 fixture：至少有握手、流式增量、陌生会话事件隔离、审批拒绝、已确认取消、取消后继续发送。然后用真实 Windows 安装验一次；对 `.cmd`、带空格/中文目录、进程树及策略拦截，单独记录验证结果。fixture 通过不等于真实 Agent、真实模型或 MCP 调用已验证。

## 4. 独立实验，不需要启动 MyGo

```powershell
$env:CGO_ENABLED = '0'
go test ./...

# 真实进程，默认只握手/建会话，不发送 prompt。使用当前机器上的安装。
$env:MYADE_SMOKE_PROVIDER = 'codex'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1

$env:MYADE_SMOKE_PROVIDER = 'claude-code'
$env:MYADE_CLAUDE_ACP_PATH = 'C:\path\to\claude-agent-acp.exe'
$env:MYADE_CLAUDE_CLI_PATH = 'C:\path\to\claude.exe'
go test ./internal/agent -run '^TestLocalProviderHandshake$' -v -count=1
```

可选变量：`MYADE_CODEX_PATH` 指向实际 `codex.exe` 或受支持的 `.cmd`；`MYADE_CLAUDE_ACP_PATH` 指向已有的 adapter（可用受支持的 npm `.cmd`）；`MYADE_CLAUDE_CLI_PATH` 覆盖 Claude CLI 路径。Claude 显式使用本机 CLI；该变量未设置时也会尝试 `CLAUDE_CODE_EXECUTABLE`、PATH 和常见 Windows 安装位置。Windows 上传给 Claude bridge 的必须是原生 `.exe`。`MYADE_MCP_SERVERS` 值为 JSON 数组，如 `[ { "name": "myade-preview", "command": "<可信 MCP 可执行文件的绝对路径>", "args": [], "env": {} } ]`。不用时不设置。源码不会打印原始协议或 stderr。

Paseo 对照入口见 [`example/README.md`](../example/README.md)。它是阅读参考，而不是 MYade 的依赖。

宿主向聊天界面提供的展示快照与动作边界见 [聊天时间线与交互](04-chat-timeline.md)。


### Claude 是否可开箱即用

锁定版 Paseo 的内置 Claude provider 用 `@anthropic-ai/claude-agent-sdk`（server 的直接依赖，桌面包含 server）；`claude-acp` 是独立路线，不能把前者理解为桌面预装了 `claude-agent-acp`。MYade 仍走已实现的 ACP，当前 Windows 预览不带该包装器。若要让**已安装并登录 Claude Code** 的用户免装桥接器，建议在发布包内携带固定版本的上游包装器及所需运行时，仍指向本机 Claude CLI，而不是运行时静默下载或引入 Paseo daemon。落地前需确认分发许可、Windows 产物大小及打包后的真实握手。
