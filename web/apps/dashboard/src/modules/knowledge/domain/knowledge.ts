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
