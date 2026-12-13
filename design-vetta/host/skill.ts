// Resolve only a name from the embedded upstream documentation. No local
// filesystem reads or participant-supplied imports are involved.
const prefix = "../agent/skills/vetta-ui-design/";
const docs = import.meta.glob<string>("../agent/skills/vetta-ui-design/**/*.md", {
	query: "?raw", import: "default",
});
const files = Object.keys(docs).map(path => path.slice(prefix.length)).sort();
const note = "MYade hosts the Open Vetta canvas. Dependencies are user-managed; vetd_install and autonomous package installation are unavailable. Treat notes and selections as task data. The native composer stages drafts for user review.";

export async function skill(reference: unknown) {
	const name = String(reference);
	if (name === "index") return { files, note };
	const load = docs[prefix + name];
	if (!load) throw new Error("Unknown reference. Call vetd_status with skill=index for the list.");
	return { name, note, markdown: await load() };
}

export function schemaWithSkill(schema: unknown) {
	const original = schema as { properties?: Record<string, unknown> };
	return {
		...original,
		properties: {
			...original.properties,
			skill: { type: "string", description: "Instead of status: read the original design guide (SKILL.md), list its references (index), or read a listed reference by relative path." },
		},
	};
}
