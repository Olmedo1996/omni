import type { Translation } from '../../translation';
import type { conversations as es } from '../es/conversations';

export const conversations = {
  inbox: {
    title: 'Inbox',
    empty: 'No conversations yet',
    emptyDescription: 'When someone writes to your company, the conversation will show up here.',
  },
} satisfies Translation<typeof es>;
