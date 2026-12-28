import type {
  Assistant,
  AssistantTestResult,
  AssistantTestTurn,
  Choice,
  ContactAttributeChoice,
  CopilotTurn,
  ExternalAction,
  ExternalFields,
  ExternalTestResult,
  ExternalWithSecret,
  FaqProposal,
  Model,
  ModelFields,
  Prompt,
  PromptKey,
  Provider,
  ProviderFields,
  Reading,
  ReadingKind,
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
  /** The person's chat with the copilot about the conversation, oldest first (spec 0041). */
  copilotHistory(conversationId: string): Promise<CopilotTurn[]>;
  askCopilot(conversationId: string, message: string, requestId: string, signal?: AbortSignal): Promise<SuggestedReply>;
  /** «Nuevo chat»: forgets the person's chat about the conversation. */
  clearCopilot(conversationId: string): Promise<void>;
  /** A FAQ written from a resolved conversation; nothing is saved. */
  proposeFaq(conversationId: string, requestId: string, signal?: AbortSignal): Promise<FaqProposal>;
  /** The assistant that answers customers (spec 0048); its defaults while never saved. */
  getAssistant(): Promise<Assistant>;
  saveAssistant(a: Assistant): Promise<Assistant>;
  /** One turn of the test chat with the settings as typed; nothing is saved or sent. */
  testAssistant(
    a: Assistant,
    turns: AssistantTestTurn[],
    requestId: string,
    signal?: AbortSignal,
    /** Spec 0064: what the AI would remember of the test customer. */
    memories?: string[],
  ): Promise<AssistantTestResult>;
  /** The contact attributes the assistant may read (spec 0064 §9). */
  listContactAttributes(): Promise<ContactAttributeChoice[]>;
  /** The teams and the conversation attributes the assistant's actions may use (spec 0064). */
  listChoices(kind: 'teams' | 'conversation-attributes'): Promise<Choice[]>;
  /** The external actions of the assistant (spec 0064 §4.3); credentials are never returned. */
  listExternal(): Promise<ExternalAction[]>;
  /** The signing secret comes this once. */
  createExternal(f: ExternalFields): Promise<ExternalWithSecret>;
  updateExternal(id: string, version: number, f: ExternalFields): Promise<ExternalAction>;
  deleteExternal(id: string): Promise<void>;
  rotateExternalSecret(id: string): Promise<ExternalWithSecret>;
  /** Calls the company's system for real with example values. */
  testExternal(
    id: string,
    input: Record<string, unknown>,
    identity: { phone?: string; identifier?: string },
  ): Promise<ExternalTestResult>;
  /** What the AI read from the files of a conversation (spec 0054). */
  readings(conversationId: string): Promise<Reading[]>;
  /** «Transcribir» or «Reintentar» on an audio; the reading as it stands after the ask. */
  requestReading(attachmentId: string, kind: ReadingKind): Promise<Reading>;
}
