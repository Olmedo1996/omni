// Public API of the AI module (spec 0040): app/ and other modules import only from here.
export { AI_KEY } from './presentation/hooks/queries';
export {
  AudioTranscript,
  ComposerAiMenu,
  ConversationCopilot,
  ConversationFaqButton,
  ConversationSummaryButton,
} from './presentation/lazy-parts';
export { createAiRoutes } from './presentation/routes';
