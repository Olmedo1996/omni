import type { Translation } from '../../translation';
import type { es } from '../es';
import { common } from './common';
import { contacts } from './contacts';
import { conversations } from './conversations';
import { identity } from './identity';
import { inboxes } from './inboxes';
import { sso } from './sso';
import { teams } from './teams';
import { tenancy } from './tenancy';

export const en = { common, contacts, conversations, identity, inboxes, sso, teams, tenancy } satisfies Translation<
  typeof es
>;
