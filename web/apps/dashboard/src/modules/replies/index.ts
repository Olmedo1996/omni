// Public API of the replies module (spec 0024): app/ and other modules import only from here.
export type { Macro } from './domain/reply';
export type { Values as ReplyValues } from './domain/variables';
export { buildValues as buildReplyValues } from './domain/variables';
export { useMacros } from './presentation/hooks/macro-list';
export { ComposerReplyMenu, ConversationMacros, MacroPreviewDialog, SaveReplyDialog } from './presentation/lazy-parts';
export { createRepliesRoutes } from './presentation/routes';
export { useUnresolvedLabels } from './presentation/view-models/variables';
