# 聊天时间线与交互

## 复用 Paseo 的规则

参考 `example/paseo` 锁定的 `83dbccec44ef9daa245c25865323eac8f4583464`，移植行为，不引入 React Native、Paseo daemon 或新的 UI 依赖：

| 行为 | 上游参考 | MYade 落点 |
| --- | --- | --- |
| 连续工具活动合并，以首条事件 ID 作摘要锚点；按类别计数，展开保留原顺序 | `packages/app/src/tool-calls/detail-level/grouping.ts`、`overview/model.ts` | `internal/app/timeline_projection.go` |
| 审批、询问用独立组件；正文和结果卡保留在时间线 | `packages/app/src/tool-calls/detail-level/projection.ts`、`packages/app/src/components/question-form-card.tsx` | `internal/app/timeline.go` |
| 跳转到隐藏项时先展开；历史阅读不跟随最新输出 | `packages/app/src/agent-stream/prompt-jump-settle.ts`、`bottom-anchor-controller.ts` | MyGo 的 `ScrollIntoView`、`TrackScroll` |
| 重编恢复输入，不能覆盖已有草稿 | `packages/app/src/components/rewind/composer-restore.tsx` | `internal/app/live.go`、`internal/app/timeline_actions.go` |
| 插话送给当前回合，不用停止＋新发来模拟 | `packages/app/e2e/browser/composer-queue.spec.ts` 的 steer 用例 | `internal/app/timeline_actions.go` |

按 MYade 截图约定，不默认收起整轮：只收纳连续活动，正文、通知、审批、询问、卡片和插话都会分隔活动组。正文和详情可拖选并用 `Ctrl+C` 复制；消息与正文还有整段复制按钮。

## 宿主接线边界

- Adapter 按[接入契约](02-agent-adapter-contract.md)归一化协议；宿主负责会话／回合标识、生命周期和能力检查。UI 的 `data.Turn` / `TimelineEntry` 只描述展示快照，同一回合的条目 ID 稳定，顺序由宿主提供，展开态和滚动位置由视图管理。
- 审批、询问以会话、回合和请求 ID 定位，由宿主校验仍待处理；选项传不透明 ID，不解析按钮文案。停止后不能再提交已失效的请求。卡片只能按 `JumpTo` 定位同回合条目，不执行或打开正文里的命令、链接或路径。
- 当前重编只支持最近一个已结束的用户回合。进入编辑或取消不改变历史；确认重发才替换最后一轮。此原型不回滚文件。真实接线时必须由宿主确认 provider 的对话撤回能力和操作结果，再更新历史。
- 「调整方向」和「停止本轮」是不同动作。插话在当前回合按发送位置显示，复用右侧普通用户气泡和时间、复制操作。仅等待确认或发送失败时在气泡下方提示。交接与重启恢复只引用已确认的补充内容。带附件的方向补充暂不提交，保留草稿。

## 本机演练

`go run . --timeline-preview`，或用同一参数启动 Windows 预览程序。启动后先展开历史活动，或从「界面检查结果」跳转到活动。发送一条消息后可允许／拒绝审批，允许后可回答问题；工作中可插话或停止，结束后可撤回重编。演练仅用内存，不读写真实会话库，也不会启动本地 Agent。正常启动接真实宿主，不注入模拟 Agent 回复；重启后可从本地历史继续对话。每轮显示实际 Agent，交接成功后显示来源与目标。

图片粘贴、Agent 文件引用及展示留到附件专项。真实文本、活动、审批、询问、插话与取消已走[宿主](02-agent-adapter-contract.md)。撤回仅供离线演练。队列和文件回滚未实现。
