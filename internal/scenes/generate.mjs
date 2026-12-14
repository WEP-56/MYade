// Regenerate with Node 24: node internal/scenes/generate.mjs /path/to/ascii
// https://github.com/bas3line/ascii @ 5f46144f3071fa83353db60fa50902520ae1eabc
// MIT © bas3line, see LICENSE-ascii.rest. Only committed packs ship.
import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { gzipSync } from 'node:zlib'
import assert from 'node:assert/strict'

const names = 'misty-forest alpine-dawn jal-mahal taj-dawn deep-reef jungle-falls kyoto-dusk ocean-sunset cloud-sea lake-pichola prism-city varanasi-ghats aurora-fjord tokyo-rain desert-night night-coast amer-fort gangaur-ghat marine-drive snow-train lantern-lake kite-festival earthrise saturn-rise planet-scale salt-flat storm-plains volcano-night'.split(' ')
// With no optional IDs, regenerate the entire catalog. The subset path
// keeps incremental additions quick and leaves existing assets unchanged.
const requested = process.argv.slice(3)
for (const name of requested) assert(names.includes(name), `unknown scene: ${name}`)
for (const name of requested.length ? requested : names) {
  const {default: scene, meta} = await import(pathToFileURL(resolve(process.argv[2], 'src/pieces', name + '.ts')))
  assert.deepEqual([meta.cols, meta.rows, meta.cell, meta.fps], [200, 100, 1, 15])
  const n = meta.cols * meta.rows
  const frame = scene()
  const colours = new Uint8Array(n)
  const previous = new Uint8Array(n)
  const payload = Buffer.alloc(45 * n + 64 * 3)
  assert(meta.palette.length <= 64)
  meta.palette.forEach((hex, i) => payload.writeUIntBE(parseInt(hex.slice(1), 16), i * 3, 3))
  for (let f = 0; f < 45; f++) {
    colours.fill(0)
    const chars = frame(f / 15, {color: colours}).replaceAll('\n', '')
    assert.equal(chars.length, n)
    for (let i = 0; i < n; i++) {
      const dot = ' ·•●'.indexOf(chars[i])
      assert(dot >= 0 && colours[i] < meta.palette.length)
      const cell = dot === 0 ? 0 : (dot << 6) | colours[i]
      payload[192 + n * f + i] = previous[i] ^ cell
      previous[i] = cell
    }
  }
  const gz = gzipSync(payload, {level: 9})
  writeFileSync(new URL('art/' + name + '.gz', import.meta.url), gz)
  console.log(name, gz.length)
}
