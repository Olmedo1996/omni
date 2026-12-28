import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { useTranslation } from 'react-i18next';

import type { HistoryEntry } from '../../domain/contact';
import { useDateText } from '../view-models/dates';

export interface HistoryPanelProps {
  entries: HistoryEntry[];
  hasMore: boolean;
  loadingMore: boolean;
  onLoadMore: () => void;
  /** Merges that can still be undone (spec 0037); empty when the person cannot undo. */
  undoable?: readonly string[];
  undoPending?: boolean;
  onUndo?: (mergeId: string) => void;
}

const FIELD_NAMES = ['name', 'email', 'phone'] as const;
type FieldName = (typeof FIELD_NAMES)[number];
const isField = (f: string): f is FieldName => (FIELD_NAMES as readonly string[]).includes(f);

/** What happened to the contact, newest first. It only names fields, never their values. */
export function HistoryPanel(props: HistoryPanelProps) {
  const { t } = useTranslation();
  const dateText = useDateText();
  const other = (e: HistoryEntry) => e.otherContact?.name || t('contactMerge.unnamed');
  const what = (e: HistoryEntry): string => {
    switch (e.kind) {
      case 'updated':
        return t('contacts.historyPanel.kinds.updated', {
          fields: e.fields
            .map((f) =>
              isField(f)
                ? t(`contacts.historyPanel.fields.${f}`)
                : f === 'custom_attributes'
                  ? t('attributes.history.field')
                  : f,
            )
            .join(', '),
        });
      case 'attributes_changed':
        return t('attributes.history.changed', { fields: e.fields.join(', ') });
      case 'merged':
        // Spec 0065: a merge with no person is one omni made on its own.
        return e.actor
          ? t('contactMerge.history.merged', { name: other(e) })
          : t('contactMerge.history.mergedAuto', { name: other(e) });
      case 'unmerged':
        return t('contactMerge.history.unmerged', { name: other(e) });
      default:
        return t(`contacts.historyPanel.kinds.${e.kind}`);
    }
  };
  const canUndo = (e: HistoryEntry) =>
    e.kind === 'merged' && e.mergeId !== null && (props.undoable ?? []).includes(e.mergeId);
  return (
    <div className="flex flex-col gap-3">
      {props.entries.length === 0 ? (
        <p className="text-muted-foreground">{t('contacts.historyPanel.empty')}</p>
      ) : (
        <ol className="flex flex-col gap-2">
          {props.entries.map((e) => (
            <li key={e.id} className="flex flex-wrap items-center gap-2 text-sm">
              <span>
                {t('contacts.historyPanel.entry', {
                  what: what(e),
                  who: e.actor?.displayName ?? t('contacts.historyPanel.system'),
                  date: dateText(e.createdAt),
                })}
              </span>
              {canUndo(e) && e.mergeId ? (
                <ConfirmDialog
                  trigger={
                    <Button type="button" size="sm" variant="outline" disabled={props.undoPending}>
                      {t('contactMerge.history.undo')}
                    </Button>
                  }
                  title={t('contactMerge.history.undoTitle')}
                  description={t('contactMerge.history.undoDescription', { name: other(e) })}
                  confirmLabel={t('contactMerge.history.undoConfirm')}
                  cancelLabel={t('contactMerge.history.cancel')}
                  onConfirm={() => e.mergeId && props.onUndo?.(e.mergeId)}
                />
              ) : null}
            </li>
          ))}
        </ol>
      )}
      {props.hasMore ? (
        <div>
          <Button type="button" variant="outline" disabled={props.loadingMore} onClick={props.onLoadMore}>
            {t('contacts.historyPanel.loadMore')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
