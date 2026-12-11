# 外部实现参考（不参与构建）

`paseo/` 是 `getpaseo/paseo` 的浅克隆、稀疏工作树，参考提交 `83dbccec44ef9daa245c25865323eac8f4583464`。仅保留许可证、README、provider 设计与说明、server agent 实现及 plugin server SDK；不安装 npm 依赖，不启动 daemon，不把上游代码加入 MYade 源码。通过根目录 `.gitignore` 排除该独立 checkout；空工作区需要时可重新生成。

```powershell
# 从 MYade 根目录执行；仅适用于目录尚不存在的情况。
git clone --depth 1 --filter=blob:none --sparse https://github.com/getpaseo/paseo.git example/paseo
git -C example/paseo fetch --depth 1 origin 83dbccec44ef9daa245c25865323eac8f4583464
git -C example/paseo checkout --detach 83dbccec44ef9daa245c25865323eac8f4583464
git -C example/paseo sparse-checkout set --no-cone '/LICENSE' '/README.md' '/docs/providers.md' '/docs/custom-providers.md' '/public-docs/plugins/providers.md' '/packages/plugin/src/server/' '/packages/server/src/server/agent/'
```

建议从 `docs/providers.md` 看 provider 边界，`packages/server/src/server/agent/agent-sdk-types.ts` 看协议中立类型，再看 `runtime-mcp-config.ts` 与 `providers/codex/`。MYade 接口以 [接入契约](../docs/02-agent-adapter-contract.md) 为准。

聊天时间线所用的前端参考文件见 [聊天时间线与交互](../docs/04-chat-timeline.md)。不必扩展稀疏工作树，可用 `git -C example/paseo show HEAD:<上游相对路径>` 查看锁定提交的单个文件。
