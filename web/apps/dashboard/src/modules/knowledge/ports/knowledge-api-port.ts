import type { Match, Source, SourceFilter, SourceList, WrittenFields } from '../domain/knowledge';

export type { SourceFilter };

/** What the knowledge screens need from the backend (spec 0041 §7). Every method may throw the module's errors. */
export interface KnowledgeApiPort {
  list(filter: SourceFilter): Promise<SourceList>;
  get(id: string): Promise<Source>;
  createWritten(fields: WrittenFields): Promise<Source>;
  addPage(url: string): Promise<Source>;
  update(id: string, version: number, change: Partial<Omit<WrittenFields, 'kind'>>): Promise<Source>;
  remove(id: string): Promise<void>;
  refresh(id: string): Promise<Source>;
  search(query: string): Promise<Match[]>;
}
