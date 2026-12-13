import { __ActivityTabContext, __PluginI18nContext } from "@vetta-org/plugin-sdk";
import { lazy, Suspense, useEffect, useLayoutEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import zh from "../locales/zh.json";
import en from "../locales/en.json";
import { GalleryView } from "../src/gallery/GalleryView";
import { installBridge } from "./bridge";
import { rpc } from "./rpc";
import { serve, saveVersion } from "./tools";
import { loadProjects, locale, select, snapshot, subscribe, toast, attach, openProject, trustLocal, type Projects } from "./session";
import "./theme.css";

const Canvas = lazy(async () => ({ default: (await import("../src/canvas/CanvasTab")).CanvasTab }));
const Mockup = lazy(async () => ({ default: (await import("../src/mockup/ExportMockupDialog")).ExportMockupDialog }));
const catalogs = { locales: { zh, en }, defaultLocale: "zh" };
document.documentElement.dataset.mode = new URLSearchParams(location.search).get("theme") === "dark" ? "dark" : "light";
document.documentElement.lang = locale;
const ctx = installBridge();
const root = createRoot(document.getElementById("root")!);
type Trust = { name: string; resolve: (ok: boolean) => void };
type Header = { left: ReactNode; right: ReactNode };
function App() {
	const state = useSyncExternalStore(subscribe, snapshot);
	const dock = state.surface === "dock";
	const [header, setHeader] = useState<Header | null>(null);
	const [trust, setTrust] = useState<Trust | null>(null);
	const [notice, setNotice] = useState("");
	const [about, setAbout] = useState("");
	const [archived, setArchived] = useState(false);
	const [revision, refresh] = useState(0);
	useEffect(() => {
		function read() {
			void rpc<string | null>("storage.readFile", ["gallery-hidden.json", "utf8"])
				.then(value => setArchived(JSON.parse(value || "[]").length > 0)).catch(() => {});
		}
		read();
		window.addEventListener("myade:archived", read);
		return () => window.removeEventListener("myade:archived", read);
	}, []);
	async function restore() {
		await rpc("storage.writeFile", ["gallery-hidden.json", "[]", "utf8"]);
		setArchived(false);
		refresh(count => count + 1);
	}
	useLayoutEffect(() => {
		let timer = 0;
		function show(ev: Event) {
			window.clearTimeout(timer);
			setNotice((ev as CustomEvent).detail);
			timer = window.setTimeout(() => setNotice(""), 6000);
		}
		function ask(ev: Event) {
			setTrust(current => {
				if (current) { (ev as CustomEvent).detail.resolve(false); return current; }
				return (ev as CustomEvent).detail;
			});
		}
		function bar(ev: Event) { setHeader((ev as CustomEvent).detail); }
		window.addEventListener("myade:header", bar);
		window.addEventListener("myade:message", show);
		window.addEventListener("myade:trust", ask);
		return () => {
			window.removeEventListener("myade:header", bar);
			window.removeEventListener("myade:message", show);
			window.removeEventListener("myade:trust", ask);
			window.clearTimeout(timer);
		};
	}, []);
	useEffect(() => { void serve(ctx).catch(e => toast("设计工具不可用", e)); }, []);
	const attempt = (p: Promise<unknown>) => void p.catch(err => toast("操作未完成", err));
	const respond = (yes: boolean) => { trust?.resolve(yes); setTrust(null); };
	const btn = "rounded-md px-2 py-1 text-xs text-muted-foreground transition hover:bg-accent hover:text-foreground";
	const licenses = async () => {
		const texts = await Promise.all(["LICENSE", "NOTICE", "THIRD_PARTY.txt"].map(name => fetch("./" + name).then(r => r.text())));
		setAbout(texts.join("\n\n"));
	};
	return <__PluginI18nContext.Provider value={catalogs}>
		<div data-surface={state.surface} className="flex h-full min-w-0 flex-col">
			{state.path ? <div className="myade-design-bar flex h-9 shrink-0 items-center gap-1 border-b border-border px-2">
				<button className={btn} onClick={() => attempt(select(state.cwd))}>{dock ? "‹ 设计稿" : "‹ 设计库"}</button>
				<div className="min-w-0 flex-1 truncate px-2 text-xs text-muted-foreground" title={state.path}>{state.path.split("/").pop()}</div>
				<button className={btn} onClick={() => attempt(saveVersion("手动保存"))}>保存版本</button>
				<button className={btn} onClick={() => attempt(attach("请参考当前设计，"))}>引用到对话 ↗</button>
			</div> : header?.left ? <div className="flex h-12 shrink-0 items-center justify-between px-4">{header.left}{header.right}</div> : null}
			<div className="relative min-h-0 flex-1">
			{!state.cwd ? <div className="grid h-full place-items-center text-muted-foreground">请先选择工作区</div> :
				state.path ?
				<__ActivityTabContext.Provider value={{ cwd: state.cwd, active: true }}>
					<Suspense fallback={<div className="grid h-full place-items-center">正在载入画布…</div>}>
						<Canvas key={state.cwd} binding={{
							current: state.path,
							open(path, local) {
								if (local) trustLocal(path);
								attempt(openProject(state.cwd, path));
							},
						}}/><Mockup/>
					</Suspense>
				</__ActivityTabContext.Provider> :
				<GalleryView dockCwd={dock ? state.cwd : undefined} key={state.surface + ":" + state.generation + ":" + revision}/>}
			{!dock && !state.path && archived && <button className={btn + " absolute bottom-2 right-36 z-30 bg-card/95 shadow-sm"}
				onClick={() => attempt(restore())}>显示已归档项目</button>}
			{!dock && !state.path && <button className={btn + " absolute bottom-2 right-4 z-30 bg-card/95 shadow-sm"}
				onClick={() => attempt(licenses())} title="开源许可">Open Vetta · 许可</button>}
			</div>
			{notice && <button className="fixed bottom-6 left-1/2 z-[3100] max-w-[80%] -translate-x-1/2 rounded-xl border border-border bg-popover px-4 py-2 text-left text-sm shadow-lg" onClick={() => setNotice("")}>{notice}</button>}
			{trust && <div className="fixed inset-0 z-[3000] grid place-items-center bg-black/40 p-5">
				<section role="alertdialog" aria-label="确认信任设计" className="w-full max-w-md rounded-2xl border border-border bg-popover p-6 shadow-lg">
					<h2 className="text-base font-semibold">信任并打开这份设计？</h2>
					<p className="my-3 break-all rounded-md bg-muted p-2 text-sm">{trust.name}</p>
					<p className="text-sm leading-relaxed text-muted-foreground">预览和导出会使用本机 Node.js 构建设计并运行其中的页面代码。仅打开来源可信的工程。首次预览会下载内置引擎的锁定依赖，不会自动安装设计包声明的依赖。</p>
					<div className="mt-5 flex justify-end gap-3">
						<button className={btn} autoFocus onClick={() => respond(false)}>取消</button>
						<button className="rounded-md bg-primary px-3 py-1.5 text-sm text-primary-foreground" onClick={() => respond(true)}>信任并打开</button>
					</div>
				</section>
			</div>}
			{about && <div className="fixed inset-0 z-[3000] grid place-items-center bg-black/40 p-4" onClick={() => setAbout("")}>
				<section className="max-h-[80vh] w-full max-w-2xl overflow-auto rounded-xl bg-popover p-5 shadow-lg" onClick={e => e.stopPropagation()}>
					<button className={btn + " float-right"} onClick={() => setAbout("")}>关闭</button>
					<h2 className="mb-3 text-base font-semibold">Open Vetta · 9a3a628 · MYade 适配</h2>
					<pre className="whitespace-pre-wrap text-xs">{about}</pre>
				</section>
			</div>}
		</div>
	</__PluginI18nContext.Provider>;
}
rpc<Projects>("projects").then(data => { loadProjects(data); root.render(<App/>); })
	.catch(err => root.render(<p className="p-4">无法连接设计服务：{String(err)}</p>));
