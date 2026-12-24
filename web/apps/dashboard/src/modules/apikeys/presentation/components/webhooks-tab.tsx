import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { PlusIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useInboxes } from '@/modules/inboxes';

import { DeliveryPendingError, LimitReachedError, ValidationError, VersionConflictError } from '../../domain/errors';
import {
  type Delivery,
  prettyBody,
  WEBHOOK_EVENTS,
  type Webhook,
  type WebhookEvent,
  type WebhookInput,
  webhookProblems,
} from '../../domain/webhooks';
import {
  useCreateWebhook,
  useDeleteWebhook,
  useDeliveries,
  useRedeliver,
  useResumeWebhook,
  useRotateWebhook,
  useTestWebhook,
  useUpdateWebhook,
  useWebhooks,
} from '../hooks/webhooks';
import { SecretView } from './secret-view';

type Field = 'name' | 'url' | 'events';
type ErrorCode = 'name_required' | 'name_too_long' | 'url_invalid' | 'private_network' | 'events_required';

const REASONS = [
  'http_status',
  'timeout',
  'connection_failed',
  'dns',
  'tls',
  'private_network',
  'invalid_url',
  'webhook_paused',
] as const;
type Reason = (typeof REASONS)[number];
const isReason = (e: string): e is Reason => (REASONS as readonly string[]).includes(e);

/** The errors of a refused form, by field, from the backend's codes. */
function serverProblems(err: unknown): Partial<Record<Field, ErrorCode>> {
  if (!(err instanceof ValidationError)) return {};
  const out: Partial<Record<Field, ErrorCode>> = {};
  for (const f of err.fields) {
    if (f.field === 'name') out.name = f.code === 'too_long' ? 'name_too_long' : 'name_required';
    if (f.field === 'url') out.url = f.code === 'private_network' ? 'private_network' : 'url_invalid';
    if (f.field === 'events') out.events = 'events_required';
  }
  return out;
}

/** The form of a webhook, new or to edit. */
function WebhookForm(props: {
  initial?: Webhook;
  pending: boolean;
  error: unknown;
  onSubmit: (in_: WebhookInput) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const inboxes = useInboxes(false).data ?? [];
  const [name, setName] = useState(props.initial?.name ?? '');
  const [url, setUrl] = useState(props.initial?.url ?? '');
  const [events, setEvents] = useState<WebhookEvent[]>(props.initial?.events ?? ['message.created']);
  const [inboxIds, setInboxIds] = useState<string[]>(props.initial?.inboxIds ?? []);
  const [problems, setProblems] = useState<Partial<Record<Field, ErrorCode>>>({});

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const input = { name, url, events, inboxIds };
    const p = webhookProblems(input);
    setProblems(p);
    if (Object.keys(p).length === 0) props.onSubmit(input);
  };
  const server = serverProblems(props.error);
  const msg = (f: Field) => {
    const code = problems[f] ?? server[f];
    return code ? t(`apikeys.webhooks.errors.${code}`) : undefined;
  };
  const toggle = <T,>(list: T[], v: T, on: boolean) => (on ? [...list, v] : list.filter((x) => x !== v));
  const other =
    props.error instanceof LimitReachedError
      ? t('apikeys.webhooks.errors.limit')
      : props.error instanceof VersionConflictError
        ? t('apikeys.webhooks.errors.conflict')
        : props.error && !(props.error instanceof ValidationError)
          ? t('common.errors.generic')
          : undefined;

  return (
    <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
      <TextField
        id="webhook-name"
        label={t('apikeys.webhooks.form.name')}
        value={name}
        maxLength={100}
        onChange={(e) => setName(e.target.value)}
        error={msg('name')}
      />
      <TextField
        id="webhook-url"
        label={t('apikeys.webhooks.form.url')}
        hint={t('apikeys.webhooks.form.urlHint')}
        value={url}
        type="url"
        inputMode="url"
        placeholder="https://"
        onChange={(e) => setUrl(e.target.value)}
        error={msg('url')}
      />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 font-medium text-sm">{t('apikeys.webhooks.form.events')}</legend>
        {WEBHOOK_EVENTS.map((ev) => (
          <CheckboxField
            key={ev}
            id={`webhook-event-${ev}`}
            label={t(`apikeys.webhooks.events.${ev}`)}
            checked={events.includes(ev)}
            onCheckedChange={(on) => setEvents(toggle(events, ev, on))}
          />
        ))}
        {msg('events') ? (
          <p role="alert" className="text-destructive text-sm">
            {msg('events')}
          </p>
        ) : null}
      </fieldset>
      {inboxes.length > 0 ? (
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 font-medium text-sm">{t('apikeys.webhooks.form.inboxes')}</legend>
          <CheckboxField
            id="webhook-all-inboxes"
            label={t('apikeys.webhooks.form.allInboxes')}
            checked={inboxIds.length === 0}
            onCheckedChange={(on) => on && setInboxIds([])}
          />
          {inboxes.map((i) => (
            <CheckboxField
              key={i.id}
              id={`webhook-inbox-${i.id}`}
              label={i.name}
              checked={inboxIds.includes(i.id)}
              onCheckedChange={(on) => setInboxIds(toggle(inboxIds, i.id, on))}
            />
          ))}
          <p className="text-muted-foreground text-xs">{t('apikeys.webhooks.form.inboxesHint')}</p>
        </fieldset>
      ) : null}
      {other ? <FormError message={other} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={props.onCancel}>
          {t('apikeys.webhooks.form.cancel')}
        </Button>
        <Button type="submit" disabled={props.pending}>
          {props.initial ? t('apikeys.webhooks.form.save') : t('apikeys.webhooks.form.create')}
        </Button>
      </div>
    </form>
  );
}

/** One delivery in words: its state, code, time and why it failed. */
function DeliveryLine({ d }: { d: Delivery }) {
  const { t, i18n } = useTranslation();
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'medium' });
  const parts = [t(`apikeys.webhooks.delivery.states.${d.status}`)];
  if (d.code !== null) parts.push(t('apikeys.webhooks.delivery.code', { code: d.code }));
  if (d.durationMs !== null) parts.push(t('apikeys.webhooks.delivery.duration', { ms: d.durationMs }));
  if (d.error && d.error !== 'http_status') {
    parts.push(isReason(d.error) ? t(`apikeys.webhooks.delivery.reasons.${d.error}`) : d.error);
  }
  return (
    <span>
      {parts.join(' · ')}
      <span className="block text-muted-foreground text-xs">
        {when.format(d.createdAt)} · {t('apikeys.webhooks.delivery.attempts', { count: d.attempts })}
        {d.status === 'pending' && d.nextAttemptAt
          ? ` · ${t('apikeys.webhooks.delivery.next', { date: when.format(d.nextAttemptAt) })}`
          : ''}
      </span>
    </span>
  );
}

