// Spanish is the source: its keys are the type of every translation (ADR-0038).
import { common } from './common';
import { contacts } from './contacts';
import { conversations } from './conversations';
import { identity } from './identity';
import { inboxes } from './inboxes';
import { sso } from './sso';
import { teams } from './teams';
import { tenancy } from './tenancy';

export const es = { common, contacts, conversations, identity, inboxes, sso, teams, tenancy } as const;
