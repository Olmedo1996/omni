// Budget of the widget (spec 0028 §9, ADR-0044): the iframe page loads at most 60 KB gzip and
// sdk.js, which every page of the site downloads, at most 5 KB gzip. Run after `pnpm build`.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const dist = process.argv[2] ?? 'dist';
const gz = (file) => gzipSync(readFileSync(join(dist, file))).length / 1024;

const assets = readdirSync(join(dist, 'assets')).filter((f) => f.endsWith('.js') || f.endsWith('.css'));
if (assets.length === 0) {
  console.error(`check-bundle: no assets in ${dist}/assets`);
  process.exit(1);
}
const app = gz('frame.html') + assets.reduce((sum, f) => sum + gz(join('assets', f)), 0);
const sdk = gz('sdk.js');

let failed = false;
for (const [name, kb, limit] of [
  ['widget app', app, 60],
  ['sdk.js', sdk, 5],
]) {
  const line = `${name}: ${kb.toFixed(1)} KB gzip (limit ${limit} KB)`;
  if (kb > limit) {
    console.error(`check-bundle: ${line}`);
    failed = true;
  } else {
    console.log(`check-bundle: ${line}`);
  }
}
process.exit(failed ? 1 : 0);
