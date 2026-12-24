// The limited Markdown of the composer (spec 0039, ADR-0048), read back to show a message in the
// thread: bold, italic, strikethrough, inline code, code blocks, lists and links. The server
// converts the same text for each channel; this only draws it. Nothing in it becomes HTML: the
// result is a tree that the page renders as elements, so a message can never inject markup.

export type Inline =
  | { t: 'text'; v: string }
  | { t: 'br' }
  | { t: 'strong' | 'em' | 'del'; c: Inline[] }
  | { t: 'code'; v: string }
  | { t: 'link'; href: string; c: Inline[] };

export type Block =
  | { t: 'p'; c: Inline[] }
  | { t: 'pre'; v: string }
  | { t: 'ul'; items: Inline[][] }
  | { t: 'ol'; start: number; items: Inline[][] };

/** Links the thread opens: http(s) with a host, mail and phone; anything else stays text. */
export function safeHref(href: string): string | null {
  if (/^mailto:[^\s]+$/i.test(href) || /^tel:[+\d][\d\s().-]*$/i.test(href)) return href;
  try {
    const u = new URL(href);
    return (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '' ? u.href : null;
  } catch {
    return null;
  }
}

const RULES: { re: RegExp; make: (m: RegExpExecArray) => Inline }[] = [
  { re: /\\([\\`*_{}[\]()#+\-.!~>|])/, make: (m) => ({ t: 'text', v: m[1] ?? '' }) },
  { re: /`([^`\n]+)`/, make: (m) => ({ t: 'code', v: m[1] ?? '' }) },
  {
    re: /\[([^\]\n]+)\]\(([^)\s]+)\)/,
    make: (m) => {
      const href = safeHref(m[2] ?? '');
      const c = parseInline(m[1] ?? '');
      return href ? { t: 'link', href, c } : { t: 'em', c: [{ t: 'text', v: m[0] }] };
    },
  },
  { re: /\*\*(?=\S)([\s\S]+?)(?<=\S)\*\*/, make: (m) => ({ t: 'strong', c: parseInline(m[1] ?? '') }) },
  { re: /__(?=\S)([\s\S]+?)(?<=\S)__/, make: (m) => ({ t: 'strong', c: parseInline(m[1] ?? '') }) },
  { re: /~~(?=\S)([\s\S]+?)(?<=\S)~~/, make: (m) => ({ t: 'del', c: parseInline(m[1] ?? '') }) },
  { re: /\*(?=\S)([^*]+?)(?<=\S)\*/, make: (m) => ({ t: 'em', c: parseInline(m[1] ?? '') }) },
  {
    re: /(?<![\p{L}\p{N}])_(?=\S)([^_]+?)(?<=\S)_(?![\p{L}\p{N}])/u,
    make: (m) => ({ t: 'em', c: parseInline(m[1] ?? '') }),
  },
];

function pushText(out: Inline[], v: string) {
  if (v === '') return;
  const parts = v.split('\n');
  parts.forEach((p, i) => {
    if (i > 0) out.push({ t: 'br' });
    if (p === '') return;
    const last = out[out.length - 1];
    if (last?.t === 'text') last.v += p;
    else out.push({ t: 'text', v: p });
  });
}

/** The inline marks of a piece of text; what matches no mark is text, line breaks included. */
export function parseInline(src: string): Inline[] {
  const out: Inline[] = [];
  let rest = src;
  while (rest !== '') {
    let best: { at: number; len: number; node: Inline } | null = null;
    for (const r of RULES) {
      const m = r.re.exec(rest);
      if (m && (best === null || m.index < best.at)) best = { at: m.index, len: m[0].length, node: r.make(m) };
    }
    if (best === null) {
      pushText(out, rest);
      break;
    }
    pushText(out, rest.slice(0, best.at));
    if (best.node.t === 'text') {
      const last = out[out.length - 1];
      if (last?.t === 'text') last.v += best.node.v;
      else out.push(best.node);
    } else {
      out.push(best.node);
    }
    rest = rest.slice(best.at + best.len);
  }
  return out;
}

const BULLET = /^\s{0,3}[-*+]\s+(.*)$/;
const NUMBER = /^\s{0,3}(\d{1,9})[.)]\s+(.*)$/;

/** The blocks of a message written in Markdown. */
export function parseMarkdown(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, '\n').split('\n');
  const out: Block[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length > 0) out.push({ t: 'p', c: parseInline(para.join('\n')) });
    para = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] as string;
    if (/^\s{0,3}```/.test(line)) {
      flush();
      const code: string[] = [];
      for (i++; i < lines.length && !/^\s{0,3}```\s*$/.test(lines[i] as string); i++) code.push(lines[i] as string);
      out.push({ t: 'pre', v: code.join('\n') });
      continue;
    }
    const bullet = BULLET.exec(line);
    const number = NUMBER.exec(line);
    if (bullet || number) {
      flush();
      const ordered = number !== null;
      const items: Inline[][] = [];
      const start = number ? Number(number[1]) : 1;
      for (; i < lines.length; i++) {
        const m = ordered ? NUMBER.exec(lines[i] as string) : BULLET.exec(lines[i] as string);
        if (!m) break;
        items.push(parseInline((ordered ? m[2] : m[1]) ?? ''));
      }
      i--;
      out.push(ordered ? { t: 'ol', start, items } : { t: 'ul', items });
      continue;
    }
    if (line.trim() === '') flush();
    else para.push(line);
  }
  flush();
  return out;
}
