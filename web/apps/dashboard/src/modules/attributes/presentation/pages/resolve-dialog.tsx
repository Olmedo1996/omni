import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type AttributeValues, isEmpty } from '../../domain/attribute';
import { ValueEditor, ValueText } from '../components/attribute-value';
import { useDefinitions } from '../hooks/queries';

loadLazyTexts();

type Value = string | number | boolean;

/**
 * «Completa para resolver» (spec 0053 §6): the conversation has required attributes empty. The
 * person fills them here and resolves in the same step; nothing is stored until «Guardar y
 * resolver». Props only for the outcome: the inbox resolves and passes its error back.
 */
export function ResolveDialog({
  keys,
  values,
  busy,
  error,
  onResolve,
  onCancel,
}: {
  /** The empty required attributes, as the server named them. */
  keys: string[];
  /** The conversation's current values. */
  values: AttributeValues;
  busy: boolean;
  /** Why the last try failed, translated. */
  error?: string;
  onResolve: (values: Record<string, Value>) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const defs = useDefinitions('conversation');
  const [filled, setFilled] = useState<Record<string, Value>>({});
  const [editing, setEditing] = useState<string | null>(null);
  const asked = (defs.data ?? []).filter((d) => keys.includes(d.key)).sort((a, b) => a.key.localeCompare(b.key));
  const ready = asked.length > 0 && asked.every((d) => !isEmpty(filled[d.key] ?? values[d.key]));

  const keep = (key: string, v: Value | null) => {
    setFilled((m) => {
      const next = { ...m };
      if (v === null) delete next[key];
      else next[key] = v;
      return next;
    });
    setEditing(null);
  };

  return (
    <Dialog open onOpenChange={(o) => (o ? undefined : onCancel())}>
      <DialogContent closeLabel={t('attributes.resolve.close')}>
        <DialogTitle>{t('attributes.resolve.title')}</DialogTitle>
        <DialogDescription>{t('attributes.resolve.description')}</DialogDescription>
        {error ? <FormError>{error}</FormError> : null}
        {defs.isPending ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-8 w-full" />
          </div>
        ) : (
          <ul className="flex flex-col gap-3">
            {asked.map((d) => {
              const value = filled[d.key] ?? values[d.key];
              const open = d.type === 'checkbox' || editing === d.key || isEmpty(value);
              return (
                <li key={d.id} className="flex flex-col gap-1 text-sm">
                  <span className="text-xs text-muted-foreground" title={d.description || undefined}>
                    {d.name}
                  </span>
                  {open ? (
                    <ValueEditor
                      def={d}
                      value={value}
                      busy={busy}
                      onSave={(v) => keep(d.key, v)}
                      onCancel={() => setEditing(null)}
                    />
                  ) : (
                    <div className="flex items-start gap-2">
                      <span className="min-w-0">
                        <ValueText def={d} value={value} />
                      </span>
                      <button
                        type="button"
                        className="ml-auto shrink-0 text-xs text-muted-foreground underline-offset-4 hover:underline"
                        aria-label={t('attributes.section.edit', { name: d.name })}
                        onClick={() => setEditing(d.key)}
                      >
                        {t('attributes.section.change')}
                      </button>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onCancel}>
            {t('attributes.resolve.cancel')}
          </Button>
          <Button type="button" disabled={!ready || busy} onClick={() => onResolve(filled)}>
            {busy ? t('attributes.resolve.resolving') : t('attributes.resolve.submit')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
