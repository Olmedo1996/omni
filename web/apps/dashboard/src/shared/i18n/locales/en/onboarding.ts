import type { Translation } from '../../translation';
import type { onboarding as es } from '../es/onboarding';

// First steps of a company (spec 0071). They load with their settings page.
export const onboarding: Translation<typeof es> = {
  title: 'First steps',
  description:
    'What is worth setting up before your team starts answering. Each step is marked once the company has it.',
  progress: '{{done}} of {{total}} steps done',
  allDone: 'All set: your team can now help your customers.',
  optional: 'Optional',
  done: 'Done',
  notDone: 'To do',
  start: 'Start',
  review: 'See',
  steps: {
    channel: {
      title: 'Connect a channel',
      description:
        'WhatsApp, Telegram, email, Messenger, Instagram or the chat on your site: that is where customers come from.',
    },
    invite: {
      title: 'Invite your team',
      description: 'Each person signs in with their own account and you pick their role.',
    },
    team: {
      title: 'Set up teams',
      description: 'Sales, support or whatever you use: conversations are shared among their members.',
    },
    replies: {
      title: 'Save quick replies',
      description: 'The texts you write often, to insert with / while replying.',
    },
    ai: {
      title: 'Connect the AI',
      description: 'With your provider key, the AI summarizes, suggests replies and transcribes audio.',
    },
  },
  inboxHint: 'Just starting? See the first steps to get the company ready.',
};
