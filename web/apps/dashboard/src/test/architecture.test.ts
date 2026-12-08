// Architecture boundaries of the dashboard (ADR-0036). Reads every source file, finds its imports
// and checks the hexagonal rules below. If this test fails, change the design, not the rule.
//
// Why a test and not Biome: Biome's noRestrictedImports cannot say "another module than mine"
// and its overrides replace each other, so layer + module rules became unreadable (spec 0002).

import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, normalize, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

const SRC = join(dirname(fileURLToPath(import.meta.url)), '..');

/** Every .ts/.tsx file under src, as a path relative to src with forward slashes. */
function sourceFiles(dir = SRC): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = join(dir, e.name);
    if (e.isDirectory()) return sourceFiles(full);
    return /\.tsx?$/.test(e.name) ? [relative(SRC, full).replaceAll('\\', '/')] : [];
  });
}

const IMPORT_RE = /(?:import|export)\s[^'"]*?from\s*['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]\s*\)/g;

/** Import specifiers of a file. Relative and `@/` imports become paths relative to src. */
function importsOf(file: string): { spec: string; target: string }[] {
  const code = readFileSync(join(SRC, file), 'utf8');
  return [...code.matchAll(IMPORT_RE)].map((m) => {
    const spec = (m[1] ?? m[2]) as string;
    let target = spec;
    if (spec.startsWith('@/')) target = spec.slice(2);
    else if (spec.startsWith('.')) target = normalize(join(dirname(file), spec)).replaceAll('\\', '/');
    return { spec, target };
  });
}

const LAYERS = ['domain', 'application', 'ports', 'adapters', 'presentation'] as const;
type Layer = (typeof LAYERS)[number];

/** Module and layer of a src path, e.g. modules/identity/ports/x → { module: identity, layer: ports }. */
function locate(path: string): { module?: string; layer?: Layer; rest: string } {
  const m = /^modules\/([^/]+)(?:\/([^/]+))?(?:\/(.*))?$/.exec(path);
  if (!m) return { rest: path };
  const layer = LAYERS.includes(m[2] as Layer) ? (m[2] as Layer) : undefined;
  return { module: m[1], layer, rest: m[3] ?? '' };
}

const isTest = (file: string) => /\.test\.tsx?$/.test(file);
const isPackage = (spec: string) => !spec.startsWith('.') && !spec.startsWith('@/');
const COMPOSITION_ROOT = 'shared/di/container.ts';

/** Which layers of its own module each layer may import. */
const ALLOWED_LAYERS: Record<Layer, Layer[]> = {
  domain: ['domain'],
  application: ['domain', 'ports', 'application'],
  ports: ['domain', 'ports'],
  adapters: ['domain', 'ports', 'adapters'],
  presentation: ['domain', 'application', 'presentation'],
};

/** Packages forbidden per layer: the inner layers stay framework-free. */
const FORBIDDEN_PACKAGES: Partial<Record<Layer, RegExp>> = {
  domain: /^(react|react-dom|react-i18next|i18next|@tanstack\/|@omni\/)/,
  application: /^(react|react-dom|react-i18next|i18next|@tanstack\/|@omni\/)/,
  ports: /^(react|react-dom|react-i18next|i18next|@tanstack\/|@omni\/)/,
  adapters: /^(react|react-dom|react-i18next|i18next|@tanstack\/)/,
};

/** Primitives come from `@omni/ui` only (ADR-0038, spec 0006 §5.9). */
const isRadix = (spec: string) => /^(radix-ui($|\/)|@radix-ui\/)/.test(spec);

function violations(): string[] {
  const found: string[] = [];
  for (const file of sourceFiles()) {
    const from = locate(file);
    for (const { spec, target } of importsOf(file)) {
      const fail = (why: string) => found.push(`${file} imports '${spec}': ${why}`);

      // The generated API client is used only by adapters (tests may use its MSW handlers).
      if (/^@omni\/api-client/.test(spec) && from.layer !== 'adapters') {
        if (!(isTest(file) && spec === '@omni/api-client/msw')) fail('only adapters/ use @omni/api-client');
      }
      if (isPackage(spec)) {
        if (isRadix(spec)) fail('the app uses @omni/ui, never Radix');
        const banned = from.layer && !isTest(file) ? FORBIDDEN_PACKAGES[from.layer] : undefined;
        if (banned?.test(spec)) fail(`${from.layer}/ must not depend on ${spec}`);
        continue;
      }

      const to = locate(target);
      // Texts belong to presentation/: the inner layers return codes (spec 0006 §5.4).
      if (from.layer && from.layer !== 'presentation' && target.startsWith('shared/i18n') && !isTest(file)) {
        fail(`${from.layer}/ must not translate`);
      }
      // Another module (or app/, shared/) only through the module's public API: modules/<x>/index.
      if (to.module && to.module !== from.module) {
        const publicApi = to.layer === undefined && (to.rest === '' || /^index(\.tsx?)?$/.test(to.rest));
        const viaRoot = to.layer === undefined && target === `modules/${to.module}`;
        if (!publicApi && !viaRoot && file !== COMPOSITION_ROOT) {
          fail(`import modules/${to.module} through its index.ts only`);
        }
        continue;
      }
      // shared/ has no business knowledge: it never imports app/ (the composition root is the exception for modules).
      if (file.startsWith('shared/') && target.startsWith('app/')) fail('shared/ must not import app/');
      if (isTest(file)) continue;

      // Layers inside the same module.
      if (from.module && from.layer && to.layer && !ALLOWED_LAYERS[from.layer].includes(to.layer)) {
        fail(`${from.layer}/ must not import ${to.layer}/`);
      }
      if (from.layer === 'presentation' && from.rest.startsWith('components/')) {
        if (/^(hooks|pages)\//.test(to.rest) && to.layer === 'presentation') fail('components/ are props-only');
        if (target.startsWith('shared/di/')) fail('components/ are props-only');
      }
      if (from.module && target.startsWith('app/')) fail('modules must not import app/');
    }
    if (from.layer === 'presentation' && from.rest.startsWith('components/') && !isTest(file)) {
      for (const { spec } of importsOf(file)) {
        if (spec === '@tanstack/react-query') found.push(`${file} imports '${spec}': components/ are props-only`);
      }
    }
  }
  return found;
}

describe('architecture (ADR-0036)', () => {
  it('respects module boundaries and hexagonal layers', () => {
    expect(violations()).toEqual([]);
  });

  it('recognises every way of importing Radix', () => {
    expect(['radix-ui', 'radix-ui/internal', '@radix-ui/react-slot'].every(isRadix)).toBe(true);
    expect(['@omni/ui/components/button', 'react'].some(isRadix)).toBe(false);
  });

  it('finds the source files and their imports', () => {
    // Guard against a broken scanner that would make the rule above pass vacuously.
    const files = sourceFiles();
    expect(files).toContain('modules/identity/adapters/http-identity-api-adapter.ts');
    expect(importsOf('modules/identity/adapters/http-identity-api-adapter.ts').map((i) => i.target)).toContain(
      'modules/identity/ports/identity-api-port',
    );
  });
});
