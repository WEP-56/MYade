import type { PluginContext } from "@vetta-org/plugin-sdk";
import type { EngineProgress } from "../src/engine/engine-manager";
import { CANVAS_IDLE_GRACE_MS, createServerHolds } from "../src/engine/server-holds";
import { rpc } from "./rpc";

type Server = {
	port: number;
	whenExited: Promise<{ exitCode: number | null; signal?: string }>;
};
const servers = new Map<string, Server>();
const holds = createServerHolds<Server>({
	idleMs: 60_000, canvasIdleMs: CANVAS_IDLE_GRACE_MS,
	async shutDown(path) {
		servers.delete(path);
		await rpc("engine.stop", { path });
	},
});
async function boot(path: string, progress: (p: EngineProgress) => void) {
	progress({ phase: "starting" });
	const warning = setTimeout(() => progress({
		phase: "installing", outputTail: "首次启动可能需要几分钟，MYade 只安装内置引擎的锁定依赖。",
	}), 3000);
	try {
		const { port } = await rpc<{ port: number }>("engine.start", { path });
		if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error("Invalid preview port");
		// WebView observes failed loads through DesignCanvas.onEngineUnavailable.
		// No interval or secondary probe is needed for a healthy preview.
		const server: Server = { port, whenExited: new Promise(() => {}) };
		servers.set(path, server);
		return server;
	} finally { clearTimeout(warning); }
}
export function startDesignServer(_: PluginContext, path: string, progress: (p: EngineProgress) => void) {
	return holds.holdForCanvas(path, () => boot(path, progress));
}
export async function leaseDesignServer(_: PluginContext, path: string) {
	const lease = await holds.lease(path, () => boot(path, () => {}));
	return { port: lease.server.port, release: lease.release };
}
export const stopDesignServer = (path: string) => holds.releaseCanvas(path);
export const buildDesign = (_: PluginContext, path: string, outDir: string) => rpc("engine.build", { path, outDir });
export async function engineDiagnostics(path: string | null) {
	const server = path && servers.get(path);
	return { running: !!server, port: server ? server.port : null, recentOutput: "" };
}
export async function installDesignDependencies() {
	throw new Error("MYade does not install packages from design projects. Review package.json and install trusted dependencies manually.");
}
export async function engineRootDir() {
	// Optional syntax scanner uses a shell call in the original host. Browser
	// frame errors and source diagnostics still flow through vetd_status.
	throw new Error("Engine paths are private to MYade.");
}
