import type { Translation } from '../../translation';
import type { teams as es } from '../es/teams';

export const teams = {
  nav: { title: 'Teams', mine: 'My teams' },
} satisfies Translation<typeof es>;
