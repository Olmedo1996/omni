import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import type { Consent, ConsentEvent } from '../../domain/campaign';
import { useConsentEvents, useSetConsent } from '../hooks/queries';

loadLazyTexts();

/**
 * The marketing consent of a contact (spec 0059 §5.3) on its page: where it stands, a change by
 * a person with how the contact said it, and the history, keywords and links included.
 */
export function ConsentSection({
  contactId,
  consent,
  canEdit,
  onChanged,
}: {
  contactId: string;
  consent: Consent;
  canEdit: boolean;
  /** Read the contact again: its consent changed. */
  onChanged: () => void;
}) {
  const { t, i18n } = useTranslation();
  const events = useConsentEvents(contactId);
  const [target, setTarget] = useState<'granted' | 'revoked' | null>(null);
  const [note, setNote] = useState('');
  const set = useSetConsent(contactId, () => {
    setTarget(null);
    setNote('');
    onChanged();
  });
  const fmt = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (target) set.mutate({ status: target, note: note.trim() });
  };
  const by = (ev: ConsentEvent) => {
    if (ev.source === 'agent')
      return ev.actorName
        ? t('campaigns.consent.by.agent', { name: ev.actorName })
        : t('campaigns.consent.by.agentUnknown');
    if (ev.source === 'keyword' || ev.source === 'email_link' || ev.source === 'api')
      return t(`campaigns.consent.by.${ev.source}`);
    return '';
  };

  return (
    <SectionCard title={t('campaigns.consent.title')} description={t('campaigns.consent.hint')}>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={consent === 'granted' ? 'default' : consent === 'revoked' ? 'destructive' : 'outline'}>
          {t(`campaigns.consent.state.${consent}`)}
        </Badge>
        {canEdit && consent !== 'granted' ? (
          <Button size="sm" variant="outline" onClick={() => setTarget('granted')}>
            {t('campaigns.consent.grant')}
          </Button>
        ) : null}
        {canEdit && consent !== 'revoked' ? (
          <Button size="sm" variant="ghost" onClick={() => setTarget('revoked')}>
            {t('campaigns.consent.revoke')}
          </Button>
        ) : null}
      </div>
      {target ? (
        <form className="flex flex-col gap-3" onSubmit={submit}>
          <TextField
            id="consent-note"
            label={t('campaigns.consent.note')}
            placeholder={t('campaigns.consent.notePlaceholder')}
            value={note}
            maxLength={280}
            onChange={(e) => setNote(e.target.value)}
          />
          <div className="flex gap-2">
            <Button type="submit" size="sm" disabled={set.isPending}>
              {target === 'granted' ? t('campaigns.consent.grant') : t('campaigns.consent.revoke')}
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={() => setTarget(null)}>
              {t('campaigns.consent.cancel')}
            </Button>
          </div>
          {set.isError ? <FormError message={t('campaigns.consent.error')} /> : null}
        </form>
      ) : null}
      <div className="flex flex-col gap-1">
        <h3 className="text-sm font-medium">{t('campaigns.consent.history')}</h3>
        {(events.data ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('campaigns.consent.noHistory')}</p>
        ) : (
          <ul className="flex flex-col gap-1 text-sm">
            {(events.data ?? []).map((ev) => (
              <li key={ev.id} className="flex flex-col">
                <span>
                  <span className="font-medium">{t(`campaigns.consent.event.${ev.status}`)}</span> {by(ev)}
                  <span className="text-muted-foreground"> · {fmt.format(ev.createdAt)}</span>
                </span>
                {ev.note ? <span className="text-muted-foreground">{ev.note}</span> : null}
              </li>
            ))}
          </ul>
        )}
      </div>
    </SectionCard>
  );
}
