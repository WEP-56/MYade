import { build } from "esbuild-wasm"

await build({
  entryPoints: ["bridge.ts"],
  outfile: "dist/bridge.mjs",
  platform: "node",
  target: "node20",
  format: "esm",
  bundle: true,
  minify: true,
  banner: { js: 'import { createRequire } from "node:module"; const require = createRequire(import.meta.url);' },
})
