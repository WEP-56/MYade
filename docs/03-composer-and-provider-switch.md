# 聊天输入框与 Provider 切换边界

状态：交互原型。参考的是 `example/paseo` 的固定提交 `83dbccec44ef9daa245c25865323eac8f4583464`，不复制其 UI 实现、依赖或协议，也不代表本地 Agent 已接通。

## 聊天输入框

保留 MYade 已有的 composer 外观：无硬边框、圆角浮层、柔和阴影、左侧附件和配置 pill、右侧圆形发送键。新建会话时工作区目录条在输入框上方；创建后切换为会话 composer，模型、思考和权限仍可在输入框下方修改。Enter 发送／确认本地记录，Shift+Enter 换行。输入区固定高度，多行内容在框内滚动。

- 工具栏顺序：附件 → Agent／模型／思考强度 → 权限 → 上下文圆环 → 发送。按聊天栏实际可用宽度缩短标签，再把权限收到模型弹层，最后隐藏圆环；最窄时只保留附件、模型入口和发送，工具栏始终单行。
- 模型弹层按 Agent → 模型 → 思考强度分栏，可搜索当前 Agent 的模型；选项带当前值标记。权限收起后可在弹层底部调整。
- 本地文件作为路径引用保存，不读取或上传文件内容；画布可作为附件引用。离线原型不伪造用量或运行状态：圆环显示「暂无统计」，不显示无实际作用的停止键。

Paseo 的 composer 不只是 textarea。后续能力应围绕一份编辑器状态渐进增加，不要塞进纯文本拼接逻辑：

- slash 命令：光标处键入 `/` 后展示可筛选的命令建议；命令需先解析为本地结构化 action，再决定是否转为 Agent prompt。未知命令不得静默丢失或被执行。
- 引用／提及：用有类型的引用实体（文件、路径、会话或后续支持的对象）与文本草稿分开保存；渲染为 pill，移除和编辑均不破坏其余草稿。送出时再构造规范消息。
- 自动补全：候选列表随当前光标 token 更新；上下键选择、Enter 接受、Escape 关闭，不能抢占普通文本编辑和输入法按键。
- 附件和画布引用复用同一消息草稿模型，但不得把展示标签当成本机路径或权限凭证。

## 会话配置

Agent、模型、思考强度、权限是会话配置，不应只在创建向导中出现。活跃会话可以编辑；配置变更应保存到该 MYade 会话，下一次回合使用。UI 只显示对应 adapter/会话实际支持的能力；当前页面仍是离线原型，这些选择只更新本地记录，不声称修改了运行中的 Agent。

## 更换 Agent / provider

不能把更换 Agent 实现为 `Conversation.AgentID = ...`：原 provider 的原生 session/thread、运行状态与上下文不会因改 ID 自动迁移。

Paseo 在所参考提交中有专门的 `switchAgentProvider` 与 `startProviderSwitchTurn` 流程。它会从源会话提取配置和上下文、建立目标 provider session、构造交接内容，再提交切换并让目标开始首轮；还有并发预留、忙碌检查和切换失败后的专门语义。见：

- `packages/server/src/server/agent/agent-manager.ts`：`switchAgentProvider`、`switchAgentProviderUnlocked`
- `packages/server/src/server/agent/provider-switch-turn.ts`：`startProviderSwitchTurn`
- `packages/app/src/composer/provider-switch/`：前端切换状态

MYade 将来若做中途换 Agent，应由宿主提供显式的 switch/handoff 能力，处理运行中会话、上下文摘要/转译、目标 session 创建失败、切换已提交但首轮失败、消息归属和用户确认。adapter 不支持 handoff 时禁用该动作或新建独立会话，不伪装成无缝续接。当前会话在模型弹层中标出并锁定 Agent；只有新建草稿可以切换。

## MYade 实施顺序

1. 已完成：恢复悬浮 composer 视觉；创建后可编辑模型、思考、权限并写回本地会话元数据；Agent 在活跃会话中锁定；三栏选择器与单行响应式工具栏已接入。
2. 下一步：把文本、附件、引用和 slash completion 收敛为有类型的草稿与提交模型，再逐项实现建议 UI 和键盘语义。
3. 之后：根据 adapter 能力声明接通真实会话配置更新；单独设计并测试 provider handoff，不把它混进 slash command 或普通 Agent 选择器。
