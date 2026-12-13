// MYade: use the published SDK hooks, and replace only the two process launchers.
// No Electron, plugin federation, or renderer-accessible command runner.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vite";

const local = (file: string) => fileURLToPath(new URL(file, import.meta.url));
export default defineConfig({
	base: "./",
	plugins: [
		tailwindcss(),
		{
			name: "myade-vetta-notices",
			generateBundle() {
				for (const fileName of ["LICENSE", "NOTICE", "THIRD_PARTY.txt"]) {
					this.emitFile({ type: "asset", fileName, source: readFileSync(local(fileName)) });
				}
			},
		},
	],
	resolve: {
		alias: [
			{ find: /^\.\.?\/engine\/engine-manager$/, replacement: local("host/engine.ts") },
			{ find: /^\.\/runner-host$/, replacement: local("host/history.ts") },
		],
	},
	build: { target: "es2022" },
	esbuild: { jsx: "automatic", jsxImportSource: "react" },
});
