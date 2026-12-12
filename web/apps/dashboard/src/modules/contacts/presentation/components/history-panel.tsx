import { Button } from '@omni/ui/components/button';
import { useTranslation } from 'react-i18next';

import type { HistoryEntry } from '../../domain/contact';
import { useDateText } from '../view-models/dates';

export interface HistoryPanelProps {
  entries: HistoryEntry[];
  hasMore: boolean;
  loadingMore: boolean;
  onLoadMore: () => void;
}

const FIELD_NAMES = ['name', 'email', 'phone'] as const;
type FieldName = (typeof FIELD_NAMES)[number];
const isField = (f: string): f is FieldName => (FIELD_NAMES as readonly string[]).includes(f);

/** What happened to the contact, newest first. It only names fields, never their values. */
export function HistoryPanel(props: HistoryPanelProps) {
  const { t } = useTranslation();
  const dateText = useDateText();
  const what = (e: HistoryEntry) =>
    e.kind === 'updated'
      ? t('contacts.historyPanel.kinds.updated', {
          fields: e.fields.map((f) => (isField(f) ? t(`contacts.historyPanel.fields.${f}`) : f)).join(', '),
        })
      : t(`contacts.historyPanel.kinds.${e.kind}`);
  return (
    <div className="flex flex-col gap-3">
      {props.entries.length === 0 ? (
        <p className="text-muted-foreground">{t('contacts.historyPanel.empty')}</p>
      ) : (
        <ol className="flex flex-col gap-2">
          {props.entries.map((e) => (
            <li key={e.id} className="text-sm">
              {t('contacts.historyPanel.entry', {
                what: what(e),
                who: e.actor?.displayName ?? t('contacts.historyPanel.system'),
                date: dateText(e.createdAt),
              })}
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
