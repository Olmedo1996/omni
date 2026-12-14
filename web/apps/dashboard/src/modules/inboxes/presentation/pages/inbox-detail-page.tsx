import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCompanyMembers } from '@/modules/tenancy';
import { useContainer } from '@/shared/di/container-context';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { VersionConflictError } from '../../domain/errors';
import type { ReceiptStatus } from '../../domain/webhooks';
import { ConnectionPanel } from '../components/connection-panel';
import { GeneralForm } from '../components/general-form';
import { InboxTabs, type TabId } from '../components/inbox-tabs';
import { MembersPanel } from '../components/members-panel';
import { StatusBadge } from '../components/status-badge';
import { WebhooksPanel } from '../components/webhooks-panel';
import {
  useAddMembers,
  useArchive,
  useDisconnect,
  useRegisterWebhook,
  useRemoveMember,
  useUpdateInbox,
} from '../hooks/mutations';
import { usePrivateAction } from '../hooks/private-action';
import { INBOXES_KEY, useInbox, useInboxMembers, useProviders } from '../hooks/queries';
import { useReplayReceipt, useWebhookDiagnostics } from '../hooks/webhooks';
import { errorMessage, fieldErrors } from '../view-models/messages';

const MEMBER_TABS: readonly TabId[] = ['general', 'members', 'connection'];
const ADMIN_TABS: readonly TabId[] = [...MEMBER_TABS, 'webhooks'];

/** /settings/inboxes/$inboxId (spec 0008 §9): General, Members and Connection tabs. */
export function InboxDetailPage() {
  const { inboxId } = useParams({ strict: false }) as { inboxId: string };
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('inboxes.list.title');
  const [tab, setTab] = useState<TabId>('general');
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
      </div>
      {data.archived ? <p className="text-muted-foreground">{t('inboxes.detail.archivedNotice')}</p> : null}
      <InboxTabs tabs={data.myAccess === 'admin' ? ADMIN_TABS : MEMBER_TABS} selected={tab} onSelect={setTab}>
        {tab === 'general' ? <GeneralTab id={inboxId} /> : null}
        {tab === 'members' ? <MembersTab id={inboxId} /> : null}
        {tab === 'connection' ? <ConnectionTab id={inboxId} /> : null}
        {tab === 'webhooks' && data.myAccess === 'admin' ? <WebhooksTab id={inboxId} /> : null}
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
  if (!inbox) return null;
  const canEdit = inbox.myAccess === 'admin' && !inbox.archived;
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

function ConnectionTab({ id }: { id: string }) {
  const c = useContainer();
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
  if (!inbox) return null;
  const provider = providers.data?.find((p) => p.key === inbox.connection.provider);
  return (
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
