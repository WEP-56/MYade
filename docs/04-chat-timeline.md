# 聊天时间线与交互

## 复用 Paseo 的规则

参考 `example/paseo` 锁定的 `83dbccec44ef9daa245c25865323eac8f4583464`，移植行为，不引入 React Native、Paseo daemon 或新的 UI 依赖：

| 行为 | 上游参考 | MYade 落点 |
| --- | --- | --- |
| 连续工具活动合并，以首条事件 ID 作摘要锚点；按类别计数，展开保留原顺序 | `packages/app/src/tool-calls/detail-level/grouping.ts`、`overview/model.ts` | `internal/app/timeline_projection.go` |
| 审批、询问用独立组件；正文和结果卡保留在时间线 | `packages/app/src/tool-calls/detail-level/projection.ts`、`packages/app/src/components/question-form-card.tsx` | `internal/app/timeline.go` |
| 跳转到隐藏项时先展开；历史阅读不跟随最新输出 | `packages/app/src/agent-stream/prompt-jump-settle.ts`、`bottom-anchor-controller.ts` | MyGo 的 `ScrollIntoView`、`TrackScroll` |
| 重编恢复输入，不能覆盖已有草稿 | `packages/app/src/components/rewind/composer-restore.tsx` | `internal/app/message_edit.go`、`internal/app/live.go` |
| 插话送给当前回合，不用停止＋新发来模拟 | `packages/app/e2e/browser/composer-queue.spec.ts` 的 steer 用例 | `internal/app/timeline_actions.go` |

按 MYade 截图约定，不默认收起整轮：只收纳连续活动，正文、通知、审批、询问、卡片和插话都会分隔活动组。正文和详情可拖选并用 `Ctrl+C` 复制；消息与正文还有整段复制按钮。

## 时间线展示模型

统一以 `Turn.Entries` 表示一轮输出。稳定的条目 ID 用于增量更新、连续活动分组和轮内定位。可见类型包括 Agent 正文、用户消息与补充消息、连续活动组、计划、通知、审批、问题和扩展卡片。新增卡片类型只需扩充规范化的数据字段和对应展示器，不把 provider 的协议分支带入 UI。

用户发送内容保留原文，引用段落与完整围栏代码使用独立表面。Agent 正文由 MyGo 原生 Markdown 渲染，覆盖标题、列表、引用、表格、链接和代码块，长代码可折叠，代码与正文均可复制。选中的正文片段可追加为 Markdown 引用，已有草稿会保留。连续工具活动按相邻边界折叠成一行，可展开回到原事件顺序；轮内卡片引用隐藏活动时，会先展开分组，再滚动定位并短暂高亮。

运行行显示当前 Agent、相位指示、等待审批／回答／停止状态、持续时间与 Agent 已报告的 token 数。活动详情保留标题、输出、结果状态及单项耗时。计划、错误与请求卡片独立于工具组。审批和问题使用不透明选项 ID；单选可以点选后提交，多选按原顺序提交，支持自由输入与取消。失败重试建立独立消息记录，保留失败回合，忽略旧回合的迟到事件，也不会把失败输出重放进新请求的历史前缀。

点击会话里的文件引用可跳到右栏文件面板。用户正文里的 HTTP(S) 网址、Agent Markdown 链接、行内网址和卡片中的网页预览会在当前工作区的浏览器中打开，不会自动交给外部应用。浏览器支持输入开发地址（例如 `localhost:5173`）、后退、前进、刷新、停止、复制和手动在系统浏览器中打开。终端中按住 Ctrl（macOS 为 ⌘）点击网址也可预览。浏览器只接受 HTTP(S) 网页，使用隔离的临时会话且不允许网页调用应用接口。切换右栏工具保留页面，关闭浏览器标签即释放页面。卡片的 `JumpTo` 仅指向同一回合的条目 ID，与文件／URL 预览目标分开。

## 宿主接线边界

- Adapter 按[接入契约](02-agent-adapter-contract.md)归一化协议；宿主负责会话／回合标识、生命周期和能力检查。UI 的 `data.Turn` / `TimelineEntry` 只描述展示快照，同一回合的条目 ID 稳定，顺序由宿主提供，展开态和滚动位置由视图管理。
- 审批、询问以会话、回合和请求 ID 定位，由宿主校验仍待处理；选项传不透明 ID，不解析按钮文案。停止后不能再提交已失效的请求。卡片只能按 `JumpTo` 定位同回合条目，不执行或打开正文里的命令、链接或路径。
- 重编只改变 MYade 对话，不删除厂商自身的记录，不回滚工作区文件或已执行的命令。
- 「调整方向」和「停止本轮」是不同动作。插话在当前回合按发送位置显示，复用右侧普通用户气泡和时间、复制操作。仅等待确认或发送失败时在气泡下方提示。交接与重启恢复只引用已确认的补充内容。带附件的方向补充暂不提交，保留草稿。

## 从这里重新编辑

参考 Kettu 的 `entries/edit-from-here.tsx`、`entries/edit-confirm.tsx` 与 `shared/rewind.ts`。在最近一轮自己的消息下点铅笔，确认后这一轮及其重试记录从时间线移除，原文和附件回到输入框，不自动发送。插话随原回合一起处理，不能独立重编。运行中、归档中或正在交接时不提供编辑入口。

- **放回原处**：重发前恢复原消息、回复、活动和附件。进入编辑前已有的输入框草稿会暂存，放回或重发后恢复。
- **切换会话**：可以回来继续编辑。未重发就退出 MYade，重启后保留编辑前的聊天记录；未发送的修改与普通草稿一样只保留在窗口内。
- **重发**：用新的 Agent 连接和截断后的近期历史继续，不把移除的消息、回复或失败尝试带给 Agent。重发被接受后不能再放回旧回合。

## 本机演练

`go run . --timeline-preview`，或用同一参数启动 Windows 预览程序。启动后先展开历史活动，或从「界面检查结果」跳转到活动。发送一条消息后可允许／拒绝审批，允许后可回答问题；工作中可插话或停止，结束后可撤回重编。演练仅用内存，不读写真实会话库，也不会启动本地 Agent。正常启动接真实宿主，不注入模拟 Agent 回复；重启后可从本地历史继续对话。每轮显示实际 Agent，交接成功后显示来源与目标。

真实文本、附件、活动、审批、询问、插话与取消已走[宿主](02-agent-adapter-contract.md)。队列和文件回滚未实现。
