// No visible text outside i18n (spec 0006 §11). Parses every .tsx of the app and of @omni/ui and
// looks for literal words as JSX content or as an attribute that people read or hear.

import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

import { type ParseResult, parse } from '@babel/parser';
import { describe, expect, it } from 'vitest';

const WEB = join(dirname(fileURLToPath(import.meta.url)), '../../../..');
const ROOTS = ['apps/dashboard/src', 'packages/ui/src'].map((dir) => join(WEB, dir));

/** The product's name is not translated. */
const ALLOWED = new Set(['omni']);

/** Attributes and props whose value reaches a person. */
const TEXT_ATTRIBUTE =
  /^(title|alt|placeholder|label|description|hint|error|message)$|Label$|^aria-(label|description|roledescription|valuetext|placeholder)$/;

type Node = { type: string; loc?: { start: { line: number } } } & Record<string, unknown>;

const isNode = (value: unknown): value is Node => typeof (value as Node | null)?.type === 'string';

/** The literal strings an expression can evaluate to: `a ? 'x' : 'y'`, `ok && 'z'`, templates. */
function literals(node: Node): string[] {
  const child = (key: string) => (isNode(node[key]) ? literals(node[key]) : []);
  switch (node.type) {
    case 'StringLiteral':
      return [node.value as string];
    case 'TemplateLiteral':
      return (node.quasis as { value: { cooked: string } }[]).map((quasi) => quasi.value.cooked);
    case 'JSXExpressionContainer':
      return child('expression');
    case 'ConditionalExpression':
      return [...child('consequent'), ...child('alternate')];
    case 'LogicalExpression':
      return [...child('left'), ...child('right')];
    case 'BinaryExpression':
      return node.operator === '+' ? [...child('left'), ...child('right')] : [];
    default:
      return [];
  }
}

const isText = (value: string) => (value.match(/\p{L}+/gu) ?? []).some((word) => !ALLOWED.has(word));

/** `line: text` of every literal text of a source file. */
function literalTexts(code: string): string[] {
  const ast: ParseResult = parse(code, { sourceType: 'module', plugins: ['typescript', 'jsx'] });
  const found: string[] = [];
  const report = (node: Node, values: string[]) => {
    for (const value of values.filter(isText)) found.push(`${node.loc?.start.line}: ${value.trim()}`);
  };
  const walk = (node: Node) => {
    if (node.type === 'JSXText') report(node, [node.value as string]);
    if (node.type === 'JSXElement' || node.type === 'JSXFragment') {
      for (const child of node.children as Node[]) {
        if (child.type === 'JSXExpressionContainer') report(child, literals(child));
      }
    }
    if (node.type === 'JSXAttribute') {
      const name = String((node.name as unknown as { name: string }).name);
      if (TEXT_ATTRIBUTE.test(name) && isNode(node.value)) report(node, literals(node.value));
    }
    for (const value of Object.values(node)) {
      for (const child of Array.isArray(value) ? value : [value]) if (isNode(child)) walk(child);
    }
  };
  walk(ast.program as unknown as Node);
  return found;
}

function components(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = join(dir, e.name);
    if (e.isDirectory()) return e.name === 'test' ? [] : components(full);
    return e.name.endsWith('.tsx') && !e.name.endsWith('.test.tsx') ? [full] : [];
  });
}

describe('texts go through i18n (spec 0006)', () => {
  it('no component writes a visible text', () => {
    const found = ROOTS.flatMap(components).flatMap((file) =>
      literalTexts(readFileSync(file, 'utf8')).map((text) => `${relative(WEB, file)}:${text}`),
    );
    expect(found).toEqual([]);
  });

  it.each([
    ['content', '<p>Hola</p>'],
    ['an expression', "<p>{ok ? 'Guardado' : null}</p>"],
    // biome-ignore lint/suspicious/noTemplateCurlyInString: it is the source code under test.
    ['a template', '<p>{`Hola ${name}`}</p>'],
    ['an accessible name', '<button aria-label="Close" />'],
    ['a text prop', "<Field label={'Email'} />"],
    ['a prop that ends in Label', '<Menu closeLabel="Close" />'],
  ])('detects a literal in %s', (_where, jsx) => {
    expect(literalTexts(`const x = ${jsx};`)).toHaveLength(1);
  });

  it('ignores what is not text', () => {
    const code = `const x = <p className="flex" id="a" aria-labelledby="title">omni · {t('a.b')}{' '}</p>;`;
    expect(literalTexts(code)).toEqual([]);
  });

  it('reads the components of both packages', () => {
    const files = ROOTS.flatMap(components).map((file) => relative(WEB, file));
    expect(files).toContain('apps/dashboard/src/app/layout/app-shell.tsx');
    expect(files).toContain('packages/ui/src/components/sidebar.tsx');
  });
});