/** The deliveries of a webhook, newest first, with Reenviar and their bodies. */
function Deliveries({ webhook }: { webhook: Webhook }) {
  const { t } = useTranslation();
  const list = useDeliveries(webhook.id);
  const redeliver = useRedeliver(webhook.id);
  const [notice, setNotice] = useState('');
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <section aria-label={t('apikeys.webhooks.detail.history')} className="flex flex-col gap-2">
      <h3 className="font-medium text-sm">{t('apikeys.webhooks.detail.history')}</h3>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {redeliver.error instanceof DeliveryPendingError ? (
        <FormError message={t('apikeys.webhooks.errors.pending')} />
      ) : null}
      {list.isPending ? (
        <Skeleton className="h-16 w-full" />
      ) : items.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t('apikeys.webhooks.detail.noDeliveries')}</p>
      ) : (
        <ul className="flex max-h-80 flex-col divide-y overflow-y-auto rounded-md border">
          {items.map((d) => (
            <li key={d.id} className="flex flex-col gap-1 p-2 text-sm">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <span className="font-mono text-xs">
                    {d.event === 'webhook.test' ? t('apikeys.webhooks.delivery.test') : d.event}
                  </span>
                  <DeliveryLine d={d} />
                </div>
                {d.status === 'pending' ? null : (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={redeliver.isPending}
                    onClick={() => {
                      setNotice('');
                      redeliver.mutate(d.id, { onSuccess: () => setNotice(t('apikeys.webhooks.detail.redelivered')) });
                    }}
                  >
                    {t('apikeys.webhooks.detail.redeliver')}
                  </Button>
                )}
              </div>
              <details>
                <summary className="cursor-pointer text-muted-foreground text-xs">
                  {t('apikeys.webhooks.detail.body')}
                </summary>
                <pre className="mt-1 max-h-48 overflow-auto rounded bg-muted p-2 text-xs">{prettyBody(d.body)}</pre>
              </details>
            </li>
          ))}
        </ul>
      )}
      {list.hasNextPage ? (
        <Button
          variant="outline"
          size="sm"
          onClick={() => void list.fetchNextPage()}
          disabled={list.isFetchingNextPage}
        >
          {t('apikeys.webhooks.detail.more')}
        </Button>
      ) : null}
    </section>
  );
}

