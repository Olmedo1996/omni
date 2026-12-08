import type { Translation } from '../../translation';
import type { es } from '../es';
import { common } from './common';

export const en = { common } satisfies Translation<typeof es>;
