import { Badge } from '@omni/ui/components/badge';
import { useTranslation } from 'react-i18next';

import type { Inbox } from '../../domain/inbox';

/** Archived wins over the connection: an archived inbox is always disconnected. */
export function StatusBadge({ inbox }: { inbox: Pick<Inbox, 'archived' | 'connection'> }) {
  const { t } = useTranslation();
  if (inbox.archived) return <Badge variant="outline">{t('inboxes.status.archived')}</Badge>;
  if (inbox.connection.status === 'active' && inbox.connection.credentialsState === 'invalid') {
    return <Badge variant="destructive">{t('inboxes.status.credentialsInvalid')}</Badge>;
  }
  return inbox.connection.status === 'active' ? (
    <Badge variant="secondary">{t('inboxes.status.active')}</Badge>
  ) : (
    <Badge variant="destructive">{t('inboxes.status.disconnected')}</Badge>
  );
}
