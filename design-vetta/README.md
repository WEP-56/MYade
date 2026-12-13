# MYade 设计画布

这里移植了 [Open Vetta 的设计插件](https://github.com/openvetta/open-vetta/tree/9a3a628400600086ce25e1090dbfc3f1fc9db6fe/packages/plugins/presets/vetta-ui-design)（`9a3a628400600086ce25e1090dbfc3f1fc9db6fe`），并未嵌入 Open Vetta 桌面应用、Electron 或 Node.js。上游许可见 [LICENSE](LICENSE)、[NOTICE](NOTICE)，所用第三方素材及库的声明见 [THIRD_PARTY.txt](THIRD_PARTY.txt)，安装后的设计库右下角也可查看。上游工程保留了自身的命名及注释；MYade 的入口不是 `src/index.tsx`。

## 使用

- 选本地工作区，在会话右侧打开「设计画布」。没有工程时，确认后在该目录创建 `design.vetd/` 并为这个工作区启用设计工具；取消不会创建文件或授权。
- 已有设计直接打开，也可以在右栏导入原来的 `.vetdz`。导入的源码须经信任确认才会运行预览。若该工作区此前没有授权，可在右栏启用设计 MCP。Codex 第一次成功连接会显示确认的工具数量。
- 左栏「设计」只列出本地设计工程。右栏「大屏查看」和左栏「在右侧编辑」打开的是同一画布，不复制设计或历史。首次预览需系统 Node.js 和 npm。

## 本地开发

仓库跟踪 `dist/` 和 `history-runner/dist/runner.mjs`，只改 Go 时不用重构前端。若修改了设计插件，在此目录运行：

```sh
npm ci --ignore-scripts --no-audit --no-fund
npm run check
npm run build
npm test -- --maxWorkers=5
```

使用自带 npm 的 Node.js 22.12+ 或 20.19.x（Vite 7）。`npm run build` 先构建独立的 Git 对象历史 runner，再生成相对路径的画布与画廊。提交源码和两处生成物；不要在 `engine/` 提交安装依赖。`assets.go` 把三个入口分开嵌入 Go 二进制。运行时只由 MYade 安装锁定的引擎依赖，不在设计工程运行安装命令。首次预览需要 npm 网络或缓存。

## 移植边界

- `host/main.tsx` 加载原版 GalleryView、CanvasTab、ExportMockupDialog 及发布版 Vetta SDK 的 React 上下文。新建在当前工作区直接创建同名 `.vetd/`，而不是创建另一个 Vetta 工作区。导入 `.vetdz` 或旧版同名 zip 包保留其设计源码和可用历史。归档仅从设计库隐藏项目。
- 右栏（`?surface=dock`）只列当前工作区顶层设计，独立页（`gallery`）管理所有本地工程。宿主通过 `$surface` 在两者间移动同一个编辑器。空工作区在原生界面确认后，`$new` 再次检查工作区、已有目录与当前画布，用原版脚手架创建 `design.vetd/`，并在 `active` 绑定成功后答复，不再弹出二次向导。
- `host/bridge.ts`、`host/session.ts` 和 `host/rpc.ts` 把插件文件、通知、会话及截图 API 转交给 MYade 宿主。所有目录监听合用一个可取消的等待请求。会话交接只填入草稿，不自动发送。用户确认信任后才构建外部设计；设计预览位于独立源。打开或刷新设计库、画布均不请求在线风格目录。工具主动发起的图片检索仍受浏览器网络及 CORS 限制，未捆绑远程模板。
- `vite.config.ts` 仅在生产画布中把原版引擎管理和历史执行模块替换为 `host/engine.ts`、`host/history.ts`。渲染器不能运行 shell。Vite 提供 frame HMR，`.history` 使用上游 Node runner，不写入项目的 Git 历史。
- `host/tools.ts` 注册十个原版 `vetd_*` 处理器，由 MYade 会话 MCP 进行授权和调度。未开放 `vetd_install`，需自行审查第三方依赖。通过 `vetd_status` 的可选 `skill` 字段按需读取内置文档：`index` 枚举条目，`SKILL.md` 读取主指南，也可读取列表中的单篇参考资料。不会尝试读取本机任意文档。
- 原版离屏位图依赖 MYade 的 Windows 原生截图回调。普通浏览器或没有该能力的宿主只能回退至有限数量的活动 iframe，不能据此验证 Windows 的图像质量。
