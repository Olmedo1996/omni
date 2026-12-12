import type { Translation } from '../../translation';
import type { es } from '../es';
import { common } from './common';
import { conversations } from './conversations';
import { identity } from './identity';
import { inboxes } from './inboxes';
import { tenancy } from './tenancy';

export const en = { common, conversations, identity, inboxes, tenancy } satisfies Translation<typeof es>;
