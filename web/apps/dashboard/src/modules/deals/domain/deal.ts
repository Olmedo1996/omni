// The sales pipeline (spec 0060): pipelines with their stages and the deals on the board. The
// backend decides; these are the shapes and the arithmetic the screens need.

export type StageKind = 'open' | 'won' | 'lost';

export interface Stage {
  id: string;
  name: string;
  kind: StageKind;
  /** 0 to 100; won is 100 and lost 0. */
  probability: number;
  position: number;
}

export interface Pipeline {
  id: string;
  name: string;
  /** ISO 4217, such as USD. */
  currency: string;
  isDefault: boolean;
  archived: boolean;
  version: number;
  stages: Stage[];
}

export interface Deal {
  id: string;
  pipelineId: string;
  stageId: string;
  title: string;
  contactId: string;
  contactName: string;
  conversationId: string | null;
  ownerId: string | null;
  ownerName: string;
  amountCents: number;
  /** A day, YYYY-MM-DD. */
  expectedCloseOn: string | null;
  notes: string;
  status: StageKind;
  lostReason: string | null;
  closedAt: Date | null;
  version: number;
  createdAt: Date;
  updatedAt: Date;
}

/** A column of the board: its totals count every deal, its cards are the first ones. */
export interface BoardColumn {
  stage: Stage;
  count: number;
  amountCents: number;
  weightedCents: number;
  deals: Deal[];
  more: boolean;
}

export interface Board {
  pipeline: Pipeline;
  columns: BoardColumn[];
}

export interface DealPage {
  items: Deal[];
  nextCursor: string | null;
}

export type DealEventKind = 'created' | 'moved' | 'won' | 'lost' | 'reopened';

export interface DealEvent {
  id: string;
  kind: DealEventKind;
  fromStage: string | null;
  toStage: string | null;
  actorName: string;
  at: Date;
}

/** What a person fills in to create a deal. */
export interface DealDraft {
  title: string;
  contactId: string;
  pipelineId?: string;
  stageId?: string;
  conversationId?: string;
  /** Left out: who creates it. */
  ownerId?: string;
  amountCents: number;
  expectedCloseOn: string | null;
  notes: string;
}

/** What a person changes of a deal; its stage changes by moving it. */
export interface DealChanges {
  title: string;
  amountCents: number;
  expectedCloseOn: string | null;
  notes: string;
  ownerId: string | null;
}

export interface DealMove {
  stageId: string;
  /** The card that ends up above it. */
  beforeId?: string;
  /** The card that ends up below it. */
  afterId?: string;
  lostReason?: string;
}

/** A stage as the settings page edits it: new ones have no id. */
export interface StageDraft {
  id?: string;
  name: string;
  kind: StageKind;
  probability: number;
}

export const TITLE_MAX = 200;
export const NOTES_MAX = 5000;
export const LOST_REASON_MAX = 200;
export const STAGE_NAME_MAX = 60;
export const MAX_STAGES = 20;
export const MAX_AMOUNT_CENTS = 10_000_000_000_000;

/** The short reasons offered when a deal is lost; the person can also write their own. */
export const LOST_REASONS = ['price', 'competitor', 'timing', 'no_answer', 'no_need'] as const;
export type LostReasonKey = (typeof LOST_REASONS)[number];

/**
 * The cents of an amount as a person types it: "1500", "1.500,50", "1,500.50" or "1500.5". The last
 * separator followed by one or two digits is the decimal one; the others group thousands. Null when
 * it is not an amount.
 */
export function parseAmount(text: string): number | null {
  const s = text.replace(/\s/g, '');
  if (s === '') return 0;
  if (!/^\d[\d.,]*$/.test(s)) return null;
  const m = /^(.*?)[.,](\d{1,2})$/.exec(s);
  const whole = (m ? (m[1] ?? '') : s).replace(/[.,]/g, '');
  const fraction = m ? (m[2] ?? '').padEnd(2, '0') : '00';
  if (whole === '' || !/^\d+$/.test(whole)) return null;
  const cents = Number(whole) * 100 + Number(fraction);
  return Number.isSafeInteger(cents) && cents <= MAX_AMOUNT_CENTS ? cents : null;
}

/** An amount in cents as the edit field shows it: no grouping, decimals only when there are. */
export function amountInput(cents: number): string {
  if (cents === 0) return '';
  const whole = Math.trunc(cents / 100);
  const rest = cents % 100;
  return rest === 0 ? String(whole) : `${whole}.${String(rest).padStart(2, '0')}`;
}

/** An amount with its currency, without decimals when it has none. */
export function formatMoney(cents: number, currency: string, locale: string): string {
  const whole = cents % 100 === 0;
  try {
    return new Intl.NumberFormat(locale, {
      style: 'currency',
      currency,
      minimumFractionDigits: whole ? 0 : 2,
      maximumFractionDigits: whole ? 0 : 2,
    }).format(cents / 100);
  } catch {
    return `${currency} ${(cents / 100).toFixed(whole ? 0 : 2)}`;
  }
}

