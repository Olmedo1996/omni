import { Alert, AlertDescription } from '@omni/ui/components/alert';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { lazy, Suspense, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { AssignmentQueueSection } from '@/modules/assignments';
import { InboxAutoReplies } from '@/modules/automations';
import { InboxCallSettings } from '@/modules/calls';
import { InboxCsatSettings } from '@/modules/csat';
import { useActiveTenant, useCompanyMembers } from '@/modules/tenancy';
import { useContainer } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { emailAuthOf, emailOAuthError } from '../../domain/email';
import { VersionConflictError } from '../../domain/errors';
import type { ReceiptStatus } from '../../domain/webhooks';
import { AssignmentPanel } from '../components/assignment-panel';
import { ConnectionPanel } from '../components/connection-panel';
import { GeneralForm } from '../components/general-form';
import { HealthPanel } from '../components/health-panel';
import { InboxTabs, type TabId } from '../components/inbox-tabs';
import { MembersPanel } from '../components/members-panel';
import { RotateWebhookSection } from '../components/rotate-webhook-section';
import { StatusBadge } from '../components/status-badge';
import { WebhooksPanel } from '../components/webhooks-panel';
import { useCheckNow, useInboxHealth, useRotateWebhookToken } from '../hooks/health';
import {
  useAddMembers,
  useArchive,
  useDisconnect,
  useRegisterWebhook,
  useRemoveMember,
  useUpdateInbox,
  useUpdateMember,
} from '../hooks/mutations';
import { usePrivateAction } from '../hooks/private-action';
import { INBOXES_KEY, useInbox, useInboxMembers, useProviders } from '../hooks/queries';
import { useReplayReceipt, useWebhookDiagnostics } from '../hooks/webhooks';
import { errorMessage, fieldErrors } from '../view-models/messages';

loadLazyTexts();

const MEMBER_TABS: readonly TabId[] = ['general', 'members', 'assignment', 'connection'];
const ADMIN_TABS: readonly TabId[] = [...MEMBER_TABS, 'autoReplies', 'survey', 'health', 'webhooks'];
/** A WhatsApp inbox also takes calls (spec 0069): its tab comes after the survey. */
const WHATSAPP_TABS: readonly TabId[] = [...MEMBER_TABS, 'autoReplies', 'survey', 'calls', 'health', 'webhooks'];
/** A web chat inbox (spec 0028): its own settings come after General, for admins only. */
const WEBCHAT_TABS: readonly TabId[] = [
  'general',
  'appearance',
  'prechat',
  'security',
  'install',
  'members',
  'assignment',
  'connection',
  'autoReplies',
  'survey',
  'health',
  'webhooks',
];
const WEBCHAT_SECTIONS = ['appearance', 'prechat', 'security', 'install'] as const;
type WebchatTab = (typeof WEBCHAT_SECTIONS)[number];
const isWebchatTab = (tab: TabId): tab is WebchatTab => (WEBCHAT_SECTIONS as readonly string[]).includes(tab);

// Only web chat inboxes use these tabs: they load when one opens.
const WebchatSection = lazy(() => import('./webchat-tabs').then((m) => ({ default: m.WebchatSection })));
const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

/** /settings/inboxes/$inboxId (spec 0008 §9): General, Members and Connection tabs. */
export function InboxDetailPage() {
  const { inboxId } = useParams({ strict: false }) as { inboxId: string };
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('inboxes.list.title');
  // Back from a sign-in at Google or Microsoft (spec 0044): its outcome, on the connection tab.
  const search = useSearch({ strict: false }) as { connected?: string; reconnected?: string; oauth_error?: string };
  const oauthError = emailOAuthError(search.oauth_error);
  const [tab, setTab] = useState<TabId>(oauthError || search.reconnected ? 'connection' : 'general');
  const inbox = useInbox(inboxId);

  if (inbox.isError) {
    return (
      <PageContainer>
        <FormError message={translate(errorMessage(inbox.error))} />
        <Button asChild variant="outline">
          <Link to="/settings/inboxes">{t('inboxes.detail.back')}</Link>
        </Button>
      </PageContainer>
    );
  }
  if (!inbox.data) {
    return (
      <PageContainer>
        <p role="status">{t('common.loading')}</p>
      </PageContainer>
    );
  }
  const data = inbox.data;
  return (
    <PageContainer>
      <PageHeader title={data.name} />
      <div className="flex flex-wrap items-center gap-3">
        <StatusBadge inbox={data} />
        <Link to="/settings/inboxes" className="text-sm underline-offset-4 hover:underline">
          {t('inboxes.detail.back')}
        </Link>
        {data.myAccess === 'admin' ? (
          // Spec 0050 §9: the changes of this inbox in the audit log.
          <Link
            to="/settings/audit"
            search={{ target_type: 'inbox', target_id: data.id }}
            className="text-sm underline-offset-4 hover:underline"
          >
            {t('common.auditLink')}
          </Link>
        ) : null}
      </div>
      {data.archived ? <p className="text-muted-foreground">{t('inboxes.detail.archivedNotice')}</p> : null}
      {search.connected ? <FormStatus>{t('inboxes.oauth.connected')}</FormStatus> : null}
      {search.reconnected ? <FormStatus>{t('inboxes.oauth.reconnected')}</FormStatus> : null}
      {oauthError ? <FormError message={t(`inboxes.oauth.errors.${oauthError}`)} /> : null}
      {!data.archived && data.connection.status === 'active' && data.healthState === 'problem' ? (
        <Alert variant="destructive">
          <AlertDescription>
            {data.myAccess === 'admin' ? t('inboxHealth.banner') : t('inboxHealth.bannerAgent')}
          </AlertDescription>
        </Alert>
      ) : null}
      <InboxTabs
        tabs={
          data.myAccess !== 'admin'
            ? MEMBER_TABS
            : data.connection.provider === 'webchat'
              ? WEBCHAT_TABS
              : data.connection.provider === 'whatsapp'
                ? WHATSAPP_TABS
                : ADMIN_TABS
        }
        selected={tab}
        onSelect={setTab}
      >
        {tab === 'general' ? <GeneralTab id={inboxId} /> : null}
        {tab === 'members' ? <MembersTab id={inboxId} /> : null}
        {tab === 'assignment' ? <AssignmentTab id={inboxId} /> : null}
        {tab === 'connection' ? <ConnectionTab id={inboxId} /> : null}
        {tab === 'health' && data.myAccess === 'admin' ? <HealthTab id={inboxId} /> : null}
        {tab === 'webhooks' && data.myAccess === 'admin' ? <WebhooksTab id={inboxId} /> : null}
        {tab === 'autoReplies' && data.myAccess === 'admin' ? <InboxAutoReplies inboxId={inboxId} /> : null}
        {tab === 'survey' && data.myAccess === 'admin' ? (
          <InboxCsatSettings inboxId={inboxId} readOnly={data.archived} />
        ) : null}
        {tab === 'calls' && data.myAccess === 'admin' && data.connection.provider === 'whatsapp' ? (
          <InboxCallSettings inboxId={inboxId} readOnly={data.archived} />
        ) : null}
        {isWebchatTab(tab) && data.myAccess === 'admin' && data.connection.provider === 'webchat' ? (
          <Suspense fallback={<p role="status">{t('common.loading')}</p>}>
            <WebchatSection inboxId={inboxId} section={tab} timeZone={timeZone()} />
          </Suspense>
        ) : null}
      </InboxTabs>
    </PageContainer>
  );
}

function GeneralTab({ id }: { id: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const inbox = useInbox(id).data;
  const update = useUpdateInbox(id);
  const archive = useArchive(id);
  const providers = useProviders(inbox?.myAccess === 'admin');
  if (!inbox) return null;
  const canEdit = inbox.myAccess === 'admin' && !inbox.archived;
  const caps = providers.data?.find((p) => p.key === inbox.connection.provider)?.capabilities;
  const hours = caps?.humanAgentWindowHours ?? 0;
  return (
    <div className="flex flex-col gap-6">
      <GeneralForm
        inbox={inbox}
        canEdit={canEdit}
        pending={update.isPending}
        saved={update.isSuccess}
        error={update.error ? errorMessage(update.error) : undefined}
        conflict={update.error instanceof VersionConflictError}
        fieldErrors={fieldErrors(update.error)}
        onSubmit={(changes) => update.mutate({ changes, version: inbox.version })}
        humanAgentDays={Math.floor(hours / 24)}
        comments={caps?.comments === true}
        onReload={() => {
          update.reset();
          void queryClient.invalidateQueries({ queryKey: INBOXES_KEY });
        }}
      />
      {canEdit ? (
        <div className="flex flex-col gap-2">
          <FormError message={archive.error ? translate(errorMessage(archive.error)) : undefined} />
          <div>
            <ConfirmDialog
              trigger={
                <Button type="button" variant="destructive" disabled={archive.isPending}>
                  {t('inboxes.general.archive')}
                </Button>
              }
              title={t('inboxes.general.archiveConfirm', { name: inbox.name })}
              description={t('inboxes.general.archiveDescription')}
              confirmLabel={t('inboxes.general.yesArchive')}
              cancelLabel={t('inboxes.general.cancel')}
              onConfirm={() =>
                archive.mutate(undefined, { onSuccess: () => void navigate({ to: '/settings/inboxes' }) })
              }
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}

function MembersTab({ id }: { id: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const inbox = useInbox(id).data;
  const members = useInboxMembers(id);
  const company = useCompanyMembers();
  const add = useAddMembers(id);
  const remove = useRemoveMember(id);
  const candidates = useMemo(() => {
    const inside = new Set((members.data ?? []).map((m) => m.userId));
    return (company.data ?? [])
      .filter((m) => !inside.has(m.userId))
      .map((m) => ({ userId: m.userId, displayName: m.displayName }));
  }, [members.data, company.data]);
  if (!inbox) return null;
  if (members.isError) return <FormError message={translate(errorMessage(members.error))} />;
  if (!members.data) return <p role="status">{t('common.loading')}</p>;
  const error = add.error ?? remove.error;
  return (
    <MembersPanel
      members={members.data}
      candidates={candidates}
      canManage={inbox.myAccess === 'admin' && !inbox.archived}
      busy={add.isPending || remove.isPending}
      error={error ? errorMessage(error) : undefined}
      onAdd={(userId) => {
        remove.reset();
        add.mutate([userId]);
      }}
      onRemove={(userId) => {
        add.reset();
        remove.mutate(userId);
      }}
    />
  );
}

function AssignmentTab({ id }: { id: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const inbox = useInbox(id).data;
  const members = useInboxMembers(id);
  const role = useActiveTenant().data?.role;
  const update = useUpdateInbox(id);
  const member = useUpdateMember(id);
  if (!inbox) return null;
  if (members.isError) return <FormError message={translate(errorMessage(members.error))} />;
  if (!members.data) return <p role="status">{t('common.loading')}</p>;
  // The queue is for whoever manages the inbox and for its supervisors (spec 0027 §3).
  const seesQueue = inbox.myAccess === 'admin' || role === 'supervisor';
  return (
    <div className="flex flex-col gap-8">
      <AssignmentPanel
        key={inbox.version}
        inbox={inbox}
        members={members.data}
        canEdit={inbox.myAccess === 'admin' && !inbox.archived}
        pending={update.isPending}
        saved={update.isSuccess}
        error={update.error ? errorMessage(update.error) : undefined}
        fieldErrors={fieldErrors(update.error)}
        onSubmit={(changes) => update.mutate({ changes, version: inbox.version })}
        savingMember={member.isPending ? (member.variables?.userId ?? null) : null}
        memberError={member.error ? errorMessage(member.error) : undefined}
        onMemberChange={(userId, autoAssign) => member.mutate({ userId, autoAssign })}
      />
      {seesQueue && !inbox.archived ? (
        <section aria-labelledby="inbox-assignment-queue" className="flex flex-col gap-3">
          <h2 id="inbox-assignment-queue" className="font-medium">
            {t('assignment.queue.title')}
          </h2>
          <AssignmentQueueSection inboxId={id} />
        </section>
      ) : null}
    </div>
  );
}

function ConnectionTab({ id }: { id: string }) {
  const c = useContainer();
  const translate = useTranslateMessage();
  const queryClient = useQueryClient();
  const inbox = useInbox(id).data;
  const isAdmin = inbox?.myAccess === 'admin';
  const providers = useProviders(isAdmin);
  const disconnect = useDisconnect(id);
  const register = useRegisterWebhook(id);
  const [reconnected, setReconnected] = useState(false);
  // Credentials: no mutation cache, nothing kept after the call.
  const reconnect = usePrivateAction((config: Record<string, string>, credentials: Record<string, string>) =>
    c.inboxes.reconnect(id, { config, credentials }),
  );
  const [replaced, setReplaced] = useState(false);
  const replace = usePrivateAction((credentials: Record<string, string>) =>
    c.inboxes.replaceCredentials(id, credentials),
  );
  const rotate = useRotateWebhookToken(id);
  const [opening, setOpening] = useState(false);
  const [startError, setStartError] = useState<unknown>();
  const auth = emailAuthOf(inbox?.connection.config);
  const canRotate = (isAdmin ?? false) && inbox?.connection.status === 'active' && !inbox.archived;
  const health = useInboxHealth(id, canRotate);
  if (!inbox) return null;
  const provider = providers.data?.find((p) => p.key === inbox.connection.provider);
  return (
    <div className="flex flex-col gap-6">
      <ConnectionPanel
        inbox={inbox}
        canManage={isAdmin ?? false}
        provider={provider}
        timeZone={Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'}
        busy={disconnect.isPending || register.isPending}
        error={disconnect.error ? errorMessage(disconnect.error) : undefined}
        reconnecting={reconnect.pending}
        reconnectError={reconnect.error ? errorMessage(reconnect.error) : undefined}
        reconnectFieldErrors={fieldErrors(reconnect.error)}
        reconnected={reconnected}
        onDisconnect={() => {
          setReconnected(false);
          setReplaced(false);
          register.reset();
          disconnect.mutate();
        }}
        registering={register.isPending}
        registerError={register.error ? errorMessage(register.error) : undefined}
        onRegisterWebhook={() => register.mutate()}
        oauth={
          auth
            ? {
                provider: auth,
                pending: opening,
                error: startError ? errorMessage(startError) : undefined,
                onReconnect: () => {
                  setOpening(true);
                  setStartError(undefined);
                  c.inboxes.startEmailOAuth(auth, id).then(
                    (url) => window.location.assign(url),
                    (e: unknown) => {
                      setStartError(e);
                      setOpening(false);
                    },
                  );
                },
              }
            : undefined
        }
        replacing={replace.pending}
        replaceError={replace.error ? errorMessage(replace.error) : undefined}
        replaceFieldErrors={fieldErrors(replace.error)}
        replaced={replaced}
        onReplaceCredentials={async (credentials) => {
          setReplaced(false);
          const { value: saved } = await replace.run(credentials);
          if (!saved) return false;
          queryClient.setQueryData([...INBOXES_KEY, 'detail', id], saved);
          void queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'list'] });
          setReplaced(true);
          return true;
        }}
        onReconnect={async (config, credentials) => {
          setReconnected(false);
          const { value: saved } = await reconnect.run(config, credentials);
          if (!saved) return false;
          queryClient.setQueryData([...INBOXES_KEY, 'detail', id], saved);
          void queryClient.invalidateQueries({ queryKey: [...INBOXES_KEY, 'list'] });
          setReconnected(true);
          return true;
        }}
      />
      {canRotate && !provider?.capabilities.email ? (
        <RotateWebhookSection
          registers={provider?.capabilities.webhookRegistration ?? false}
          previousValidUntil={health.data?.previousTokenValidUntil ?? null}
          timeZone={timeZone()}
          rotating={rotate.isPending}
          result={rotate.data ?? null}
          error={rotate.error ? translate(errorMessage(rotate.error)) : undefined}
          onRotate={() => rotate.mutate()}
        />
      ) : null}
    </div>
  );
}

function HealthTab({ id }: { id: string }) {
  const translate = useTranslateMessage();
  const { t } = useTranslation();
  const inbox = useInbox(id).data;
  const health = useInboxHealth(id);
  const check = useCheckNow(id);
  const update = useUpdateInbox(id);
  if (health.isError) return <FormError message={translate(errorMessage(health.error))} />;
  if (!inbox || !health.data) return <p role="status">{t('common.loading')}</p>;
  return (
    <HealthPanel
      health={health.data}
      timeZone={timeZone()}
      canManage={!inbox.archived}
      requesting={check.isPending}
      queued={check.isSuccess}
      checkError={check.error ? translate(errorMessage(check.error)) : undefined}
      onCheck={() => check.mutate()}
      savingSilence={update.isPending}
      silenceSaved={update.isSuccess}
      silenceError={update.error ? translate(errorMessage(update.error)) : undefined}
      onSaveSilence={(hours) =>
        update.mutate(
          { changes: { silenceAlertHours: hours }, version: inbox.version },
          { onSuccess: () => void health.refetch() },
        )
      }
    />
  );
}

function WebhooksTab({ id }: { id: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [status, setStatus] = useState<ReceiptStatus | undefined>(undefined);
  const diagnostics = useWebhookDiagnostics(id, status);
  const replay = useReplayReceipt(id);
  if (diagnostics.isError) return <FormError message={translate(errorMessage(diagnostics.error))} />;
  const pages = diagnostics.data?.pages;
  const first = pages?.[0];
  if (!pages || !first) return <p role="status">{t('common.loading')}</p>;
  return (
    <WebhooksPanel
      health={first.health}
      summary={first.summary}
      items={pages.flatMap((p) => p.items)}
      status={status}
      timeZone={Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'}
      hasMore={diagnostics.hasNextPage}
      loadingMore={diagnostics.isFetchingNextPage}
      replaying={replay.isPending ? (replay.variables ?? null) : null}
      error={replay.error ? translate(errorMessage(replay.error)) : undefined}
      onStatus={setStatus}
      onLoadMore={() => void diagnostics.fetchNextPage()}
      onReplay={(receiptId) => replay.mutate(receiptId)}
    />
  );
}
