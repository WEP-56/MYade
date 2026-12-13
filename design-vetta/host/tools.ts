import type { PluginAgentToolRegistration, PluginContext } from "@vetta-org/plugin-sdk";
import { scaffoldDesign } from "../src/vetd/scaffold";
import { registerDesignTools } from "../src/tools";
import { getPluginCtx } from "../src/plugin-context";
import { commitHistory } from "../src/history/history-client";
import { notifyHistoryChanged } from "../src/history/history-events";
import { readPeekState } from "../src/history/peek";
import { importDesignPackage } from "../src/gallery/gallery-actions";
import { loadProjects, openProject, select, setSurface, snapshot, streaming, toast, trustLocal, type Projects } from "./session";
import { schemaWithSkill, skill } from "./skill";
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
	if (call.name === "vetd_status" && input.skill !== undefined) {
		return { content: [{ type: "text", text: JSON.stringify(await skill(input.skill)) }] };
	}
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
	const text = JSON.stringify(result) ?? "null";
	const note = text.includes("vetd_install")
		? "MYade does not support vetd_install. Use installed fonts and dependencies only; never run install commands on behalf of the design.\n"
		: "";
	return { content: [{ type: "text", text: note ? JSON.stringify({ ...output, myade: note }) : text }], isError: output?.ok === false };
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
	if (call.name === "$surface") {
		setSurface(args.surface);
	} else if (call.name === "$projects") {
		loadProjects(args as Projects);
	} else if (call.name === "$open") {
		const cwd = normalize(call.cwd || snapshot().cwd);
		const path = normalize(String(args.path));
		const stat = await getPluginCtx().fs.stat(path) as { isDirectory: boolean; size: number } | null;
		if (!stat) throw new Error("找不到设计文件");
		if (stat.isDirectory) return openProject(cwd, path);
		if (stat.size > 64 * 1024 * 1024) throw new Error("分享包超过 64 MiB，请从设计库导入");
		const { data } = await getPluginCtx().fs.readBinaryFile(path);
		const design = await importDesignPackage(path.split("/").pop()!, Uint8Array.from(atob(data), c => c.charCodeAt(0)));
		await select(design.cwd, design.vetdPath);
	} else if (call.name === "$turn" && normalize(call.cwd) === snapshot().cwd) {
		streaming(!!args.running);
		await saveVersion(args.running ? "手动修改" : "Agent 修改", true);
	}
}

// This event only comes from the confirmed native "Create in workspace"
// action. Agent calls use the separately authorized vetd_create handler.
export async function createFromDock(call: Call) {
	const { cwd, path, surface } = snapshot();
	if (surface !== "dock" || !cwd || normalize(call.cwd) !== cwd || normalize(String(call.arguments.cwd)) !== cwd) {
		throw new Error("工作区已切换，请在当前工作区重新打开设计。");
	}
	if (path) return { path, cwd };
	const entries = await getPluginCtx().fs.readDir(cwd);
	if (entries.some(e => e.isDirectory && e.name.toLowerCase().endsWith(".vetd"))) {
		throw new Error("工作区已有设计，请从列表打开。");
	}
	if (snapshot().cwd !== cwd || snapshot().path || snapshot().surface !== "dock") {
		throw new Error("设计目标已改变，请重新打开。");
	}
	const result = await scaffoldDesign(getPluginCtx().fs, cwd, "design");
	trustLocal(result.vetdPath);
	await select(cwd, result.vetdPath, call.id);
	return { path: result.vetdPath, cwd };
}
export async function dispatch(call: Call) {
	if (call.name.startsWith("$") && call.name !== "$new") return onEvent(call);
	let result;
	try { result = call.name === "$new" ? await createFromDock(call) : await run(call); }
	catch (err) {
		if (!call.id) throw err;
		await rpc("tools.resolve", { id: call.id, error: err instanceof Error ? err.message : String(err) });
		return;
	}
	if (call.id) await rpc("tools.resolve", { id: call.id, result });
}

export async function serve(ctx: PluginContext) {
	registerDesignTools(ctx);
	const inventory = [...tools.values()].map(t => ({
		name: t.name,
		description: t.description + (t.name === "vetd_create" || t.name === "vetd_status"
			? ' Read the design guide via vetd_status({skill:"SKILL.md"}); {skill:"index"} lists its references. MYade does not provide vetd_install.'
			: ""),
		inputSchema: t.name === "vetd_status" ? schemaWithSkill(t.parameters) : t.parameters,
	}));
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
