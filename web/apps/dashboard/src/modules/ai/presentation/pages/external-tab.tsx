import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { ArrowLeftIcon, KeyRoundIcon, PencilIcon, PlayIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  EXTERNAL_LIMITS,
  type ExternalAction,
  type ExternalFields,
  type ExternalProblem,
  emptyExternal,
  externalProblems,
  jsonPaths,
  toExternalFields,
} from '../../domain/ai';
import { ExternalActionForm } from '../components/external-action-form';
import { useDeleteExternal, useRotateExternal, useSaveExternal, useTestExternal } from '../hooks/mutations';
import { useExternalActions } from '../hooks/queries';
import { ago } from '../view-models/format';
import { errorText } from '../view-models/messages';
import { Loading } from './loading';

/** Settings → AI → External actions (spec 0064 §4.3, §9): the calls of the assistant. */
export function ExternalTab() {
  const { t, i18n } = useTranslation();
  const list = useExternalActions();
  const remove = useDeleteExternal();
  const rotate = useRotateExternal();
  const [editing, setEditing] = useState<ExternalAction | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const [secret, setSecret] = useState('');
  const now = new Date();

  if (editing !== null) {
    return (
      <ExternalEditor
        key={editing === 'new' ? 'new' : editing.id}
        initial={editing === 'new' ? null : editing}
        onSaved={(a, s) => {
          setNotice(editing === 'new' ? t('ai.external.created') : t('ai.saved'));
          setSecret(s);
          setEditing(a);
        }}
        onBack={() => {
          setNotice('');
          setEditing(null);
        }}
        secret={secret}
        notice={notice}
      />
    );
  }

  const rows = list.data ?? [];
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <p className="max-w-prose text-sm text-muted-foreground">{t('ai.external.intro')}</p>
        <Button
          type="button"
          disabled={rows.length >= EXTERNAL_LIMITS.actions}
          onClick={() => {
            setSecret('');
            setNotice('');
            setEditing('new');
          }}
        >
          <PlusIcon aria-hidden="true" />
          {t('ai.external.add')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {secret ? <SecretNotice secret={secret} /> : null}
      {remove.error ? <p role="alert">{errorText(t, remove.error)}</p> : null}
      {rotate.error ? <p role="alert">{errorText(t, rotate.error)}</p> : null}
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('ai.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void list.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('ai.external.empty')}</EmptyTitle>
            <EmptyDescription>{t('ai.external.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('ai.tabs.external')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('ai.external.columns.name')}</TableHead>
              <TableHead scope="col">{t('ai.external.columns.kind')}</TableHead>
              <TableHead scope="col">{t('ai.external.columns.status')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('ai.external.columns.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((a) => (
              <TableRow key={a.id}>
                <TableCell>
                  <span className="font-medium">{a.name}</span>
                  {a.enabled ? null : (
                    <Badge variant="outline" className="ml-2">
                      {t('ai.external.off')}
                    </Badge>
                  )}
                  <span className="block max-w-md truncate text-xs text-muted-foreground">{a.description}</span>
                </TableCell>
                <TableCell>
                  <Badge variant={a.method === 'POST' ? 'secondary' : 'outline'}>
                    {t(`ai.external.methodShort.${a.method}`)}
                  </Badge>
                </TableCell>
                <TableCell className="text-sm">
                  {a.lastCalledAt ? (
                    <span>
                      <span className={/^2\d\d$/.test(a.lastStatus) ? '' : 'text-destructive'}>{a.lastStatus}</span>
                      <span className="text-muted-foreground"> · {ago(a.lastCalledAt, now, i18n.language)}</span>
                    </span>
                  ) : (
                    <span className="text-muted-foreground">{t('ai.external.never')}</span>
                  )}
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={`${t('ai.edit')} ${a.name}`}
                      onClick={() => {
                        setSecret('');
                        setNotice('');
                        setEditing(a);
                      }}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={`${t('ai.external.rotate')} ${a.name}`}
                        >
                          <KeyRoundIcon aria-hidden="true" />
                        </Button>
                      }
                      title={t('ai.external.rotate')}
                      description={t('ai.external.rotateConfirm')}
                      confirmLabel={t('ai.external.rotate')}
                      cancelLabel={t('ai.cancel')}
                      onConfirm={() => rotate.mutate(a.id, { onSuccess: (r) => setSecret(r.secret) })}
                    />
                    <ConfirmDialog
                      trigger={
                        <Button type="button" size="icon" variant="ghost" aria-label={`${t('ai.delete')} ${a.name}`}>
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('ai.delete')}
                      description={t('ai.external.deleteConfirm', { name: a.name })}
                      confirmLabel={t('ai.delete')}
                      cancelLabel={t('ai.cancel')}
                      onConfirm={() => remove.mutate(a.id, { onSuccess: () => setNotice(t('ai.external.deleted')) })}
                    />
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </div>
  );
}

/** The signing secret, shown this once after it is created. */
function SecretNotice({ secret }: { secret: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <section aria-label={t('ai.external.secretTitle')} className="flex flex-col gap-2 rounded-md border p-3 text-sm">
      <p className="font-medium">{t('ai.external.secretTitle')}</p>
      <p className="text-muted-foreground">{t('ai.external.secretHint')}</p>
      <div className="flex items-center gap-2">
        <code className="break-all rounded bg-muted px-2 py-1 text-xs">{secret}</code>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => {
            void navigator.clipboard?.writeText(secret).then(() => setCopied(true));
          }}
        >
          {copied ? t('ai.external.copied') : t('ai.external.copy')}
        </Button>
      </div>
    </section>
  );
}

function ExternalEditor({
  initial,
  secret,
  notice,
  onSaved,
  onBack,
}: {
  initial: ExternalAction | null;
  secret: string;
  notice: string;
  onSaved: (a: ExternalAction, secret: string) => void;
  onBack: () => void;
}) {
  const { t } = useTranslation();
  const save = useSaveExternal();
  const [form, setForm] = useState<ExternalFields>(initial ? toExternalFields(initial) : emptyExternal());
  const [tried, setTried] = useState(false);
  const problems: ExternalProblem[] = tried ? externalProblems(form, initial?.hasCredential ?? false) : [];

  const submit = () => {
    setTried(true);
    if (externalProblems(form, initial?.hasCredential ?? false).length > 0) return;
    save.mutate(
      { id: initial?.id ?? null, version: initial?.version ?? 0, fields: form },
      { onSuccess: (r) => onSaved(r.action, r.secret || secret) },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={onBack}>
          <ArrowLeftIcon aria-hidden="true" />
          {t('ai.external.back')}
        </Button>
        <h2 className="text-base font-semibold">{initial ? t('ai.external.editTitle') : t('ai.external.newTitle')}</h2>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {secret ? <SecretNotice secret={secret} /> : null}
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <ExternalActionForm
          value={form}
          hasCredential={initial?.hasCredential ?? false}
          problems={problems}
          error={save.error ? errorText(t, save.error) : undefined}
          busy={save.isPending}
          onChange={setForm}
          onSubmit={submit}
          onCancel={onBack}
        />
        <TestPanel
          action={initial}
          onPick={(path) => setForm((f) => (f.fields.includes(path) ? f : { ...f, fields: [...f.fields, path] }))}
        />
      </div>
    </div>
  );
}

/** «Probar» (spec 0064 §9): a real call with example values; a tap on a field of the answer
 * adds it to what the AI reads. */
function TestPanel({ action, onPick }: { action: ExternalAction | null; onPick: (path: string) => void }) {
  const { t } = useTranslation();
  const test = useTestExternal();
  const [values, setValues] = useState<Record<string, string>>({});
  const [phone, setPhone] = useState('');
  const [identifier, setIdentifier] = useState('');
  const r = test.data;
  const paths = r?.body ? jsonPaths(r.body) : [];

  return (
    <SectionCard title={t('ai.external.test.title')}>
      {action === null ? (
        <p className="text-sm text-muted-foreground">{t('ai.external.test.saveFirst')}</p>
      ) : (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            const input: Record<string, unknown> = {};
            for (const p of action.params) {
              const v = values[p.name]?.trim() ?? '';
              if (v === '') continue;
              input[p.name] = p.type === 'number' ? Number(v) : p.type === 'boolean' ? v === 'true' || v === 'sí' : v;
            }
            test.mutate({ id: action.id, input, phone, identifier });
          }}
        >
          <p className="text-xs text-muted-foreground">{t('ai.external.test.hint')}</p>
          {action.params.map((p) => (
            <TextField
              key={p.name}
              id={`external-test-${p.name}`}
              label={t('ai.external.test.value', { name: p.name })}
              value={values[p.name] ?? ''}
              onChange={(e) => setValues((v) => ({ ...v, [p.name]: e.target.value }))}
            />
          ))}
          {action.identity === 'phone' ? (
            <TextField
              id="external-test-phone"
              label={t('ai.external.test.phone')}
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
            />
          ) : null}
          {action.identity === 'identifier' ? (
            <TextField
              id="external-test-identifier"
              label={t('ai.external.test.identifier')}
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
            />
          ) : null}
          <div>
            <Button type="submit" variant="outline" disabled={test.isPending}>
              <PlayIcon aria-hidden="true" />
              {test.isPending ? t('ai.external.test.running') : t('ai.external.test.run')}
            </Button>
          </div>
          {test.error ? <p role="alert">{errorText(t, test.error)}</p> : null}
          {r ? (
            <output aria-live="polite" className="flex flex-col gap-2 text-sm">
              {r.problem ? (
                <span className="text-destructive">{t('ai.external.test.problem', { field: r.problem.field })}</span>
              ) : (
                <>
                  <span className={r.ok ? '' : 'text-destructive'}>
                    {t('ai.external.test.status', { status: r.status, ms: r.durationMs })}
                  </span>
                  {r.result ? (
                    <div>
                      <p className="text-xs font-medium">{t('ai.external.test.reads')}</p>
                      <pre className="max-h-40 overflow-auto whitespace-pre-wrap rounded bg-muted p-2 text-xs">
                        {r.result}
                      </pre>
                    </div>
                  ) : null}
                  {paths.length > 0 ? (
                    <div className="flex flex-col gap-1">
                      <p className="text-xs">{t('ai.external.test.pick')}</p>
                      <div className="flex flex-wrap gap-1">
                        {paths.map((p) => (
                          <Button
                            key={p}
                            type="button"
                            size="sm"
                            variant="outline"
                            className="font-mono text-xs"
                            onClick={() => onPick(p)}
                          >
                            {p}
                          </Button>
                        ))}
                      </div>
                    </div>
                  ) : null}
                  {r.body ? (
                    <details>
                      <summary className="cursor-pointer text-xs">{t('ai.external.test.answer')}</summary>
                      <pre className="max-h-60 overflow-auto whitespace-pre-wrap rounded bg-muted p-2 text-xs">
                        {r.body}
                      </pre>
                    </details>
                  ) : null}
                </>
              )}
            </output>
          ) : null}
        </form>
      )}
    </SectionCard>
  );
}
