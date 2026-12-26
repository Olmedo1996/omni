import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant, useCompanyMembers } from '@/modules/tenancy';
import { useContainer } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { type EmailOAuthProvider, emailOAuthError } from '../../domain/email';
import {
  AlreadyConnectedError,
  CredentialsRejectedError,
  ExternalIdInUseError,
  ExternalIdMismatchError,
  InboxNameTakenError,
  ProviderUnavailableError,
  UnknownProviderError,
  ValidationError,
} from '../../domain/errors';
import { ChannelStep, MembersStep, SettingsStep, type SettingsValues } from '../components/create-inbox-steps';
import { EmailOAuthButtons } from '../components/email-oauth-buttons';
import { ProviderFields } from '../components/provider-fields';
import { usePrivateAction } from '../hooks/private-action';
import { INBOXES_KEY, useEmailOAuthProviders, useProviders } from '../hooks/queries';
import { errorMessage, existingInboxId, fieldErrors } from '../view-models/messages';

loadLazyTexts();

const STEPS = ['channel', 'account', 'settings', 'members'] as const;
type Step = (typeof STEPS)[number];

const EMPTY_SETTINGS: SettingsValues = {
  name: '',
  replyPolicy: 'open',
  reopenWindowDays: '7',
  senderNameStyle: 'friendly',
  businessName: '',
};

/** Which step a server field error belongs to. */
function stepOfField(field: string): Step {
  return field.startsWith('config.') || field.startsWith('credentials.') ? 'account' : 'settings';
}

/** The step to send the person back to after a failure, or null to stay where they are. */
function stepToFix(error: unknown): Step | null {
  if (error instanceof ValidationError) return stepOfField(error.fields[0]?.field ?? '');
  if (error instanceof InboxNameTakenError) return 'settings';
  if (error instanceof UnknownProviderError) return 'channel';
  if (
    error instanceof CredentialsRejectedError ||
    error instanceof AlreadyConnectedError ||
    error instanceof ExternalIdInUseError ||
    error instanceof ExternalIdMismatchError
  ) {
    return 'account';
  }
  return null;
}

/**
 * /settings/inboxes/new (spec 0008 §9): channel, account, name and settings, members. The
 * credentials live only in this component's state until they are sent, and are wiped when the
 * person goes back, when the server rejects them and after a success.
 */
