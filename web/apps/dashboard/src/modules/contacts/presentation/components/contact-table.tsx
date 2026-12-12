import { Badge } from '@omni/ui/components/badge';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { type ContactSummary, displayName } from '../../domain/contact';

/** The contacts of a page of the list; each name opens its detail. */
export function ContactTable({ contacts }: { contacts: ContactSummary[] }) {
  const { t } = useTranslation();
  return (
    <Table>
      <TableCaption className="sr-only">{t('contacts.list.title')}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t('contacts.list.name')}</TableHead>
          <TableHead scope="col">{t('contacts.list.email')}</TableHead>
          <TableHead scope="col">{t('contacts.list.phone')}</TableHead>
          <TableHead scope="col">{t('contacts.list.status')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {contacts.map((c) => {
          const name = displayName(c) || t('contacts.list.unnamed');
          return (
            <TableRow key={c.id}>
              <TableCell className="font-medium">
                <Link
                  to="/contacts/$contactId"
                  params={{ contactId: c.id }}
                  className="underline-offset-4 hover:underline"
                  aria-label={t('contacts.list.open', { name })}
                >
                  {c.name || t('contacts.list.unnamed')}
                </Link>
              </TableCell>
              <TableCell>{c.email}</TableCell>
              <TableCell>{c.phone}</TableCell>
              <TableCell className="space-x-1">
                {c.blocked ? <Badge variant="destructive">{t('contacts.list.blocked')}</Badge> : null}
                {c.deleted ? <Badge variant="outline">{t('contacts.list.deletedBadge')}</Badge> : null}
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}
