import type { PluginContext } from "@vetta-org/plugin-sdk";
import { rpc } from "./rpc";

// Only the embedded, fixed history runner is executable. The host validates
// request paths against the project and reconstructs its argv itself.
export async function runHistoryCommand<T>(_: PluginContext, request: Record<string, unknown>): Promise<T> {
	const result = await rpc<{ ok: boolean; error?: string }>("history.run", { path: request.dir, request });
	if (!result.ok) throw new Error(result.error || "Design history operation failed");
	return result as T;
}