/** Today as YYYY-MM-DD in the person's own time. */
export function today(now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`;
}

/** An open deal whose closing day already passed. */
export function isOverdue(d: Pick<Deal, 'status' | 'expectedCloseOn'>, on: string = today()): boolean {
  return d.status === 'open' && d.expectedCloseOn !== null && d.expectedCloseOn < on;
}

/**
 * The neighbours of a card dropped at `index` of a column, counting the column without the card:
 * the one that ends up above it and the one below.
 */
export function neighboursAt(column: readonly Pick<Deal, 'id'>[], movingId: string, index: number) {
  const others = column.filter((d) => d.id !== movingId);
  const at = Math.max(0, Math.min(index, others.length));
  const beforeId = others[at - 1]?.id;
  const afterId = others[at]?.id;
  return { beforeId, afterId };
}

/** The stage next to a deal's, to the left (-1) or the right (1); null at the edge. */
export function nextStage(stages: readonly Stage[], stageId: string, dir: -1 | 1): Stage | null {
  const i = stages.findIndex((s) => s.id === stageId);
  if (i < 0) return null;
  return stages[i + dir] ?? null;
}

/** The deals of a contact or a conversation: open first, then the newest closed. */
export function sortDeals(deals: readonly Deal[]): Deal[] {
  const rank = (d: Deal) => (d.status === 'open' ? 0 : 1);
  return [...deals].sort(
    (a, b) => rank(a) - rank(b) || b.updatedAt.getTime() - a.updatedAt.getTime() || a.id.localeCompare(b.id),
  );
}

/**
 * The checks of the stage list before saving (spec 0060 §5): 2 to 20 stages with a name, the
 * open ones first, then exactly one won and one lost in that order. The first problem, or null.
 */
export function stagesProblem(stages: readonly StageDraft[]): 'count' | 'name' | 'closing' | 'probability' | null {
  if (stages.length < 2 || stages.length > MAX_STAGES) return 'count';
  if (stages.some((s) => s.name.trim() === '' || s.name.trim().length > STAGE_NAME_MAX)) return 'name';
  const n = stages.length;
  const open = stages.slice(0, n - 2);
  if (stages[n - 2]?.kind !== 'won' || stages[n - 1]?.kind !== 'lost' || open.some((s) => s.kind !== 'open'))
    return 'closing';
  if (open.some((s) => !Number.isInteger(s.probability) || s.probability < 0 || s.probability > 100))
    return 'probability';
  return null;
}

/** Moves the stage at `from` one place up or down among the open stages; the closing ones stay last. */
export function moveStage<T extends StageDraft>(stages: readonly T[], from: number, dir: -1 | 1): T[] {
  const to = from + dir;
  const out = [...stages];
  const a = out[from];
  const b = out[to];
  if (!a || !b || a.kind !== 'open' || b.kind !== 'open') return out;
  out[from] = b;
  out[to] = a;
  return out;
}

/** Common currencies offered in the pipeline settings; another ISO code can be typed. */
export const CURRENCIES = ['USD', 'EUR', 'ARS', 'PYG', 'MXN', 'CLP', 'COP', 'BRL', 'UYU', 'PEN'] as const;

export const isCurrency = (s: string) => /^[A-Z]{3}$/.test(s);

/**
 * The board after a card moved to `index` of the column of `stageId`, as the screen shows it
 * until the server answers: the card changes column and the totals follow it. The closing
 * columns count the card too; a card the board does not hold leaves it as it was.
 */
export function applyMove(board: Board, dealId: string, stageId: string, index: number): Board {
  const from = board.columns.find((c) => c.deals.some((d) => d.id === dealId));
  const to = board.columns.find((c) => c.stage.id === stageId);
  const deal = from?.deals.find((d) => d.id === dealId);
  if (!from || !to || !deal) return board;
  const moved: Deal = { ...deal, stageId, status: to.stage.kind };
  const weight = (c: BoardColumn) => Math.trunc((deal.amountCents * c.stage.probability) / 100);
  return {
    ...board,
    columns: board.columns.map((c) => {
      let next = c;
      if (c === from) {
        next = {
          ...next,
          deals: next.deals.filter((d) => d.id !== dealId),
          count: Math.max(0, next.count - 1),
          amountCents: next.amountCents - deal.amountCents,
          weightedCents: next.weightedCents - weight(c),
        };
      }
      if (c === to) {
        const rest = next.deals.filter((d) => d.id !== dealId);
        const at = Math.max(0, Math.min(index, rest.length));
        next = {
          ...next,
          deals: [...rest.slice(0, at), moved, ...rest.slice(at)],
          count: next.count + 1,
          amountCents: next.amountCents + deal.amountCents,
          weightedCents: next.weightedCents + weight(c),
        };
      }
      return next;
    }),
  };
}

/** The periods of the report of a pipeline, in days (spec 0073). */
export const REPORT_DAYS = [7, 30, 90, 365] as const;
export type ReportDays = (typeof REPORT_DAYS)[number];

/** An open stage of the report: how many deals of the period reached it, and what it holds now. */
export interface ReportStage {
  stageId: string;
  name: string;
  reached: number;
  openCount: number;
  openAmount: number;
}

/** What one owner won in the period and has open now; ownerId null is no owner. */
export interface ReportOwner {
  ownerId: string | null;
  won: number;
  wonAmount: number;
  open: number;
  openAmount: number;
}

/** The report of a pipeline for the last days (spec 0073). */
export interface PipelineReport {
  pipelineId: string;
  currency: string;
  days: number;
  created: number;
  won: number;
  wonAmount: number;
  lost: number;
  lostAmount: number;
  wonDays: number;
  winRate: number | null;
  stages: ReportStage[];
  lostReasons: { reason: string; count: number }[];
  owners: ReportOwner[];
}

/**
 * The share of the deals created in the period that reached a stage, 0 to 100, rounded; 0 with
 * none created. The funnel bars use it for their width.
 */
export function reachedShare(reached: number, created: number): number {
  if (created <= 0) return 0;
  return Math.min(100, Math.round((reached * 100) / created));
}
