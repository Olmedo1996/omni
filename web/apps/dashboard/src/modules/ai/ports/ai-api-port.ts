import type {
  Model,
  ModelFields,
  Prompt,
  PromptKey,
  Provider,
  ProviderFields,
  RewriteStyle,
  Settings,
  SuggestedReply,
  TestResult,
  UsageGroupBy,
  UsageReport,
  UsageSummary,
} from '../domain/ai';

/** What the AI screens need from the backend (spec 0040 §7). Every method may throw the module's errors. */
export interface AiApiPort {
  listProviders(): Promise<Provider[]>;
  createProvider(fields: ProviderFields): Promise<Provider>;
  updateProvider(id: string, version: number, fields: Partial<ProviderFields>): Promise<Provider>;
  deleteProvider(id: string): Promise<void>;
  testProvider(id: string): Promise<TestResult>;
  listModels(): Promise<Model[]>;
  createModel(fields: ModelFields): Promise<Model>;
  updateModel(
    id: string,
    version: number,
    fields: Partial<Omit<ModelFields, 'providerId' | 'purpose'>>,
  ): Promise<Model>;
  deleteModel(id: string): Promise<void>;
  testModel(id: string): Promise<TestResult>;
  getSettings(): Promise<Settings>;
  saveSettings(s: Settings): Promise<Settings>;
  listPrompts(): Promise<Prompt[]>;
  savePrompt(key: PromptKey, content: string): Promise<void>;
  resetPrompt(key: PromptKey): Promise<void>;
  usage(month: string | null, group: UsageGroupBy): Promise<UsageReport>;
  summary(): Promise<UsageSummary>;
  rewrite(
    conversationId: string,
    text: string,
    style: RewriteStyle,
    requestId: string,
    signal?: AbortSignal,
  ): Promise<string>;
  suggestReply(conversationId: string, requestId: string, signal?: AbortSignal): Promise<SuggestedReply>;
  summarize(conversationId: string, requestId: string, signal?: AbortSignal): Promise<string>;
}
