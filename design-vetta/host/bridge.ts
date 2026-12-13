import type { PluginContext, PluginFsApi, PluginUiApi } from "@vetta-org/plugin-sdk";
import { __setPluginHostBridge } from "@vetta-org/plugin-sdk";
import { bytesToBase64 } from "../src/shared/binary";
import { setPluginCtx } from "../src/plugin-context";
import { takePendingDesignPath } from "../src/canvas/design-runtime";
import { basenameOf } from "../src/gallery/gallery-model";
import { attach, locale, openProject, projects, snapshot, subscribe, toast } from "./session";
import { normalize, rpc, watchDirectory } from "./rpc";
import { registerTool } from "./tools";

const method = <T>(name: string) => (...args: unknown[]) => rpc<T>(name, args);
export const fs: PluginFsApi = {
	async readDir(dir) {
		const entries = await rpc<Awaited<ReturnType<PluginFsApi["readDir"]>>>("fs.readDir", [dir]);
		return (entries ?? []).map(entry => ({ ...entry, path: normalize(entry.path) }));
	},
	async listFilesRecursive(...args) {
		const entries = await rpc<Awaited<ReturnType<PluginFsApi["listFilesRecursive"]>>>("fs.listFilesRecursive", args);
		return (entries ?? []).map(entry => ({ ...entry, path: normalize(entry.path), relPath: normalize(entry.relPath) }));
	},
	readFile: method("fs.readFile"), readBinaryFile: method("fs.readBinaryFile"),
	stat: method("fs.stat"), writeFile: method("fs.writeFile"), createDirectory: method("fs.createDirectory"),
	delete: method("fs.delete"), rename: method("fs.rename"), move: method("fs.move"),
	saveAs: method("fs.saveAs"), watchDirectory,
};
const storage = {
	readFile: method<string | null>("storage.readFile"), writeFile: method<void>("storage.writeFile"),
	list: method<string[]>("storage.list"), commit: (ops: { path: string }[]) => Promise.all(ops.map(op => rpc("storage.delete", [op.path]))),
};

// Requests are browser GETs only, with no cookies, origin capabilities,
// redirects, or privileged proxy to local services.
type Request = { url: string; method?: string; responseType?: string; headers?: Record<string, string>; timeoutMs?: number };
async function request(options: Request) {
	const url = new URL(options.url);
	if (url.protocol !== "https:" || (options.method && options.method !== "GET")) throw new Error("HTTPS GET required");
	const response = await fetch(url, {
		headers: options.headers, credentials: "omit", redirect: "error", referrerPolicy: "no-referrer",
		signal: AbortSignal.timeout(Math.min(options.timeoutMs || 15000, 60000)),
	});
	const body = !response.ok ? null : options.responseType === "json" ? await response.json() :
		options.responseType === "base64" ? bytesToBase64(new Uint8Array(await response.arrayBuffer())) : await response.text();
	return { ok: response.ok, status: response.status, headers: Object.fromEntries(response.headers), body };
}

type PickedFile = { name: string; data: string };
async function openFiles(): Promise<PickedFile[]> {
	const input = document.createElement("input");
	input.type = "file";
	input.accept = ".vetd,.vetdz";
	const file = await new Promise<File | null>(resolve => {
		input.oncancel = () => resolve(null);
		input.onchange = () => resolve(input.files?.[0] ?? null);
		input.click();
	});
	if (!file) return [];
	if (file.size > 100 * 1024 * 1024) throw new Error("分享包超过 100 MB");
	return [{ name: file.name, data: bytesToBase64(new Uint8Array(await file.arrayBuffer())) }];
}

const registerShortcutScope: PluginUiApi["registerShortcutScope"] = scope => {
	const handler = (event: KeyboardEvent) => {
		if (event.defaultPrevented || event.isComposing || scope.enabled?.() === false) return;
		const key = (event.ctrlKey || event.metaKey ? "mod+" : "") + (event.altKey ? "alt+" : "") +
			(event.shiftKey ? "shift+" : "") + event.key.toLowerCase();
		for (const binding of typeof scope.bindings === "function" ? scope.bindings() : scope.bindings) {
			if (binding.key !== key) continue;
			if (binding.when === "not-editable" && event.target instanceof HTMLElement &&
				(event.target.isContentEditable || event.target.closest("input,textarea,select"))) return;
			event.preventDefault();
			binding.run(event);
			return;
		}
	};
	window.addEventListener("keydown", handler);
	return { dispose: () => window.removeEventListener("keydown", handler) };
};

