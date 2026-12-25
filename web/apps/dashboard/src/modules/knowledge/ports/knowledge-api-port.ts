import type {
  Category,
  HelpCenter,
  HelpCenterFields,
  Match,
  Source,
  SourceFilter,
  SourceList,
  SourceStats,
  WrittenFields,
} from '../domain/knowledge';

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
  /** A new PDF: its text is taken at once (spec 0041 part 3). An empty title takes the file name. */
  uploadPdf(file: File, title: string, publish: boolean): Promise<Source>;
  /** Another file for a PDF source, at the version read. */
  replacePdf(id: string, version: number, file: File): Promise<Source>;
  search(query: string): Promise<Match[]>;
  /** Places an article or FAQ in the help center: public, its category (null: none) and its address. */
  place(
    id: string,
    version: number,
    change: { public?: boolean; categoryId?: string | null; slug?: string },
  ): Promise<Source>;
  stats(id: string): Promise<SourceStats>;
  helpCenter(): Promise<HelpCenter>;
  saveHelpCenter(fields: HelpCenterFields, version: number): Promise<HelpCenter>;
  uploadLogo(file: File): Promise<HelpCenter>;
  removeLogo(): Promise<HelpCenter>;
  categories(): Promise<Category[]>;
  createCategory(name: string, description: string): Promise<Category>;
  updateCategory(
    id: string,
    version: number,
    change: { name?: string; slug?: string; description?: string },
  ): Promise<Category>;
  removeCategory(id: string): Promise<void>;
  orderCategories(ids: string[]): Promise<Category[]>;
}
