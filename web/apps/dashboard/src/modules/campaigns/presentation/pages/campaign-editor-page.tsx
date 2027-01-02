import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { type FormEvent, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Choices, type ListAddress, ListFilterBar, ListViews } from '@/modules/attributes';
import { useInboxes } from '@/modules/inboxes';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  type Channel,
  CONTACT_FIELDS,
  type ConsentMode,
  type Draft,
  draftOf,
  emptyDraft,
  fillPreview,
  NAME_MAX,
  providerOf,
  RATE_MAX,
  RATE_MIN,
  unknownFields,
  type Variable,
  variablesComplete,
} from '../../domain/campaign';
import { CampaignConflictError, CampaignValidationError } from '../../domain/errors';
import { ChoiceCards } from '../components/choice-cards';
import { ReachCard } from '../components/reach-card';
import { StepSection } from '../components/step-section';
import { useCampaign, usePreview, useSaveDraft, useTemplates } from '../hooks/queries';
import { type EditorErrorKey, fieldText } from '../view-models/labels';
import { EmailMessageFields } from './email-message-fields';

loadLazyTexts();

const TEXT = '__text';
const FIELDS: string[] = [...CONTACT_FIELDS];

/** /campaigns/new and /campaigns/$id/edit (spec 0059 §9): the three steps of a draft. */
export function CampaignEditorPage() {
  const { campaignId } = useParams({ strict: false }) as { campaignId?: string };
  const existing = useCampaign(campaignId ?? '', Boolean(campaignId));
  if (campaignId && existing.isPending) {
    return (
      <PageContainer size="form">
        <Skeleton className="h-64" />
      </PageContainer>
    );
  }
  return <Editor key={existing.data?.id ?? 'new'} campaign={existing.data} />;
}

