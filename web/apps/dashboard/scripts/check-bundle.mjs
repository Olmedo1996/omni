// Initial load budget (ADR-0023, spec 0006): gzip size of what the browser downloads before the
// first screen — the entry, its static imports and their CSS. Lazy pages do not count.
// Usage: node scripts/check-bundle.mjs [distDir] [limitKB], after `vite build`.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const dist = process.argv[2] ?? 'dist';
const limitKB = Number(process.argv[3] ?? 300);
const manifest = JSON.parse(readFileSync(join(dist, '.vite', 'manifest.json'), 'utf8'));

const files = new Set();
const seen = new Set();
function collect(key) {
  if (seen.has(key)) return;
  seen.add(key);
  const chunk = manifest[key];
  files.add(chunk.file);
  for (const css of chunk.css ?? []) files.add(css);
  for (const imported of chunk.imports ?? []) collect(imported);
}
for (const [key, chunk] of Object.entries(manifest)) if (chunk.isEntry) collect(key);

// A manifest without entries would pass vacuously.
if (files.size === 0) {
  console.error(`check-bundle: no entry point in ${dist}/.vite/manifest.json`);
  process.exit(1);
}

const kb = [...files].reduce((sum, file) => sum + gzipSync(readFileSync(join(dist, file))).length, 0) / 1024;
const summary = `initial load: ${kb.toFixed(1)} KB gzip in ${files.size} files`;
if (kb > limitKB) {
  console.error(`check-bundle: ${summary}, over the ${limitKB} KB limit (ADR-0023, ADR-0048)`);
  process.exit(1);
}
console.log(`check-bundle: ${summary} (limit ${limitKB} KB)`);
