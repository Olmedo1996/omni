/**
 * Pages that moved to another section in the redesign (spec 0087 §6): the old address, then the
 * new one. The longest old address goes first, so a page inside another one finds its own.
 */
export const MOVED: readonly (readonly [string, string])[] = [
  ['/settings/automations/flows', '/automation/flows'],
  ['/settings/automations', '/automation/rules'],
  ['/settings/knowledge', '/automation/knowledge'],
  ['/settings/replies', '/automation/replies'],
  ['/settings/macros', '/automation/macros'],
  ['/settings/sla', '/automation/sla'],
  ['/settings/ai', '/automation/ai'],
  ['/settings/pipelines', '/sales/pipelines'],
  ['/settings/catalog', '/sales/catalog'],
  ['/settings/consent', '/sales/consent'],
  ['/campaigns', '/sales/campaigns'],
  ['/pipeline', '/sales/pipeline'],
];

/** The new address of an old one, with what came after the old part; null when it did not move. */
export function movedTo(pathname: string): string | null {
  for (const [from, to] of MOVED) {
    if (pathname === from || pathname.startsWith(`${from}/`)) return to + pathname.slice(from.length);
  }
  return null;
}