function Editor({ campaign }: { campaign?: Awaited<ReturnType<typeof useCampaign>>['data'] }) {
  const { t } = useTranslation();
  useDocumentTitle(campaign ? 'campaigns.editor.editTitle' : 'campaigns.editor.newTitle');
  const navigate = useNavigate();
  const [draft, setDraft] = useState<Draft>(() => (campaign ? draftOf(campaign) : emptyDraft()));
  const [address, setAddress] = useState<ListAddress>(() => ({ filter: draft.audienceFilter || undefined }));
  const [tried, setTried] = useState(false);
  const save = useSaveDraft();
  const set = (patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch }));

  const inboxes = useInboxes(false).data;
  const email = draft.channel === 'email';
  const usable = useMemo(
    () => (inboxes ?? []).filter((i) => i.connection.provider === providerOf(draft.channel) && !i.archived),
    [inboxes, draft.channel],
  );
  // A single inbox of the channel is the one.
  useEffect(() => {
    const only = usable.length === 1 ? usable[0] : undefined;
    if (only) setDraft((d) => (d.inboxId ? d : { ...d, inboxId: only.id }));
  }, [usable]);
  const setChannel = (channel: Channel) =>
    setDraft((d) =>
      d.channel === channel ? d : { ...d, channel, inboxId: '', templateName: '', templateLanguage: '', variables: {} },
    );
  const choices = useMemo<Choices>(() => {
    const providers = [...new Set((inboxes ?? []).map((i) => i.connection.provider))].sort();
    return { channel: providers.map((p) => ({ value: p, label: p })) };
  }, [inboxes]);

  const templates = useTemplates(email ? '' : draft.inboxId);
  const template = templates.data?.find((x) => x.name === draft.templateName && x.language === draft.templateLanguage);
  const keys = template?.variables ?? Object.keys(draft.variables);
  const filter = address.filter ?? '';
  const preview = usePreview(filter, draft.consentMode, draft.channel, true);

  const setVariable = (key: string, v: Variable) => set({ variables: { ...draft.variables, [key]: v } });
  const label = (field: string) => fieldText(t, field, (k) => k);
  const verr = save.error instanceof CampaignValidationError ? save.error : null;
  const fieldError = (field: EditorErrorKey): string | undefined => {
    const code = verr?.code(field);
    if (!code) return undefined;
    return code === 'audience_empty'
      ? t('campaigns.editor.errors.audience_empty')
      : t(`campaigns.editor.errors.${field}`);
  };

  const messageReady = email
    ? draft.emailSubject.trim() !== '' &&
      draft.emailBody.trim() !== '' &&
      unknownFields(draft.emailSubject).length === 0 &&
      unknownFields(draft.emailBody).length === 0
    : draft.templateName !== '' && variablesComplete(keys, draft.variables);
  const ready = draft.name.trim() !== '' && draft.inboxId !== '' && messageReady;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (!ready) return;
    const out: Draft = {
      ...draft,
      name: draft.name.trim(),
      audienceFilter: filter,
      // Only the template's variables go.
      variables: email ? {} : Object.fromEntries(keys.map((k) => [k, draft.variables[k] ?? { text: '' }])),
      emailSubject: draft.emailSubject.trim(),
    };
    save.mutate(
      { draft: out, campaign },
      { onSuccess: (c) => void navigate({ to: '/sales/campaigns/$campaignId', params: { campaignId: c.id } }) },
    );
  };

  return (
    <PageContainer size="form">
      <PageHeader title={campaign ? t('campaigns.editor.editTitle') : t('campaigns.editor.newTitle')} />
      <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
        <StepSection number={1} title={t('campaigns.editor.step1')} hint={t('campaigns.editor.step1Hint')}>
          <TextField
            id="campaign-name"
            label={t('campaigns.editor.name')}
            hint={t('campaigns.editor.nameHint')}
            value={draft.name}
            maxLength={NAME_MAX}
            onChange={(e) => set({ name: e.target.value })}
            error={(tried && !draft.name.trim() ? t('campaigns.editor.required') : undefined) ?? fieldError('name')}
          />
          <ChoiceCards<Channel>
            name="campaign-channel"
            legend={t('campaigns.editor.channel')}
            value={draft.channel}
            onChange={setChannel}
            choices={[
              {
                value: 'whatsapp',
                label: t('campaigns.editor.channelWhatsApp'),
                hint: t('campaigns.editor.channelWhatsAppHint'),
              },
              {
                value: 'email',
                label: t('campaigns.editor.channelEmail'),
                hint: t('campaigns.editor.channelEmailHint'),
              },
            ]}
          />
          {inboxes && usable.length === 0 ? (
            <FormError message={t(email ? 'campaigns.editor.noEmailInboxes' : 'campaigns.editor.noInboxes')} />
          ) : (
            <SelectField
              id="campaign-inbox"
              label={t(email ? 'campaigns.editor.inboxEmail' : 'campaigns.editor.inbox')}
              value={draft.inboxId}
              onValueChange={(v) => set({ inboxId: v, templateName: '', templateLanguage: '', variables: {} })}
              options={usable.map((i) => ({ value: i.id, label: i.name }))}
              error={(tried && !draft.inboxId ? t('campaigns.editor.required') : undefined) ?? fieldError('inbox_id')}
            />
          )}
          {email ? (
            <EmailMessageFields
              subject={draft.emailSubject}
              body={draft.emailBody}
              onChange={set}
              fieldLabel={label}
              subjectError={
                (tried && !draft.emailSubject.trim() ? t('campaigns.editor.required') : undefined) ??
                fieldError('email_subject')
              }
              bodyError={
                (tried && !draft.emailBody.trim() ? t('campaigns.editor.required') : undefined) ??
                fieldError('email_body')
              }
            />
          ) : null}
          {!email && draft.inboxId ? (
            templates.isPending ? (
              <p className="text-sm text-muted-foreground">{t('campaigns.editor.templatesLoading')}</p>
            ) : templates.isError ? (
              <FormError message={t('campaigns.editor.templatesError')} />
            ) : (templates.data ?? []).length === 0 ? (
              <FormError message={t('campaigns.editor.noTemplates')} />
            ) : (
              <SelectField
                id="campaign-template"
                label={t('campaigns.editor.template')}
                placeholder={t('campaigns.editor.templatePlaceholder')}
                value={draft.templateName ? `${draft.templateName}|${draft.templateLanguage}` : ''}
                onValueChange={(v) => {
                  const [name = '', language = ''] = v.split('|');
                  const picked = templates.data?.find((x) => x.name === name && x.language === language);
                  // Each variable starts as the contact's first name, the most common one.
                  const vars = Object.fromEntries((picked?.variables ?? []).map((k) => [k, { field: 'first_name' }]));
                  set({ templateName: name, templateLanguage: language, variables: vars });
                }}
                options={(templates.data ?? []).map((x) => ({
                  value: `${x.name}|${x.language}`,
                  label: `${x.name} · ${x.language}`,
                }))}
                error={
                  (tried && !draft.templateName ? t('campaigns.editor.required') : undefined) ??
                  fieldError('template_name')
                }
              />
            )
          ) : null}
          {!email && template && keys.length > 0 ? (
            <fieldset className="flex flex-col gap-3">
              <legend className="text-sm font-medium">{t('campaigns.editor.variables')}</legend>
              <p className="text-sm text-muted-foreground">{t('campaigns.editor.variablesHint')}</p>
              {keys.map((k) => {
                const v = draft.variables[k] ?? { field: 'first_name' };
                const isText = 'text' in v;
                return (
                  <div key={k} className="grid gap-3 sm:grid-cols-2">
                    <SelectField
                      id={`campaign-var-${k}`}
                      label={t('campaigns.editor.source', { key: k })}
                      value={isText ? TEXT : v.field}
                      onValueChange={(x) => setVariable(k, x === TEXT ? { text: '' } : { field: x })}
                      options={[
                        ...FIELDS.map((f) => ({ value: f, label: label(f) })),
                        { value: TEXT, label: t('campaigns.editor.sourceText') },
                      ]}
                    />
                    {isText ? (
                      <TextField
                        id={`campaign-text-${k}`}
                        label={t('campaigns.editor.text', { key: k })}
                        value={v.text}
                        maxLength={1024}
                        onChange={(e) => setVariable(k, { text: e.target.value })}
                        error={tried && !v.text.trim() ? t('campaigns.editor.required') : undefined}
                      />
                    ) : null}
                  </div>
                );
              })}
            </fieldset>
          ) : null}
          {!email && template ? (
            <div className="flex flex-col gap-1">
              <span className="text-sm font-medium">{t('campaigns.editor.preview')}</span>
              <p className="max-w-prose whitespace-pre-wrap rounded-lg bg-muted/60 p-3 text-sm">
                {fillPreview(
                  template.body,
                  Object.fromEntries(keys.map((k) => [k, draft.variables[k] ?? { field: 'first_name' }])),
                  label,
                )}
              </p>
            </div>
          ) : null}
        </StepSection>

        <StepSection number={2} title={t('campaigns.editor.step2')} hint={t('campaigns.editor.step2Hint')}>
          <ListViews type="contact" active={address.view ?? null} onOpen={setAddress} />
          <ListFilterBar type="contact" address={address} choices={choices} onChange={setAddress} />
          {!address.filter ? (
            <p className="text-sm text-muted-foreground">{t('campaigns.editor.audienceAll')}</p>
          ) : null}
          {fieldError('audience_filter') ? <FormError message={fieldError('audience_filter')} /> : null}
        </StepSection>

        <StepSection number={3} title={t('campaigns.editor.step3')} hint={t('campaigns.editor.step3Hint')}>
          <ChoiceCards<ConsentMode>
            name="campaign-consent"
            legend={t('campaigns.editor.consent')}
            value={draft.consentMode}
            onChange={(v) => set({ consentMode: v })}
            choices={[
              {
                value: 'granted',
                label: t('campaigns.editor.consentGranted'),
                hint: t('campaigns.editor.consentGrantedHint'),
              },
              {
                value: 'not_revoked',
                label: t('campaigns.editor.consentNotRevoked'),
                hint: t('campaigns.editor.consentNotRevokedHint'),
              },
            ]}
          />
          <TextField
            id="campaign-rate"
            type="number"
            label={t('campaigns.editor.rate')}
            hint={t('campaigns.editor.rateHint')}
            min={RATE_MIN}
            max={RATE_MAX}
            value={String(draft.ratePerMinute)}
            onChange={(e) => set({ ratePerMinute: Number(e.target.value) || 0 })}
            error={fieldError('rate_per_minute')}
          />
          <ReachCard preview={preview.data} loading={preview.isFetching} rate={draft.ratePerMinute} />
        </StepSection>

        {tried && !ready ? (
          <FormError message={t(email ? 'campaigns.editor.incompleteEmail' : 'campaigns.editor.incomplete')} />
        ) : null}
        {save.error && !verr ? (
          <FormError
            message={
              save.error instanceof CampaignConflictError
                ? t('campaigns.editor.errors.conflict')
                : t('campaigns.editor.errors.generic')
            }
          />
        ) : null}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? t('campaigns.editor.saving') : t('campaigns.editor.save')}
          </Button>
          <Button type="button" variant="ghost" asChild>
            {campaign ? (
              <Link to="/sales/campaigns/$campaignId" params={{ campaignId: campaign.id }}>
                {t('campaigns.editor.cancel')}
              </Link>
            ) : (
              <Link to="/sales/campaigns">{t('campaigns.editor.cancel')}</Link>
            )}
          </Button>
        </div>
      </form>
    </PageContainer>
  );
}
