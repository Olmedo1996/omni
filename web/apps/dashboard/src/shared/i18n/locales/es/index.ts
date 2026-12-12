// Spanish is the source: its keys are the type of every translation (ADR-0038).
import { common } from './common';
import { conversations } from './conversations';
import { identity } from './identity';
import { inboxes } from './inboxes';
import { tenancy } from './tenancy';

export const es = { common, conversations, identity, inboxes, tenancy } as const;
