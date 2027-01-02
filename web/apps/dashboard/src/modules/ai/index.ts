// Public API of the AI module (spec 0040): app/ and other modules import only from here.
export { AI_KEY, useAiProviders } from './presentation/hooks/queries';
export {
  ComposerAiMenu,
  ConversationCopilot,
  ConversationFaqButton,
  ConversationSummaryButton,
  FileReading,
} from './presentation/lazy-parts';
export { createAiRoutes } from './presentation/routes';