export function CreateInboxPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('inboxes.wizard.title');
  const c = useContainer();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const isAdmin = useActiveTenant().data?.role === 'admin';
  const providers = useProviders(isAdmin);
  const company = useCompanyMembers();

  // Back from a sign-in at Google or Microsoft that did not connect (spec 0044): the mailbox step.
  const search = useSearch({ strict: false }) as { channel?: string; oauth_error?: string };
  const back0 = search.channel === 'email';
  const [step, setStep] = useState<Step>(back0 ? 'account' : 'channel');
  const [providerKey, setProviderKey] = useState(back0 ? 'email' : '');
  const [oauthError, setOAuthError] = useState(emailOAuthError(search.oauth_error));
  const oauthProviders = useEmailOAuthProviders(isAdmin && providerKey === 'email');
  const [opening, setOpening] = useState<EmailOAuthProvider>();
  const [startError, setStartError] = useState<unknown>();
  const connectWith = async (p: EmailOAuthProvider) => {
    setOpening(p);
    setStartError(undefined);
    setOAuthError(null);
    try {
      window.location.assign(await c.inboxes.startEmailOAuth(p));
    } catch (e) {
      setStartError(e);
      setOpening(undefined);
    }
  };
  const [fields, setFields] = useState<Record<string, string>>({});
  const [settings, setSettings] = useState<SettingsValues>(EMPTY_SETTINGS);
  const [members, setMembers] = useState<string[]>([]);
  const create = usePrivateAction(c.inboxes.createInbox);

  const provider = providers.data?.find((p) => p.key === providerKey);
  const index = STEPS.indexOf(step);
  const errors = fieldErrors(create.error);
  const existing = existingInboxId(create.error);

  if (!isAdmin && providers.fetchStatus === 'idle') {
    return (
      <PageContainer>
        <PageHeader title={t('inboxes.wizard.title')} />
        <FormError message={t('inboxes.errors.forbidden')} />
      </PageContainer>
    );
  }

  /** Forgets what was typed for the secret fields of the provider. */
  const wipeSecrets = () =>
    setFields((values) => {
      const next = { ...values };
      for (const f of provider?.fields ?? []) if (f.kind === 'secret') delete next[f.key];
      return next;
    });

  const go = (to: Step) => {
    create.reset();
    setStep(to);
  };
  const back = () => {
    // Going back never brings the secrets back on screen: they are typed again.
    if (index <= 2) wipeSecrets();
    go(STEPS[index - 1] ?? 'channel');
  };
  const next = () => go(STEPS[index + 1] ?? 'members');

  const submit = async () => {
    if (!provider) return;
    const config: Record<string, string> = {};
    const credentials: Record<string, string> = {};
    for (const f of provider.fields) {
      if (!f.generated) (f.kind === 'secret' ? credentials : config)[f.key] = fields[f.key] ?? '';
    }
    const reopen = Number.parseInt(settings.reopenWindowDays, 10);
    const { value: created, error } = await create.run({
      provider: provider.key,
      config,
      credentials,
      name: settings.name,
      replyPolicy: settings.replyPolicy,
      reopenWindowDays: Number.isFinite(reopen) ? reopen : undefined,
      senderNameStyle: settings.senderNameStyle,
      businessName: settings.businessName,
      memberIds: members,
    });
    if (created) {
      wipeSecrets();
      void queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'list'] });
      void navigate({ to: '/settings/inboxes/$inboxId', params: { inboxId: created.id } });
      return;
    }
    // Take the person to the step where the problem is. A rejected account never keeps the
    // secrets: they are typed again.
    const to = stepToFix(error);
    if (to) {
      if (to === 'account') wipeSecrets();
      setStep(to);
    }
  };

  const failed = create.error;
  const showError = Boolean(failed);

  return (
    <PageContainer size="form">
      <PageHeader title={t('inboxes.wizard.title')} />
      <nav aria-label={t('inboxes.wizard.steps')}>
        <ol className="flex flex-wrap gap-3 text-sm">
          {STEPS.map((s, i) => (
            <li
              key={s}
              aria-current={s === step ? 'step' : undefined}
              className={s === step ? 'font-semibold' : 'text-muted-foreground'}
            >
              {i + 1}. {t(`inboxes.wizard.stepNames.${s}`)}
            </li>
          ))}
        </ol>
      </nav>
      <p className="text-muted-foreground text-sm" role="status">
        {t('inboxes.wizard.step', { current: index + 1, total: STEPS.length })}
      </p>

      {providers.isError ? <FormError message={translate(errorMessage(providers.error))} /> : null}
      {!providers.data && !providers.isError ? <p role="status">{t('common.loading')}</p> : null}

      {providers.data ? (
        <form
          noValidate
          aria-label={t('inboxes.wizard.title')}
          onSubmit={(e) => {
            e.preventDefault();
            if (step === 'members') void submit();
            else next();
          }}
          className="flex flex-col gap-4"
        >
          {step === 'channel' ? (
            <ChannelStep
              providers={providers.data}
              selected={providerKey}
              onSelect={(key) => {
                setProviderKey(key);
                setFields({});
              }}
            />
          ) : null}
          {step === 'account' && provider ? (
            <>
              {provider.key === 'email' ? (
                <>
                  {oauthError ? <FormError message={t(`inboxes.oauth.errors.${oauthError}`)} /> : null}
                  {startError ? <FormError message={translate(errorMessage(startError))} /> : null}
                  <EmailOAuthButtons
                    providers={oauthProviders.data ?? []}
                    pending={opening}
                    onConnect={(p) => void connectWith(p)}
                  />
                </>
              ) : null}
              <p className="text-muted-foreground text-sm">{t('inboxes.wizard.account.goneBack')}</p>
              <ProviderFields
                provider={provider}
                values={fields}
                onChange={(key, value) => setFields((v) => ({ ...v, [key]: value }))}
                errors={errors}
                idPrefix="wizard"
              />
            </>
          ) : null}
          {step === 'settings' ? (
            <SettingsStep
              values={settings}
              errors={errors}
              onChange={(changes) => setSettings((s) => ({ ...s, ...changes }))}
            />
          ) : null}
          {step === 'members' ? (
            <MembersStep
              people={(company.data ?? []).map((m) => ({
                userId: m.userId,
                displayName: m.displayName,
                email: m.email,
              }))}
              chosen={members}
              onToggle={(userId, on) =>
                setMembers((list) => (on ? [...list, userId] : list.filter((u) => u !== userId)))
              }
            />
          ) : null}

          {showError ? (
            <FormError message={translate(errorMessage(failed))}>
              {failed instanceof ProviderUnavailableError ? (
                <Button type="button" variant="outline" onClick={() => void submit()} disabled={create.pending}>
                  {t('inboxes.wizard.retry')}
                </Button>
              ) : null}
              {existing ? (
                <Link to="/settings/inboxes/$inboxId" params={{ inboxId: existing }} className="underline">
                  {t('inboxes.wizard.openExisting')}
                </Link>
              ) : null}
            </FormError>
          ) : null}

          <div className="flex flex-wrap gap-2">
            {index > 0 ? (
              <Button type="button" variant="outline" onClick={back} disabled={create.pending}>
                {t('inboxes.wizard.back')}
              </Button>
            ) : (
              <Button asChild variant="outline">
                <Link to="/settings/inboxes">{t('inboxes.wizard.cancel')}</Link>
              </Button>
            )}
            {step === 'members' ? (
              <Button type="submit" disabled={create.pending || !provider}>
                {create.pending ? t('inboxes.wizard.creating') : t('inboxes.wizard.create')}
              </Button>
            ) : (
              <Button type="submit" disabled={step === 'channel' && !provider}>
                {t('inboxes.wizard.next')}
              </Button>
            )}
          </div>
        </form>
      ) : null}
    </PageContainer>
  );
}
