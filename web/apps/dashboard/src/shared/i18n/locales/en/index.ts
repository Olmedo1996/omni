import type { Translation } from '../../translation';
import type { es } from '../es';
import { common } from './common';
import { identity } from './identity';

export const en = { common, identity } satisfies Translation<typeof es>;
