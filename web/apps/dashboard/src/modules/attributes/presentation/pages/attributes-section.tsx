import { Skeleton } from '@omni/ui/components/skeleton';
import { ChevronRightIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import {
  type AttributeDefinition,
  type AttributeModel,
  type AttributeValues,
  changeFor,
  isEmpty,
  sorted,
} from '../../domain/attribute';
import { ValueEditor, ValueText } from '../components/attribute-value';
import { useSetValues } from '../hooks/mutations';
import { useDefinitions } from '../hooks/queries';
import { saveValueMessage } from '../view-models/messages';

loadLazyTexts();

/**
 * The «Attributes» section of a contact or a conversation (spec 0038 §9): every attribute of the
 * model, empty ones as «Add …», each edited in place with the control of its type.
 */
export function AttributesSection({
  model,
  id,
  values,
  onSaved,
  canEdit = true,
  open = true,
  onOpenChange,
}: {
  model: AttributeModel;
  /** The contact or the conversation. */
  id: string;
  values: AttributeValues;
  /** Refetch what shows the values; called after each save. */
  onSaved?: () => void;
  canEdit?: boolean;
  /** Folded or not, when the page remembers it (spec 0039); open by default. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const defs = useDefinitions(model);
  const title = model === 'contact' ? t('attributes.section.contact') : t('attributes.section.conversation');
  return (
    <details open={open} onToggle={(e) => onOpenChange?.(e.currentTarget.open)} className="group p-4 text-sm">
      <summary className="flex cursor-pointer list-none items-center gap-1 font-semibold [&::-webkit-details-marker]:hidden">
        <ChevronRightIcon className="size-4 transition-transform group-open:rotate-90" aria-hidden="true" />
        <h3 className="text-sm font-semibold">{title}</h3>
      </summary>
      <div className="mt-3">
        {defs.isPending ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-4 w-32" />
          </div>
        ) : defs.isError ? (
          <p className="text-muted-foreground">{t('attributes.section.loadError')}</p>
        ) : defs.data.length === 0 ? (
          <p className="text-muted-foreground">{t('attributes.section.none')}</p>
        ) : (
          <dl className="flex flex-col gap-3">
            {sorted(defs.data).map((d) => (
              <Row key={d.id} def={d} model={model} id={id} value={values[d.key]} onSaved={onSaved} canEdit={canEdit} />
            ))}
          </dl>
        )}
      </div>
    </details>
  );
}

function Row({
  def,
  model,
  id,
  value,
  onSaved,
  canEdit,
}: {
  def: AttributeDefinition;
  model: AttributeModel;
  id: string;
  value: unknown;
  onSaved?: () => void;
  canEdit: boolean;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [editing, setEditing] = useState(false);
  const save = useSetValues(model, id, onSaved);
  const error = save.error ? translate(saveValueMessage(save.error)) : undefined;
  const empty = isEmpty(value);
  const persist = (v: string | number | boolean | null) =>
    save.mutate(changeFor(def.key, v), { onSuccess: () => setEditing(false) });

  return (
    <div className="flex flex-col gap-1">
      <dt className="text-xs text-muted-foreground" title={def.description || undefined}>
        {def.name}
      </dt>
      <dd>
        {def.type === 'checkbox' && canEdit ? (
          <ValueEditor
            def={def}
            value={value}
            busy={save.isPending}
            error={error}
            onSave={persist}
            onCancel={() => undefined}
          />
        ) : editing ? (
          <ValueEditor
            def={def}
            value={value}
            busy={save.isPending}
            error={error}
            onSave={persist}
            onCancel={() => {
              save.reset();
              setEditing(false);
            }}
          />
        ) : (
          <div className="flex items-start gap-2">
            {empty ? null : (
              <span className="min-w-0">
                <ValueText def={def} value={value} />
              </span>
            )}
            {canEdit ? (
              <button
                type="button"
                className={
                  empty
                    ? 'text-muted-foreground hover:text-foreground'
                    : 'ml-auto shrink-0 text-xs text-muted-foreground underline-offset-4 hover:underline'
                }
                aria-label={empty ? undefined : t('attributes.section.edit', { name: def.name })}
                onClick={() => {
                  save.reset();
                  setEditing(true);
                }}
              >
                {empty ? t('attributes.section.add', { name: def.name }) : t('attributes.section.change')}
              </button>
            ) : null}
          </div>
        )}
      </dd>
    </div>
  );
}
