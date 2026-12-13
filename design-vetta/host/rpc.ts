// The host gives every renderer an unguessable base path. Never expose that
// path to previews: they have a separate origin and receive no referrer.
export async function rpc<T = void>(method: string, args: unknown = {}, signal?: AbortSignal): Promise<T> {
	const response = await fetch("./rpc", {
		method: "POST", body: JSON.stringify({ method, args }), signal,
		headers: { "Content-Type": "application/json" }, mode: "same-origin",
		credentials: "omit", referrerPolicy: "strict-origin", redirect: "error",
	});
	if (!response.ok) throw new Error(method + ": " + response.status);
	const payload = await response.json();
	if (payload.error) throw new Error(payload.error);
	return payload.result as T;
}

export const normalize = (path: string) => path.replaceAll("\\", "/");
export const pause = (ms: number) => new Promise<void>(resolve => setTimeout(resolve, ms));

// A workspace may contain dozens of component folders. One cancellable host
// subscription avoids exhausting the six sockets available per HTTP origin.
type Listener = (dir: string) => void;
const watched = new Map<string, Set<Listener>>();
let controller: AbortController | undefined;
let scheduled = false;
function restart() {
	if (scheduled) return;
	scheduled = true;
	queueMicrotask(() => {
		scheduled = false;
		controller?.abort();
		if (watched.size) {
			controller = new AbortController();
			void subscribe([...watched.keys()], controller.signal);
		}
	});
}
async function subscribe(paths: string[], signal: AbortSignal) {
	while (!signal.aborted) {
		try {
			const changed = await rpc<string[]>("fs.watchDirectory", [paths], signal);
			if (signal.aborted) return;
			for (const dir of changed ?? []) {
				for (const emit of watched.get(normalize(dir)) ?? []) emit(normalize(dir));
			}
		} catch (err) {
			if (signal.aborted) return;
			console.warn("Design watch unavailable", err);
			await pause(2500);
		}
	}
}
export function watchDirectory(path: string, emit: Listener) {
	const key = normalize(path);
	const group = watched.get(key) ?? new Set<Listener>();
	if (!watched.has(key)) { watched.set(key, group); restart(); }
	group.add(emit);
	return { dispose() {
		group.delete(emit);
		if (!group.size && watched.get(key) === group) { watched.delete(key); restart(); }
	} };
}
