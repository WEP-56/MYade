import type { PluginContext } from "@vetta-org/plugin-sdk";
import { afterEach, describe, expect, it, vi } from "vitest";
import { loadProjects, setSurface, snapshot, streaming } from "../host/session";
import { dispatch } from "../host/tools";
import { setPluginCtx } from "../src/plugin-context";

afterEach(() => {
	vi.unstubAllGlobals();
	loadProjects({ projects: [], cwd: "" });
});

function workspace() {
	const cwd = "D:/我的工作区";
	const path = cwd + "/design.vetd";
	const fs = {
		stat: vi.fn(async () => null),
		readDir: vi.fn(async () => [] as { name: string; isDirectory: boolean }[]),
		createDirectory: vi.fn(), writeFile: vi.fn(),
	};
	setPluginCtx({ fs } as unknown as PluginContext);
	loadProjects({ projects: [cwd], cwd });
	setSurface("dock");
	const calls: unknown[] = [];
	vi.stubGlobal("fetch", vi.fn(async (_url, init) => {
		calls.push(JSON.parse(String(init.body)));
		return { ok: true, json: async () => ({ result: null }) };
	}));
	const command = { name: "$new", id: "confirm", cwd, arguments: { cwd } };
	return { cwd, path, fs, calls, command };
}

describe("MYade workspace dock", () => {
	it("scaffolds once, binds the confirmed design before resolving, and preserves it in large view", async () => {
		const { cwd, path, fs, calls, command } = workspace();
		await dispatch(command);
		expect(fs.writeFile).toHaveBeenCalledWith(path + "/theme.css", expect.stringContaining("@theme"));
		expect(fs.writeFile).toHaveBeenCalledWith(path + "/design.json", expect.stringContaining('"frames": []'));
		expect(calls).toEqual([
			{ method: "active", args: { cwd, path, toolId: command.id } },
			{ method: "tools.resolve", args: { id: command.id, result: { cwd, path } } },
		]);
		streaming(true);
		const original = snapshot();
		for (const surface of ["gallery", "dock"]) {
			await dispatch({ name: "$surface", id: "", cwd, arguments: { surface } });
			expect(snapshot()).toEqual({ ...original, surface });
		}
		expect(calls).toHaveLength(2);
		await dispatch(command);
		expect(fs.writeFile).toHaveBeenCalledTimes(3);
		expect(fs.readDir).toHaveBeenCalledOnce();
	});

	it.each(["cwd", "existing", "surface", "changedWhileReading"])(
		"rejects a stale confirmation (%s) before writing or granting access", async reason => {
			const { cwd, fs, calls, command } = workspace();
			if (reason === "cwd") command.arguments.cwd = "D:/Other";
			if (reason === "existing") fs.readDir.mockResolvedValue([{ name: "Old.VETD", isDirectory: true }]);
			if (reason === "surface") setSurface("gallery");
			if (reason === "changedWhileReading") fs.readDir.mockImplementation(async () => {
				loadProjects({ projects: [cwd, "D:/Other"], cwd: "D:/Other" });
				return [];
			});
			await dispatch(command);
			expect(fs.createDirectory).not.toHaveBeenCalled();
			expect(fs.writeFile).not.toHaveBeenCalled();
			expect(calls).toEqual([{ method: "tools.resolve", args: { id: command.id, error: expect.any(String) } }]);
			expect(snapshot().path).toBe("");
		},
	);
});
