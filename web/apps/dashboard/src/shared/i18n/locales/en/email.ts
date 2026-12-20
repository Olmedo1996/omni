import type { Translation } from '../../translation';
import type { email as es } from '../es/email';

export const email = {
  subject: 'Subject',
  noSubject: '(no subject)',
  from: 'From',
  to: 'To',
  cc: 'CC',
  bcc: 'BCC',
  autoReply: 'Automatic reply',
  autoReplyHelp: 'It did not trigger automation rules.',
  bounce: 'Undelivered mail',
  showOriginal: 'Show original mail',
  hideOriginal: 'Hide original mail',
  loadImages: 'Load images',
  imagesBlocked: 'External images are blocked so the sender does not learn you read it.',
  frameTitle: 'Original mail from {{from}}',
  loadingOriginal: 'Loading the mail…',
  originalFailed: 'The original mail could not be loaded.',
  composer: {
    subject: 'Subject',
    cc: 'CC',
    bcc: 'BCC',
    addCc: 'Add CC',
    addBcc: 'Add BCC',
    addressPlaceholder: 'name@company.com',
    remove: 'Remove {{address}}',
    invalidAddress: '“{{address}}” is not a valid email address.',
    tooMany: 'You can add up to {{count}} addresses.',
    quote: 'Quote the previous mail',
    to: 'To: {{address}}',
  },
} satisfies Translation<typeof es>;
