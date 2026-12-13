# MYade 交接

## 项目架构

MYade 是用 Go 和 MyGo 构建的原生桌面 AI IDE。一个界面控制多个本机 Agent，定制工具通过会话级 MCP 注入。

- **Adapter**（`internal/agent`）每个 Agent 一份，通过 `register(Provider{…})` 注册。封装厂商协议、原生 ID 和 MCP 配置，向宿主提供统一能力与事件。
- **宿主**（`internal/agenthost/host.go`）按对话绑定 Agent 和工作目录，管理连接、回合、审批与取消。进程启动和清理由共用启动器处理。
- **前端**（`internal/app`）按能力显示控件，通过宿主发送请求。后台事件派回 UI 线程，写入 `internal/data` 的会话和时间线。

## 快速入口

- **动手前先看参考项目，尽量避免重复造轮子。** Agent 接入和交互优先看 `example/paseo`，界面设计优先看 `example/Kettu`。找到同类实现后，结合 MYade 的架构复用或改造。
- 接入先看 `internal/agent/agent.go` 的 `Provider / Driver / Session / Event`，再按需查同目录的 `catalog.go`、`rpc.go`、`process_windows.go`、`questions.go`。契约见 [接入指南](docs/02-agent-adapter-contract.md)。
- 界面从 `main.go` 进入。按任务查 `internal/app/` 下的 `live.go`（收发与回调）、`agent_helper.go`（Agent Hub）、`composer_controls.go`（输入框）、`timeline.go`（渲染）、`local.go`（历史）。

- **会话与输入框**从 `internal/app/turn.go` 的 `submit` 分流。运行中空白显示停止，有文字时同一按钮切换为发送。插话走 `live.go` 的 `steerLive` 和宿主的 `PrepareSteer`。同 Agent 续聊走原生会话恢复，外部消息回填见 `internal/app/native_history.go` 和 `internal/agenthost/native_history.go`，跨 Agent 交接与显式分支的历史投影见 `internal/app/handoff.go`，交互约定见 [输入框与交接](docs/03-composer-and-provider-switch.md)。
- **时间线**从 [时间线约定](docs/04-chat-timeline.md) 和 `internal/data/timeline.go` 看数据结构，再看 `internal/app/timeline_projection.go` 的活动分组和 `timeline.go` 的渲染。插话属于原回合的 `EntrySteer`，与普通用户消息共用 `messageBubble`。保留原位置、复制和发送失败提示。
- **看板**入口与会话分组见 `internal/app/overview.go`，营地见 `overview_camp.go`，原会话请求和追问见 `camp_actions.go`，新任务见 `camp_task.go`。操作绑定目标会话和请求 ID，不借用 `activeConv` 路由；仅「查看会话」切换到聊天。
- **手机连接**由 `internal/phone` 与 `android/` 协作。Windows 按设备授权，默认只读，`internal/app/phone_control.go` 路由续聊、单次审批和回答。配对流程、权限边界、验收矩阵和签名约定见[局域网连接](docs/06-mobile-link.md)。
- **验证**可用 `go run . --timeline-preview` 离线演练，设置 `MYADE_QA_DIR` 为现有目录可保存测试截图。常规回归运行 `CGO_ENABLED=0` 下的 `go test ./... -count=1` 和 `go tool mygo vet .`。涉及插话时按接入指南运行 `TestDesktopSteerLocal`，用本机 CLI 和本地模拟模型验证五个 Agent。

## 此文档维护

只保留架构、关键入口与下一阶段任务，不写完成日志。[TODO.md](TODO.md) 由人类开发者维护，不修改。

## 下一阶段任务

1. 从 [TODO.md](TODO.md)「小问题」的第二项 **会话时间线外观与 Markdown 渲染** 开始。参考 [Kettu 会话界面](example/Kettu/src/renderer/src/features/session/) 的 `conversation-markdown.ts` 和 `entries/`，打磨正文、工具活动、审批、提问、重试和报错的显示。验证流式追加、窄窗口换行、选取复制、活动展开和滚动跟随。
2. 时间线验收后按 TODO 原顺序推进附件发送与引用、会话和工作区管理、Agent 配置自动刷新，再继续「真实增量待办」。
