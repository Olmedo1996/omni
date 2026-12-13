import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { MailIcon, PhoneIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { contactDisplayName, useContact } from '@/modules/contacts';

/** The contact of the open conversation, always next to it (spec 0015 §9). */
export function ContactPanel({ contactId }: { contactId: string }) {
  const { t } = useTranslation();
  const q = useContact(contactId);
  if (q.isPending) {
    return (
      <div className="flex flex-col gap-3 p-4" aria-busy="true">
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-4 w-40" />
      </div>
    );
  }
  if (q.isError) return <p className="p-4 text-sm text-muted-foreground">{t('conversations.contact.error')}</p>;
  const c = q.data;
  return (
    <section aria-label={t('conversations.contact.title')} className="flex flex-col gap-3 p-4 text-sm">
      <h2 className="text-base font-semibold">{contactDisplayName(c) || t('conversations.row.unknownContact')}</h2>
      {c.email ? (
        <p className="flex items-center gap-2 text-muted-foreground">
          <MailIcon className="size-4" aria-hidden="true" />
          {c.email}
        </p>
      ) : null}
      {c.phone ? (
        <p className="flex items-center gap-2 text-muted-foreground">
          <PhoneIcon className="size-4" aria-hidden="true" />
          {c.phone}
        </p>
      ) : null}
      {c.blocked ? <p className="text-destructive">{t('conversations.contact.blocked')}</p> : null}
      <Link
        to="/contacts/$contactId"
        params={{ contactId: c.id }}
        className="text-primary underline-offset-4 hover:underline"
      >
        {t('conversations.contact.open')}
      </Link>
    </section>
  );
}
