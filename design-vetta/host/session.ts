import { setDisplayedConversation, setPendingDesignPath } from "../src/canvas/design-runtime";
import { rememberSessionDesign } from "../src/vetd/design-target";
import { normalize, rpc } from "./rpc";

export type Projects = { cwd: string; projects: string[] };
export type Surface = "dock" | "gallery";
export type Session = { surface: Surface; cwd: string; path: string; running: boolean; generation: number };
export let projects: string[] = [];
let state: Session = { surface: new URLSearchParams(location.search).get("surface") === "dock" ? "dock" : "gallery", cwd: "", path: "", running: false, generation: 0 };
export const snapshot = () => state;
const listeners = new Set<() => void>();
export function subscribe(fn: () => void) {
	listeners.add(fn);
	return () => { listeners.delete(fn); };
}

function update(next: Partial<Session>) {
	state = { ...state, ...next };
	setDisplayedConversation(state.cwd ? { id: state.cwd, cwd: state.cwd } : null);
	for (const fn of listeners) fn();
}

export function loadProjects(data: Projects) {
	projects = (data.projects ?? []).map(normalize);
	const cwd = normalize(data.cwd || projects[0] || "");
	if (cwd && !projects.includes(cwd)) projects.unshift(cwd);
	update({ cwd, ...(cwd !== state.cwd ? { path: "", running: false } : {}), generation: state.generation + 1 });
}
// Moving the same native WebView does not release the canvas or its MCP binding.
export function setSurface(value: unknown) {
	if ((value === "dock" || value === "gallery") && value !== state.surface) update({ surface: value });
}
export function streaming(running: boolean) { update({ running }); }
export const locale = new URLSearchParams(location.search).get("locale")?.startsWith("en") ? "en" : "zh";
export function toast(message: string, error?: unknown) {
	window.dispatchEvent(new CustomEvent("myade:message", {
		detail: error ? message + " · " + (error instanceof Error ? error.message : String(error)) : message,
	}));
}
export function confirmSource(name: string): Promise<boolean> {
	return new Promise(resolve => window.dispatchEvent(new CustomEvent("myade:trust", { detail: { name, resolve } })));
}

const trusted = new Set<string>();
export function trustLocal(path: string) { trusted.add(normalize(path)); }
export async function acceptSource(path: string) {
	if (trusted.has(normalize(path))) return true;
	if (!(await confirmSource(path))) return false;
	trustLocal(path);
	return true;
}

// Serialize selection changes, and never switch the native binding by a
// stale callback after the native workspace selector has been used.
let pending = Promise.resolve();
export function select(cwd: string, path = "", toolId?: string) {
	cwd = normalize(cwd);
	path = normalize(path);
	const generation = state.generation;
	const run = async () => {
		if (generation !== state.generation || !projects.includes(cwd)) throw new Error("工作区已切换");
		if (path && !trusted.has(path)) throw new Error("请先确认信任这份设计。");
		await rpc("active", { cwd, path, toolId });
		if (generation !== state.generation) return;
		update({ cwd, path });
		if (path) {
			rememberSessionDesign(cwd, path);
			setPendingDesignPath(path, cwd);
		}
	};
	const next = pending.then(run);
	pending = next.catch(() => {});
	return next;
}
export async function openProject(cwd: string, path: string) {
	if (await acceptSource(path)) await select(cwd, path);
}
export async function attach(text: string) {
	if (!state.path) throw new Error("请先打开设计。");
	await rpc("attach", { path: state.path, text });
}
