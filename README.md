# MYade

MYade 是用 Go 和 MyGo 构建的原生桌面编程工作台。你可以按项目管理本机 AI 编程助手的会话，在对话中查看工具调用和审批请求，点击文件引用就能在右侧预览代码。

右侧工作区还可以打开终端、浏览目录、逐个展开 Git 差异，并暂存和提交修改。点击会话里的网址，或在右栏浏览器输入 `localhost:5173` 这样的地址，即可预览网页。按 Ctrl+L 选择地址、Enter 跳转、Esc 还原，Ctrl+R 刷新（macOS 用 ⌘ 代替 Ctrl）。Windows 内嵌预览需要 WebView2 运行时。

设计从聊天右栏开始：选好工作区后，打开「设计」，确认在该目录中创建工程，就可以在对话中和 Agent 一起设计。也可以打开或导入 Open Vetta 的 `.vetd/`、`.vetdz`。左侧「设计」仅用于管理本地项目和大屏查看。设计预览使用本机 Node.js 和 npm；详见[设计画布文档](design-vetta/README.md)。

**Intelligent UI**：Agent 可通过内置 MCP 直接生成同一会话中的原生图表、表格和可交互表单。支持五家 Agent、局部交互、历史恢复与独立开关；[查看协议与示例](docs/INTELLIGENT-UI.md)。

## 本地运行

安装 Go 1.27.3 或更高版本，在项目根目录运行 `go run .`。使用前请安装并配置所需的编程助手。Claude Code 还需先[构建 SDK 桥接程序](docs/02-agent-adapter-contract.md#4-构建与验证)。

想先看看会话界面，可以运行 `go run . --timeline-preview` 离线体验。

## 致谢

感谢 [Paseo](https://github.com/getpaseo/paseo) 为多助手接入和会话管理提供参考，也感谢 [Kettu](https://github.com/KettuAI/Kettu) 在会话时间线、工具活动和交互设计上带来的启发。

## 许可

MYade 采用 [Apache License 2.0](LICENSE)。第三方内容详见[来源与许可说明](THIRD_PARTY_NOTICES.md)。
