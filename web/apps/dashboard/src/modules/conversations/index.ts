// Public API of the conversations module: app/ and other modules import only from here.

// Messages with options (spec 0062): the saved replies and the rules write them too.
export {
  cleanOptions,
  MAX_OPTIONS_BODY,
  type OptionDraft,
  type OptionsToSend,
  optionsProblems,
  optionsReady,
} from './domain/options';
export { ChannelIcon } from './presentation/components/channel-icon';
export { OptionsEditor } from './presentation/components/options-editor';
export { ContactConversationsSection } from './presentation/lazy-parts';
export { createConversationsRoutes } from './presentation/routes';
