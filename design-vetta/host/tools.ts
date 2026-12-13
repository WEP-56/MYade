import type { PluginAgentToolRegistration, PluginContext } from "@vetta-org/plugin-sdk";
import { registerDesignTools } from "../src/tools";
import { getPluginCtx } from "../src/plugin-context";
import { commitHistory } from "../src/history/history-client";
import { notifyHistoryChanged } from "../src/history/history-events";
import { readPeekState } from "../src/history/peek";
import { importDesignPackage } from "../src/gallery/gallery-actions";
import { loadProjects, openProject, select, snapshot, streaming, toast, trustLocal, type Projects } from "./session";
import { normalize, pause, rpc } from "./rpc";

const tools = new Map<string, PluginAgentToolRegistration>();
export function registerTool(tool: PluginAgentToolRegistration) {
	// Neither untrusted bundles nor MCP callers may install arbitrary packages.
	if (tool.name && tool.name !== "vetd_install") tools.set(tool.name, tool);
}
type Call = { id: string; name: string; cwd: string; arguments: Record<string, unknown> };
async function run(call: Call) {
	const { cwd, path } = snapshot();
	const tool = tools.get(call.name);
	if (!tool?.handler || normalize(call.cwd) !== cwd) throw new Error("Design tool or workspace is no longer active.");
	const input = { ...call.arguments };
	if (call.name !== "vetd_create" && call.name !== "vetd_sizes") {
		if (!path) throw new Error("Open a design in MYade first.");
		if (input.design !== undefined && ![path, path.slice(cwd.length + 1)].includes(normalize(String(input.design)).replace(/^\.\//, ""))) {
			throw new Error("Only the currently selected design can be accessed.");
		}
		input.design = path;
	}
	const result = await tool.handler({
		host: getPluginCtx(), session: { id: cwd, cwd },
		trigger: { kind: "tool-call", timestamp: Date.now(), toolCallId: call.id, toolId: tool.id, toolName: tool.name, input },
		actions: { tools: { enable() {} } },
	} as unknown as Parameters<typeof tool.handler>[0]);
	const output = result as { ok?: boolean; vetdPath?: string };
	if (call.name === "vetd_create" && output?.ok && output.vetdPath && snapshot().cwd === cwd) {
		trustLocal(output.vetdPath);
		await select(cwd, output.vetdPath, call.id);
	}
	return { content: [{ type: "text", text: JSON.stringify(result) ?? "null" }], isError: output?.ok === false };
}

export async function saveVersion(title: string, automatic = false) {
	const { path } = snapshot();
	if (!path) return;
	const ctx = getPluginCtx();
	if (await readPeekState(ctx, path)) {
		if (!automatic) toast("正在查看历史版本，请先回到最新版本。");
		return;
	}
	const commit = await commitHistory(ctx, path, title, { skipManifestOnly: automatic });
	if (commit) notifyHistoryChanged(path);
	if (!automatic) toast(commit ? "版本已保存" : "没有新的改动");
}

async function onEvent(call: Call) {
	const args = call.arguments;
	if (call.name === "$projects") {
		loadProjects(args as Projects);
	} else if (call.name === "$open") {
		const cwd = normalize(call.cwd || snapshot().cwd);
		const path = normalize(String(args.path));
		const stat = await getPluginCtx().fs.stat(path) as { isDirectory: boolean; size: number } | null;
		if (!stat) throw new Error("找不到设计文件");
		if (stat.isDirectory) return openProject(cwd, path);
		if (stat.size > 100 * 1024 * 1024) throw new Error("分享包超过 100 MB");
		const { data } = await getPluginCtx().fs.readBinaryFile(path);
		const design = await importDesignPackage(path.split("/").pop()!, Uint8Array.from(atob(data), c => c.charCodeAt(0)));
		await select(design.cwd, design.vetdPath);
	} else if (call.name === "$turn" && normalize(call.cwd) === snapshot().cwd) {
		streaming(!!args.running);
		await saveVersion(args.running ? "手动修改" : "Agent 修改", true);
	}
}

async function dispatch(call: Call) {
	if (call.name.startsWith("$")) return onEvent(call);
	let result;
	try { result = await run(call); }
	catch (err) {
		await rpc("tools.resolve", { id: call.id, error: err instanceof Error ? err.message : String(err) });
		return;
	}
	await rpc("tools.resolve", { id: call.id, result });
}

export async function serve(ctx: PluginContext) {
	registerDesignTools(ctx);
	const inventory = [...tools.values()].map(t => ({ name: t.name, description: t.description, inputSchema: t.parameters }));
	let registered = false;
	while (true) {
		try {
			if (!registered) {
				await rpc("tools.register", inventory);
				registered = true;
			}
			const call = await rpc<Call | null>("tools.next");
			if (call) await dispatch(call).catch(err => toast("设计操作未完成", err));
		} catch (err) {
			if (!registered) toast("设计工具暂时不可用", err);
			await pause(2500);
		}
	}
}
