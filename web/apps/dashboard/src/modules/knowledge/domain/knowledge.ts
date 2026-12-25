// The knowledge base of a company (spec 0041): articles written in omni, questions with their
// answers (FAQ), web pages and the text of PDF files. Only published articles and FAQs, and pages that were read, reach
// the searches and the AI.

export const KINDS = ['article', 'faq', 'page', 'pdf'] as const;
export type Kind = (typeof KINDS)[number];

export const STATUSES = ['draft', 'published', 'fetching', 'ready', 'failed'] as const;
export type Status = (typeof STATUSES)[number];

export const FAILURES = [
  'not_found',
  'forbidden',
  'timeout',
  'too_large',
  'not_html',
  'empty',
  'private_network',
  'unavailable',
] as const;
export type Failure = (typeof FAILURES)[number];

export interface Source {
  id: string;
  kind: Kind;
  title: string;
  body: string;
  url: string | null;
  /** The name of the uploaded PDF (its text is the body; the file is not kept). */
  fileName: string | null;
  status: Status;
  failure: Failure | null;
  fetchedAt: Date | null;
  version: number;
  /** Pieces the source was cut into, and those embedded with the company's model. */
  chunks: number;
  embedded: number;
  updatedAt: Date;
  /** In the help center (spec 0049): shown while published, in its category, at its slug. */
  public: boolean;
  categoryId: string | null;
  slug: string | null;
}

export interface SourceList {
  items: Source[];
  /** The company chose an embedding model: searches also find by meaning. */
  semantic: boolean;
}

/** What a person writes for an article or a FAQ. */
export interface WrittenFields {
  kind: 'article' | 'faq';
  title: string;
  body: string;
  publish: boolean;
}

/** The largest PDF that can be uploaded (ADR-0049). */
export const MAX_PDF_BYTES = 10 * 1024 * 1024;

/** Why a PDF was refused, as the backend names it (field file). */
export const PDF_PROBLEMS = [
  'not_pdf',
  'unreadable',
  'encrypted',
  'no_text',
  'too_large',
  'too_many_pages',
  'too_long',
] as const;
export type PdfProblem = (typeof PDF_PROBLEMS)[number];

/** Whether a file can be sent as a PDF: its type or name says PDF and it is under the limit. */
export function checkPdf(file: File | null): 'required' | 'not_pdf' | 'too_large' | null {
  if (!file) return 'required';
  if (file.type !== 'application/pdf' && !file.name.toLowerCase().endsWith('.pdf')) return 'not_pdf';
  if (file.size > MAX_PDF_BYTES) return 'too_large';
  return null;
}

/** What the list of sources is narrowed to. */
export interface SourceFilter {
  kind?: Kind;
  status?: Status;
  query?: string;
  categoryId?: string;
}

export interface Match {
  sourceId: string;
  kind: Kind;
  title: string;
  url: string | null;
  content: string;
  by: 'semantic' | 'text' | 'both';
}

export const MAX_TITLE = 500;
export const MAX_QUESTION = 300;
export const MAX_BODY = 100_000;
export const MAX_ANSWER = 10_000;
export const MAX_URL = 2000;

export type FieldProblem = 'required' | 'too_long' | 'invalid';

/** Whether agents and the AI read the source. */
export function isLive(s: Pick<Source, 'status'>): boolean {
  return s.status === 'published' || s.status === 'ready';
}

/** The checks the backend makes on an article or FAQ, so the form answers at once. */
export function checkWritten(f: WrittenFields): Partial<Record<'title' | 'body', FieldProblem>> {
  const out: Partial<Record<'title' | 'body', FieldProblem>> = {};
  const maxTitle = f.kind === 'faq' ? MAX_QUESTION : MAX_TITLE;
  const maxBody = f.kind === 'faq' ? MAX_ANSWER : MAX_BODY;
  const title = f.title.trim();
  if (title === '') out.title = 'required';
  else if ([...title].length > maxTitle) out.title = 'too_long';
  if (f.body.trim() === '') out.body = 'required';
  else if ([...f.body].length > maxBody) out.body = 'too_long';
  return out;
}

/** The address of a page: http or https with a host. */
export function checkUrl(raw: string): FieldProblem | null {
  const v = raw.trim();
  if (v === '') return 'required';
  if (v.length > MAX_URL) return 'too_long';
  try {
    const u = new URL(v);
    if ((u.protocol !== 'http:' && u.protocol !== 'https:') || u.host === '' || u.username !== '') return 'invalid';
  } catch {
    return 'invalid';
  }
  return null;
}

