import { useTranslation } from 'react-i18next';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';

import type { MacroAction } from '../../domain/reply';

/**
 * One action of a macro in words, with the real names: «Enviar: Hola Ana…», «Etiquetas: envío»,
 * «Asignar a Ben» (spec 0024 §4). The team and the person come from the lists the app already has.
 */
export function useActionText(): (a: MacroAction) => string {
  const { t } = useTranslation();
  const teams = useTeams().data ?? [];
  const members = useCompanyMembers().data ?? [];
  return (a) => {
    switch (a.type) {
      case 'send_message':
        return t('replies.preview.send', { text: a.body ?? '' });
      case 'add_note':
        return t('replies.preview.note', { text: a.body ?? '' });
      case 'add_tags':
        return t('replies.preview.addTags', { tags: (a.tags ?? []).join(', ') });
      case 'remove_tags':
        return t('replies.preview.removeTags', { tags: (a.tags ?? []).join(', ') });
      case 'set_priority':
        return t('replies.preview.priority', { priority: t(`replies.macros.priorities.${a.priority ?? 'none'}`) });
      case 'set_team': {
        if (!a.teamId) return t('replies.preview.teamNone');
        const name = teams.find((x) => x.id === a.teamId)?.name ?? t('replies.preview.someTeam');
        return t('replies.preview.team', { team: name });
      }
      case 'assign': {
        if (a.to === 'me') return t('replies.preview.assignMe');
        if (a.to === 'nobody') return t('replies.preview.assignNobody');
        const name = members.find((m) => m.userId === a.userId)?.displayName ?? t('replies.preview.someone');
        return t('replies.preview.assignUser', { name });
      }
      case 'resolve':
        return t('replies.preview.resolve');
    }
  };
}
