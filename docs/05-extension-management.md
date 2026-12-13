# MCP 和 Skills

左栏「用量统计」下方有两个独立入口。两页只在打开、手动刷新或操作完成后读取配置，不启动后台扫描。

## MCP

- 本机清单区分 Agent 原生配置和 MYade 管理的配置。原生条目是只读来源；手动新增或从 JSON 导入后，检查命令、参数或远程地址，再选工作区和目标 Agent。没有目标的配置不会启动。
- 管理配置按会话交给所选 Agent，由各自的适配器翻译；不去覆盖原生 MCP 配置文件。已经在跑的回合不受影响，变更从下一次连接生效。
- 可以使用本地 stdio、Streamable HTTP，以及适配器支持时的旧式 SSE。旧式 SSE 仅在 Claude Code 和声明该能力的 Antigravity 中启用。Antigravity 的 HTTP 支持也以 ACP 握手为准。
- 在线查找仅在点击后查询[公共 MCP Registry](https://registry.modelcontextprotocol.io/)。只发送输入的关键字，不发送工作区路径、已有配置或凭据。选用可支持的远程条目会打开草稿，不会自动下载、运行命令或启用服务。目录收录不是安全审查，启用前仍应核对发布方和权限。
- 本机环境变量可通过 `${变量名}` 供托管配置的环境值和请求头在运行时读取。不要把密码放在命令、参数或 URL 里。MYade 不托管 OAuth 凭据；登录流程由各 Agent 处理。

## Skills

导入本机技能目录或 `SKILL.md`，按工作区和 Agent 查看本机清单。复制到对应的原生技能目录前需要明确选择目标并确认。原生目录有冲突时保留原文件，不静默覆盖。某些 Agent 共用技能目录，所以一次同步可能被多个 Agent 发现。第三方技能可能包含指令和脚本，应在同步前核对来源；MYade 不会替用户执行它们。

参考实现：[Paseo 的管理工具和按 Provider 的策略](https://github.com/getpaseo/paseo/blob/main/public-docs/mcp.md)、[Kettu 的插件与 MCP/Skills 界面](https://github.com/KettuAI/Kettu)。
