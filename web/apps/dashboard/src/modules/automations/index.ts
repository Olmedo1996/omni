// Public API of the automations module (spec 0031): app/ and other modules import only from here.

// The conditions editor of rules, which the Condition block of flows reuses (spec 0063): lazy,
// so it stays out of the initial load.
export type { Condition, Match } from './domain/automation';
export type { Choices, GroupState, Keyed, Option as ChoiceOption } from './presentation/components/condition-editor';
export { FlowConditionsEditor, InboxAutoReplies } from './presentation/lazy-parts';
export { createAutomationsRoutes } from './presentation/routes';
