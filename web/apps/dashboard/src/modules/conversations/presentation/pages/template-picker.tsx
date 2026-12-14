import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { ArrowLeftIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  MAX_TEMPLATE_VALUE_LENGTH,
  type MessageTemplate,
  renderTemplate,
  templateReady,
} from '../../domain/conversation';
import type { TemplatePickerSlot } from '../components/composer';
import { useTemplates } from '../hooks/queries';
import { errorMessage } from '../view-models/messages';

/**
 * Picks an approved template, fills its variables and sends it (spec 0020). The preview shows the
 * text the contact will read; the backend checks the same and writes it into the thread.
 */
export function TemplatePicker({ inboxId, open, onOpenChange, send }: TemplatePickerSlot & { inboxId: string }) {
  const { t } = useTranslation();
  const [picked, setPicked] = useState<MessageTemplate | null>(null);
  const close = (o: boolean) => {
    if (!o) setPicked(null);
    onOpenChange(o);
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent closeLabel={t('conversations.templates.close')} className="max-w-xl">
        <DialogTitle>{picked ? picked.name : t('conversations.templates.title')}</DialogTitle>
        <DialogDescription>
          {picked ? t('conversations.templates.fillDescription') : t('conversations.templates.description')}
        </DialogDescription>
        {picked ? (
          <TemplateForm
            key={`${picked.name}:${picked.language}`}
            template={picked}
            onBack={() => setPicked(null)}
            send={async (values) => {
              await send({ name: picked.name, language: picked.language, variables: values });
              close(false);
            }}
          />
        ) : (
          <TemplateList inboxId={inboxId} enabled={open} onPick={setPicked} />
        )}
      </DialogContent>
    </Dialog>
  );
}

function TemplateList({
  inboxId,
  enabled,
  onPick,
}: {
  inboxId: string;
  enabled: boolean;
  onPick: (t: MessageTemplate) => void;
}) {
  const { t } = useTranslation();
  const q = useTemplates(inboxId, enabled);
  const [query, setQuery] = useState('');
  if (q.isPending) {
    return (
      <div className="flex flex-col gap-2" aria-busy="true">
        <Skeleton className="h-14 w-full" />
        <Skeleton className="h-14 w-full" />
      </div>
    );
  }
  if (q.isError) {
    return <FormError message={errorMessage(t, q.error)} />;
  }
  const all = q.data.pages.flatMap((p) => p.items);
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? all.filter((tpl) => tpl.name.toLowerCase().includes(needle) || tpl.body.toLowerCase().includes(needle))
    : all;
  if (all.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('conversations.templates.none')}</p>;
  }
  return (
    <div className="flex min-h-0 flex-col gap-2">
      <Input
        autoFocus
        aria-label={t('conversations.templates.search')}
        placeholder={t('conversations.templates.search')}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
      />
      <ul className="flex min-h-0 flex-col gap-1 overflow-y-auto" aria-label={t('conversations.templates.list')}>
        {shown.map((tpl) => (
          <li key={`${tpl.name}:${tpl.language}`}>
            <button
              type="button"
              className="flex w-full flex-col gap-1 rounded-md border px-3 py-2 text-left text-sm hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 outline-none"
              onClick={() => onPick(tpl)}
            >
              <span className="flex items-center gap-2 font-medium">
                {tpl.name}
                <Badge variant="outline">{tpl.language}</Badge>
                {tpl.category ? <span className="text-xs text-muted-foreground">{tpl.category}</span> : null}
              </span>
              <span className="line-clamp-2 text-muted-foreground">{tpl.body}</span>
            </button>
          </li>
        ))}
      </ul>
      {shown.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('conversations.templates.noMatch')}</p>
      ) : null}
      {q.hasNextPage ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={q.isFetchingNextPage}
          onClick={() => void q.fetchNextPage()}
        >
          {t('conversations.templates.more')}
        </Button>
      ) : null}
    </div>
  );
}

function TemplateForm({
  template,
  onBack,
  send,
}: {
  template: MessageTemplate;
  onBack: () => void;
  send: (values: Record<string, string>) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [values, setValues] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const ready = templateReady(template, values);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    setError(null);
    try {
      const trimmed: Record<string, string> = {};
      for (const k of template.variables) trimmed[k] = values[k]?.trim() ?? '';
      await send(trimmed);
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="flex min-h-0 flex-col gap-3" onSubmit={(e) => void submit(e)} noValidate>
      {template.variables.length > 0 ? (
        <div className="flex flex-col gap-2 overflow-y-auto">
          {template.variables.map((k) => (
            <TextField
              key={k}
              id={`template-var-${k}`}
              label={t('conversations.templates.variable', { name: `{{${k}}}` })}
              value={values[k] ?? ''}
              maxLength={MAX_TEMPLATE_VALUE_LENGTH}
              required
              disabled={busy}
              onChange={(e) => setValues((v) => ({ ...v, [k]: e.target.value }))}
            />
          ))}
        </div>
      ) : null}
      <figure className="flex flex-col gap-1">
        <figcaption className="text-xs font-medium text-muted-foreground">
          {t('conversations.templates.preview')}
        </figcaption>
        <p
          data-testid="template-preview"
          className="whitespace-pre-wrap break-words rounded-lg border bg-primary px-3 py-2 text-sm text-primary-foreground"
        >
          {renderTemplate(template.body, values)}
        </p>
      </figure>
      {error ? <FormError message={errorMessage(t, error)} /> : null}
      <div className="flex justify-between gap-2">
        <Button type="button" variant="ghost" onClick={onBack} disabled={busy}>
          <ArrowLeftIcon aria-hidden="true" />
          {t('conversations.templates.back')}
        </Button>
        <Button type="submit" disabled={!ready || busy}>
          {busy ? t('conversations.composer.sending') : t('conversations.templates.send')}
        </Button>
      </div>
    </form>
  );
}
