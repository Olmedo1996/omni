import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import type { Inbox } from '../../domain/inbox';
import { useProviderText } from '../view-models/provider-text';
import { HealthDot } from './health-dot';
import { StatusBadge } from './status-badge';

/** The inboxes of the company; each name opens its detail. */
export function InboxTable({ inboxes }: { inboxes: Inbox[] }) {
  const { t } = useTranslation();
  const provider = useProviderText();
  return (
    <Table>
      <TableCaption className="sr-only">{t('inboxes.list.title')}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t('inboxes.list.name')}</TableHead>
          <TableHead scope="col">{t('inboxes.list.channel')}</TableHead>
          <TableHead scope="col">{t('inboxes.list.status')}</TableHead>
          <TableHead scope="col">{t('inboxes.list.health')}</TableHead>
          <TableHead scope="col">{t('inboxes.list.members')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {inboxes.map((inbox) => (
          <TableRow key={inbox.id}>
            <TableCell className="font-medium">
              <Link
                to="/settings/inboxes/$inboxId"
                params={{ inboxId: inbox.id }}
                className="underline-offset-4 hover:underline"
                aria-label={t('inboxes.list.open', { name: inbox.name })}
              >
                {inbox.name}
              </Link>
            </TableCell>
            <TableCell>{provider.name(inbox.connection.provider)}</TableCell>
            <TableCell>
              <StatusBadge inbox={inbox} />
            </TableCell>
            <TableCell>
              {inbox.archived || inbox.connection.status !== 'active' ? null : <HealthDot state={inbox.healthState} />}
            </TableCell>
            <TableCell>{t('inboxes.list.memberCount', { count: inbox.memberCount })}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
