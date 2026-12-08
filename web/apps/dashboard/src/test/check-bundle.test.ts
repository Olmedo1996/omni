// Initial load budget of the dashboard (ADR-0023, spec 0006): the script that `make check` runs.
import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

// Not `new URL(…, import.meta.url)`: Vite would rewrite it as an asset URL.
const SCRIPT = join(dirname(fileURLToPath(import.meta.url)), '../../scripts/check-bundle.mjs');

/** A build output: random bytes do not compress, so their gzip size is about their size. */
function fakeBuild(sizesKB: Record<string, number>): string {
  const dist = mkdtempSync(join(tmpdir(), 'bundle-'));
  mkdirSync(join(dist, '.vite'));
  for (const [file, kb] of Object.entries(sizesKB)) writeFileSync(join(dist, file), randomBytes(kb * 1024));
  writeFileSync(
    join(dist, '.vite', 'manifest.json'),
    JSON.stringify({
      'index.html': {
        file: 'entry.js',
        isEntry: true,
        imports: ['_vendor'],
        css: ['entry.css'],
        dynamicImports: ['p'],
      },
      _vendor: { file: 'vendor.js', imports: ['_vendor'], css: [] },
      p: { file: 'page.js' },
    }),
  );
  return dist;
}

function run(dist: string, limitKB: number): { ok: boolean; output: string } {
  try {
    return { ok: true, output: execFileSync('node', [SCRIPT, dist, String(limitKB)], { encoding: 'utf8' }) };
  } catch (error) {
    return { ok: false, output: String((error as { stderr: string }).stderr) };
  }
}

describe('check-bundle', () => {
  const build = () => fakeBuild({ 'entry.js': 10, 'vendor.js': 20, 'entry.css': 5, 'page.js': 500 });

  it('adds the entry, its static imports and its CSS, but not lazy pages', () => {
    const result = run(build(), 40);
    expect(result.ok).toBe(true);
    expect(result.output).toContain('35.');
  });

  it('fails above the limit', () => {
    const result = run(build(), 30);
    expect(result.ok).toBe(false);
    expect(result.output).toContain('over the 30 KB limit');
  });

  it('fails when there is no entry to measure', () => {
    const dist = fakeBuild({});
    writeFileSync(join(dist, '.vite', 'manifest.json'), '{}');
    expect(run(dist, 250).ok).toBe(false);
  });
});
