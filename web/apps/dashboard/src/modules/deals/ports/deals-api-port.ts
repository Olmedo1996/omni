import type {
  Board,
  Deal,
  DealChanges,
  DealDraft,
  DealEvent,
  DealMove,
  DealPage,
  Pipeline,
  PipelineReport,
  ReportDays,
  StageDraft,
} from '../domain/deal';

/** Pipelines, their board and the deals (spec 0060). */
export interface DealsApiPort {
  /** The company's pipelines; the first call of a company creates the default one. */
  pipelines(archived?: boolean): Promise<Pipeline[]>;
  createPipeline(name: string, currency: string): Promise<Pipeline>;
  updatePipeline(id: string, name: string, currency: string, archived: boolean, version: number): Promise<Pipeline>;
  setStages(id: string, stages: StageDraft[], version: number): Promise<Pipeline>;
  board(pipelineId: string, mine: boolean, q: string): Promise<Board>;
  /** The report of a pipeline for the last days (spec 0073). */
  report(pipelineId: string, days: ReportDays): Promise<PipelineReport>;
  stageDeals(stageId: string, mine: boolean, q: string, cursor: string): Promise<DealPage>;
  create(d: DealDraft): Promise<Deal>;
  get(id: string): Promise<Deal>;
  update(id: string, c: DealChanges, version: number): Promise<Deal>;
  move(id: string, m: DealMove, version: number): Promise<Deal>;
  remove(id: string, version: number): Promise<void>;
  events(id: string): Promise<DealEvent[]>;
  ofContact(contactId: string): Promise<Deal[]>;
  ofConversation(conversationId: string): Promise<Deal[]>;
}