/** A webhook opened: its settings, the actions and its deliveries. */
function WebhookDetail(props: { webhook: Webhook; onSecret: (s: string) => void; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const w = props.webhook;
  const [editing, setEditing] = useState(false);
  const [notice, setNotice] = useState('');
  const update = useUpdateWebhook(w.id);
  const rotate = useRotateWebhook(w.id);
  const resume = useResumeWebhook(w.id);
  const test = useTestWebhook(w.id);
  const del = useDeleteWebhook();
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  if (editing) {
    return (
      <WebhookForm
        initial={w}
        pending={update.isPending}
        error={update.error}
        onCancel={() => setEditing(false)}
        onSubmit={(input) => update.mutate({ version: w.version, input }, { onSuccess: () => setEditing(false) })}
      />
    );
  }
  const testResult = (d: Delivery) => {
    const parts = [t(`apikeys.webhooks.delivery.states.${d.status}`)];
    if (d.code !== null) parts.push(t('apikeys.webhooks.delivery.code', { code: d.code }));
    else if (d.error) {
      parts.push(isReason(d.error) ? t(`apikeys.webhooks.delivery.reasons.${d.error}`) : d.error);
    }
    return parts.join(', ');
  };
  return (
    <div className="flex flex-col gap-4">
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
        <dt className="text-muted-foreground">{t('apikeys.webhooks.url')}</dt>
        <dd className="break-all font-mono text-xs">{w.url}</dd>
        <dt className="text-muted-foreground">{t('apikeys.webhooks.detail.events')}</dt>
        <dd>{w.events.map((e) => t(`apikeys.webhooks.events.${e}`)).join(', ')}</dd>
        <dt className="text-muted-foreground">{t('apikeys.webhooks.detail.inboxes')}</dt>
        <dd>
          {w.inboxIds.length === 0
            ? t('apikeys.webhooks.detail.all')
            : t('apikeys.webhooks.detail.inboxCount', { count: w.inboxIds.length })}
        </dd>
      </dl>
      {w.status === 'paused' ? <FormError message={t('apikeys.webhooks.detail.pausedNotice')} /> : null}
      {w.rotatedUntil ? (
        <p className="text-muted-foreground text-xs">
          {t('apikeys.webhooks.detail.rotatedNotice', { date: when.format(w.rotatedUntil) })}
        </p>
      ) : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {rotate.error instanceof VersionConflictError ? (
        <FormError message={t('apikeys.webhooks.errors.conflict')} />
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          disabled={test.isPending}
          onClick={() => {
            setNotice('');
            test.mutate(undefined, {
              onSuccess: (d) => setNotice(t('apikeys.webhooks.detail.testSent', { result: testResult(d) })),
            });
          }}
        >
          {t('apikeys.webhooks.detail.test')}
        </Button>
        {w.status === 'paused' ? (
          <Button
            size="sm"
            variant="outline"
            disabled={resume.isPending}
            onClick={() =>
              resume.mutate(undefined, { onSuccess: () => setNotice(t('apikeys.webhooks.detail.resumed')) })
            }
          >
            {t('apikeys.webhooks.detail.resume')}
          </Button>
        ) : null}
        <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
          {t('apikeys.webhooks.detail.edit')}
        </Button>
        <ConfirmDialog
          trigger={
            <Button size="sm" variant="outline">
              {t('apikeys.webhooks.detail.rotate')}
            </Button>
          }
          title={t('apikeys.webhooks.detail.rotateTitle', { name: w.name })}
          description={t('apikeys.webhooks.detail.rotateBody')}
          cancelLabel={t('apikeys.webhooks.form.cancel')}
          confirmLabel={t('apikeys.webhooks.detail.rotate')}
          onConfirm={() => rotate.mutate(w.version, { onSuccess: (r) => props.onSecret(r.secret) })}
        />
        <ConfirmDialog
          trigger={
            <Button size="sm" variant="ghost">
              {t('apikeys.webhooks.detail.delete')}
            </Button>
          }
          title={t('apikeys.webhooks.detail.deleteTitle', { name: w.name })}
          description={t('apikeys.webhooks.detail.deleteBody')}
          cancelLabel={t('apikeys.webhooks.form.cancel')}
          confirmLabel={t('apikeys.webhooks.detail.delete')}
          onConfirm={() => del.mutate(w.id, { onSuccess: props.onClose })}
        />
      </div>
      <Deliveries webhook={w} />
    </div>
  );
}

type Open = { kind: 'new' } | { kind: 'detail'; id: string } | { kind: 'secret'; secret: string } | null;

/** The webhooks tab of Integraciones (spec 0043 §9). */
export function WebhooksTab() {
  const { t, i18n } = useTranslation();
  const list = useWebhooks();
  const create = useCreateWebhook();
  const [open, setOpen] = useState<Open>(null);
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'short' });
  const rows = list.data ?? [];
  const current = open?.kind === 'detail' ? rows.find((w) => w.id === open.id) : undefined;
  const close = () => {
    setOpen(null);
    create.reset();
  };

  return (
    <>
      <section aria-label={t('apikeys.tabs.webhooks')} className="flex flex-col gap-3">
        <div className="flex justify-end">
          <Button onClick={() => setOpen({ kind: 'new' })}>
            <PlusIcon aria-hidden />
            {t('apikeys.webhooks.new')}
          </Button>
        </div>
        {list.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : list.isError ? (
          <p role="alert" className="text-sm">
            {t('apikeys.webhooks.loadError')}
          </p>
        ) : rows.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('apikeys.webhooks.empty')}</EmptyTitle>
              <EmptyDescription>{t('apikeys.webhooks.emptyHint')}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <Table>
            <TableCaption className="sr-only">{t('apikeys.tabs.webhooks')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('apikeys.webhooks.name')}</TableHead>
                <TableHead>{t('apikeys.webhooks.state')}</TableHead>
                <TableHead>{t('apikeys.webhooks.lastDelivery')}</TableHead>
                <TableHead className="sr-only">{t('apikeys.webhooks.open')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((w) => (
                <TableRow key={w.id}>
                  <TableCell>
                    <span className="font-medium">{w.name}</span>
                    <span className="block max-w-xs truncate font-mono text-muted-foreground text-xs">{w.url}</span>
                  </TableCell>
                  <TableCell>
                    <Badge variant={w.status === 'active' ? 'default' : 'secondary'}>
                      {t(`apikeys.webhooks.states.${w.status}`)}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    {w.last
                      ? `${t(`apikeys.webhooks.delivery.states.${w.last.status}`)} · ${when.format(w.last.createdAt)}`
                      : t('apikeys.webhooks.none')}
                  </TableCell>
                  <TableCell className="text-right">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('apikeys.webhooks.openLabel', { name: w.name })}
                      onClick={() => setOpen({ kind: 'detail', id: w.id })}
                    >
                      {t('apikeys.webhooks.open')}
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </section>
      <Dialog open={open !== null} onOpenChange={(o) => (o ? undefined : close())}>
        <DialogContent
          closeLabel={t('apikeys.webhooks.detail.close')}
          className="max-h-[90vh] overflow-y-auto sm:max-w-2xl"
        >
          {open?.kind === 'secret' ? (
            <>
              <DialogTitle>{t('apikeys.webhooks.secret.title')}</DialogTitle>
              <DialogDescription>{t('apikeys.webhooks.secret.body')}</DialogDescription>
              <SecretView
                id="webhook-secret"
                secret={open.secret}
                label={t('apikeys.webhooks.secret.label')}
                usage={t('apikeys.webhooks.secret.usage')}
                done={t('apikeys.webhooks.secret.done')}
                onDone={close}
              />
            </>
          ) : open?.kind === 'new' ? (
            <>
              <DialogTitle>{t('apikeys.webhooks.form.createTitle')}</DialogTitle>
              <DialogDescription>{t('apikeys.webhooks.form.description')}</DialogDescription>
              <WebhookForm
                pending={create.isPending}
                error={create.error}
                onCancel={close}
                onSubmit={(input) =>
                  create.mutate(input, { onSuccess: (r) => setOpen({ kind: 'secret', secret: r.secret }) })
                }
              />
            </>
          ) : current ? (
            <>
              <DialogTitle>{current.name}</DialogTitle>
              <DialogDescription>{t(`apikeys.webhooks.states.${current.status}`)}</DialogDescription>
              <WebhookDetail
                webhook={current}
                onClose={close}
                onSecret={(secret) => setOpen({ kind: 'secret', secret })}
              />
            </>
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  );
}