// A missing capture provider is permanent for a host lifetime. Let Vetta
// fall back to live frames instead of retrying another native capture for
// each tile. Transient failures retain the upstream scheduler backoff.
let captureAvailable = true;
const capture = {
	async offscreen(args: unknown) {
		if (!captureAvailable) throw new Error("宿主不支持离屏截图");
		try { return await rpc("capture", args); }
		catch (err) {
			if (err instanceof Error && err.message.includes("离屏截图不可用")) captureAvailable = false;
			throw err;
		}
	},
	// MYade's ephemeral native capture surface is already released after each call.
	async releaseOffscreen() {},
};
export function installBridge() {
	const conversation = {
		on(listener: (event: unknown) => void) {
			const emit = () => {
				const { cwd, running } = snapshot();
				listener({ type: "conversation-changed", conversation: { id: cwd, cwd, isStreaming: running } });
			};
			emit();
			return { dispose: subscribe(emit) };
		},
		sendPrompt: attach,
	};
	const ui = {
		notify: ({ message, error }: { message: string; error?: unknown }) => toast(message, error),
		registerShortcutScope,
		isSessionInView: (id: string) => snapshot().cwd === id,
		// vetd_create is bound after its handler returns, before the MCP reply.
		setActivityTabVisible() {}, openActivityTab() {},
		setWorkspaceViewHeader(_: string, detail: unknown) {
			window.dispatchEvent(new CustomEvent("myade:header", { detail }));
		},
		async copyImage(dataUrl: string) {
			const blob = await (await fetch(dataUrl)).blob();
			await navigator.clipboard.write([new ClipboardItem({ [blob.type]: blob })]);
		},
		async openExternal(url: string) {
			const parsed = new URL(url);
			if (parsed.protocol !== "https:" && !(parsed.protocol === "http:" && parsed.hostname === "127.0.0.1")) {
				throw new Error("Unsupported URL");
			}
			window.open(parsed.href, "_blank", "noopener,noreferrer");
		},
	};
	const official = {
		dialog: { openFiles },
		projects: {
			async list() {
				const hidden: string[] = JSON.parse(await storage.readFile("gallery-hidden.json", "utf8") || "[]");
				return {
					workspacePath: snapshot().cwd,
					projects: projects.filter(path => !hidden?.includes(path)).map(path => ({ path, name: basenameOf(path) })),
				};
			},
			async create() {
				if (!snapshot().cwd) throw new Error("请先选择工作区");
				return { path: snapshot().cwd };
			},
			async archive(path: string) {
				const hidden: string[] = JSON.parse(await storage.readFile("gallery-hidden.json", "utf8") || "[]");
				await storage.writeFile("gallery-hidden.json", JSON.stringify([...new Set([...hidden, path])]), "utf8");
				window.dispatchEvent(new Event("myade:archived"));
			},
		},
		sessions: {
			list: async () => [], listRunningCwds: async () => snapshot().running ? [snapshot().cwd] : [],
		},
		navigation: {
			async open({ cwd }: { cwd: string }) {
				const path = takePendingDesignPath(cwd);
				if (path) await openProject(cwd, path);
			},
		},
		shell: { showItemInFolder: (path: string) => rpc("reveal", { path }) },
	};
	const context = {
		fs, storage, conversation, official, ui, network: { request },
		agent: { registerTool }, get capture() { return captureAvailable ? capture : undefined; },
		i18n: { locale }, plugin: { iconUrl: new URL("../icon.png", import.meta.url).href },
	} as unknown as PluginContext;
	__setPluginHostBridge({
		conversation: context.conversation, useLocale: () => locale,
		useActiveConversation: () => ({ id: snapshot().cwd, cwd: snapshot().cwd, isStreaming: snapshot().running, model: null, sessionPath: null }),
		useConversationMessages: () => [], usePromptAttachment: () => null,
		useSidebarState: () => ({ visible: true, collapsed: false, narrow: false }), ModelPicker: () => null,
	} as Parameters<typeof __setPluginHostBridge>[0]);
	setPluginCtx(context);
	return context;
}
