// Spanish is the source: its keys are the type of every translation (ADR-0038).
import { common } from './common';
import { identity } from './identity';
import { tenancy } from './tenancy';

export const es = { common, identity, tenancy } as const;
