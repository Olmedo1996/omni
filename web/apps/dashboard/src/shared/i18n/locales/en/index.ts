import type { Translation } from '../../translation';
import type { es } from '../es';
import { common } from './common';
import { identity } from './identity';
import { tenancy } from './tenancy';

export const en = { common, identity, tenancy } satisfies Translation<typeof es>;
