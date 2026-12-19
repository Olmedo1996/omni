import type { ContactHit, ConversationHit, Filters, Kind, MessageHit, Overview, Page } from '../domain/search';

/**
 * What the search screen needs from the backend, one method per endpoint (spec 0032 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface SearchApiPort {
  overview(q: string, kinds: Exclude<Kind, 'all'>[]): Promise<Overview>;
  messages(q: string, filters: Filters, cursor: string | null): Promise<Page<MessageHit>>;
  conversations(q: string, filters: Filters, cursor: string | null): Promise<Page<ConversationHit>>;
  contacts(q: string, cursor: string | null): Promise<Page<ContactHit>>;
}
