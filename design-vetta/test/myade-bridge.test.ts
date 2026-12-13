import { strToU8, zipSync } from "fflate";
import { afterEach, describe, expect, it, vi } from "vitest";
import { parsePackagedVetd } from "../src/export/import-design";
import { watchDirectory } from "../host/rpc";
import { loadProjects, select, snapshot, streaming, trustLocal } from "../host/session";
import { schemaWithSkill, skill } from "../host/skill";

afterEach(() => { vi.unstubAllGlobals(); });

describe("MYade native renderer contract", () => {
	it("loads only embedded Vetta guide names, without file or network access", async () => {
		const fetch = vi.fn();
		vi.stubGlobal("fetch", fetch);
		const { files } = await skill("index");
		expect(files).toContain("SKILL.md");
		expect(files).toContain("references/interaction.md");
		expect((await skill("SKILL.md")).markdown).toContain("vetta-ui-design");
		await expect(skill("../README.md")).rejects.toThrow("Unknown reference");
		expect(fetch).not.toHaveBeenCalled();
		const schema = schemaWithSkill({ type: "object", properties: { design: { type: "string" } } });
		expect(schema.properties).toHaveProperty("design");
		expect(schema.properties.skill.type).toBe("string");
	});

	it("batches watchers per workspace and aborts the one outstanding poll on disposal", async () => {
		const fetch = vi.fn((_url: string, _init: RequestInit) => new Promise(() => {}));
		vi.stubGlobal("fetch", fetch);
		const a = watchDirectory("C:\\p\\a.vetd", () => {});
		const b = watchDirectory("C:/p/a.vetd/frames", () => {});
		await Promise.resolve();
		expect(fetch).toHaveBeenCalledTimes(1);
		const request = fetch.mock.calls[0]![1];
		expect(JSON.parse(String(request.body))).toEqual({
			method: "fs.watchDirectory", args: [["C:/p/a.vetd", "C:/p/a.vetd/frames"]],
		});
		expect(request.signal?.aborted).toBe(false);
		a.dispose();
		b.dispose();
		await Promise.resolve();
		expect(request.signal?.aborted).toBe(true);
		expect(fetch).toHaveBeenCalledTimes(1);
	});

	it("requires a trusted selection and keeps it on unrelated project list refreshes", async () => {
		const fetch = vi.fn(async () => ({ ok: true, json: async () => ({ result: null }) }));
		vi.stubGlobal("fetch", fetch);
		const cwd = "C:/Design";
		const path = cwd + "/A.vetd";
		loadProjects({ projects: [cwd], cwd });
		await expect(select(cwd, path)).rejects.toThrow();
		expect(fetch).not.toHaveBeenCalled();
		trustLocal(path);
		await select(cwd, path, "create-id");
		streaming(true);
		loadProjects({ projects: [cwd, "C:/Other"], cwd });
		expect(snapshot()).toMatchObject({ path, cwd, running: true });
		loadProjects({ projects: ["C:/Other"], cwd: "C:/Other" });
		expect(snapshot()).toMatchObject({ path: "", running: false });
		await expect(select(cwd, path)).rejects.toThrow();
	});

	it.each(["../wrong.tsx", "C:/other", "x\\y", "node_modules/module/index.js", ".git/config", ".history/HEAD", ".npmrc"])(
		"refuses unsupported design archive member %s before materialization", path => {
			const bytes = zipSync({ "manifest.json": strToU8("{}"), ["design/" + path]: strToU8("text") });
			expect(() => parsePackagedVetd(bytes)).toThrow("分享包中包含不支持的路径");
		},
	);
});