/** How far the embeddings of a live source got, 0 to 1; null when there is nothing to embed. */
export function embeddedShare(s: Pick<Source, 'chunks' | 'embedded'>): number | null {
  if (s.chunks === 0) return null;
  return Math.min(1, s.embedded / s.chunks);
}

// The public help center (spec 0049): the same published articles and FAQs, marked public, at
// /help/<slug> on the panel's domain.

export interface HelpCenter {
  /** The company saved it at least once; otherwise these are the defaults. */
  stored: boolean;
  enabled: boolean;
  slug: string;
  name: string;
  welcome: string;
  color: string;
  websiteUrl: string;
  /** The web chat inbox the «Escríbenos» button opens; null: no button. */
  chatInboxId: string | null;
  noindex: boolean;
  hasLogo: boolean;
  version: number;
}

export type HelpCenterFields = Omit<HelpCenter, 'stored' | 'hasLogo' | 'version'>;

export interface Category {
  id: string;
  name: string;
  slug: string;
  description: string;
  position: number;
  version: number;
  /** Articles and FAQs in it, public or not. */
  sources: number;
}

export interface SourceStats {
  views: number;
  yes: number;
  no: number;
  /** Share of "yes", 0 to 100; null without votes. */
  helpful: number | null;
}

/** Addresses no help center may take (they read as parts of the product). */
export const RESERVED_SLUGS = ['api', 'admin', 'static', 'assets', 'widget', 'help', 'www'] as const;
export const MAX_CENTER_NAME = 80;
export const MAX_WELCOME = 300;
export const MAX_CATEGORY_NAME = 80;
export const MAX_CATEGORY_DESCRIPTION = 300;
export const MAX_SOURCE_SLUG = 120;
export const MAX_LOGO_BYTES = 512 * 1024;

export type SlugProblem = 'required' | 'invalid' | 'reserved';

/** The address of a help center: 3 to 40 of a-z, 0-9 and dashes, not starting or ending with one. */
export function checkCenterSlug(raw: string): SlugProblem | null {
  const v = raw.trim().toLowerCase();
  if (v === '') return 'required';
  if (!/^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$/.test(v) || v.includes('--')) return 'invalid';
  if ((RESERVED_SLUGS as readonly string[]).includes(v)) return 'reserved';
  return null;
}

/** The address of an article or a category inside the help center. */
export function checkItemSlug(raw: string, max = MAX_SOURCE_SLUG): Exclude<SlugProblem, 'reserved'> | null {
  const v = raw.trim();
  if (v === '') return 'required';
  if (v.length > max || !/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(v) || v.includes('--')) return 'invalid';
  return null;
}

/** The checks the backend makes on the settings, so the form answers at once. */
export function checkHelpCenter(
  f: HelpCenterFields,
): Partial<Record<'slug' | 'name' | 'welcome' | 'color' | 'websiteUrl', string>> {
  const out: Partial<Record<'slug' | 'name' | 'welcome' | 'color' | 'websiteUrl', string>> = {};
  const slug = checkCenterSlug(f.slug);
  if (slug) out.slug = slug;
  if (f.name.trim() === '') out.name = 'required';
  else if ([...f.name.trim()].length > MAX_CENTER_NAME) out.name = 'too_long';
  if ([...f.welcome.trim()].length > MAX_WELCOME) out.welcome = 'too_long';
  if (!/^#[0-9a-fA-F]{6}$/.test(f.color.trim())) out.color = 'invalid';
  if (f.websiteUrl.trim() !== '' && checkUrl(f.websiteUrl) !== null) out.websiteUrl = 'invalid';
  return out;
}

/** Whether a source can be in the help center: a published article or FAQ. */
export function canBePublic(s: Pick<Source, 'kind' | 'status'>): boolean {
  return (s.kind === 'article' || s.kind === 'faq') && s.status === 'published';
}

/** The public address of the help center, on the panel's own origin. */
export function helpCenterUrl(origin: string, slug: string, article?: string): string {
  const base = `${origin.replace(/\/$/, '')}/help/${slug}`;
  return article ? `${base}/a/${article}` : base;
}

/** The path of a category inside its help center. */
export function categoryPath(slug: string): string {
  return `/c/${slug}`;
}

/** Moves the item at index one place up (-1) or down (+1); out of range leaves the list. */
export function move<T>(list: readonly T[], index: number, by: -1 | 1): T[] {
  const to = index + by;
  if (index < 0 || index >= list.length || to < 0 || to >= list.length) return [...list];
  const out = [...list];
  const [item] = out.splice(index, 1);
  out.splice(to, 0, item as T);
  return out;
}
