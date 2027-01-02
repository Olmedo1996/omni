import type {
  CannedReply,
  Macro,
  MacroApplication,
  MacroFields,
  MacroPreview,
  ReplyFields,
  ScopeFilter,
} from '../domain/reply';
import type { Signature } from '../domain/signature';

/**
 * What the replies screens need from the backend, one method per endpoint (spec 0024 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface RepliesApiPort {
  listReplies(filter: { q?: string; scope?: ScopeFilter }): Promise<CannedReply[]>;
  createReply(fields: ReplyFields): Promise<CannedReply>;
  updateReply(id: string, version: number, fields: Omit<ReplyFields, 'scope'>): Promise<CannedReply>;
  deleteReply(id: string): Promise<void>;
  listMacros(): Promise<Macro[]>;
  getMacro(id: string): Promise<Macro>;
  createMacro(fields: MacroFields): Promise<Macro>;
  updateMacro(id: string, version: number, fields: Omit<MacroFields, 'scope'>): Promise<Macro>;
  deleteMacro(id: string): Promise<void>;
  previewMacro(conversationId: string, macroId: string): Promise<MacroPreview>;
  applyMacro(conversationId: string, macroId: string, key: string, version: number): Promise<MacroApplication>;
  /** The person's signature in the active company (spec 0080). */
  getSignature(): Promise<Signature>;
  /** Replaces it; an empty body takes it off. Rejects with ValidationError. */
  saveSignature(s: Signature): Promise<Signature>;
}
