import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { encodeFilter, type ListType } from '../../domain/filter';
import { groupViews, type SavedView } from '../../domain/view';
import { useViews } from '../hooks/queries';
import { ViewMenu } from './view-menu';

loadLazyTexts();

/**
 * The views of a list above it (spec 0038 §9, the contacts list): «All» and each view, personal
 * first. Choosing one applies its filter through the host.
 */
export function ListViews({
  type,
  active,
  onOpen,
}: {
  type: ListType;
  /** The id of the view open now, or null. */
  active: string | null;
  /** The address of the list: the view's filter, or none for «All». */
  onOpen: (next: { filter?: string; view?: string }) => void;
}) {
  const open = (v: SavedView | null) => onOpen(v ? { filter: encodeFilter(v.filter), view: v.id } : {});
  const { t } = useTranslation();
  const views = useViews(type).data ?? [];
  if (views.length === 0) return null;
  const { mine, shared } = groupViews(views);
  const tab =
    'rounded-full border px-3 py-1 text-sm aria-pressed:border-primary aria-pressed:bg-primary/10 aria-pressed:font-medium';
  return (
    <nav aria-label={t('attributes.views.list')}>
      <ul className="flex flex-wrap items-center gap-1">
        <li>
          <button type="button" className={tab} aria-pressed={active === null} onClick={() => open(null)}>
            {t('attributes.views.all')}
          </button>
        </li>
        {[...mine, ...shared].map((v) => (
          <li key={v.id} className="flex items-center">
            <button type="button" className={tab} aria-pressed={active === v.id} onClick={() => open(v)}>
              {v.name}
            </button>
            <ViewMenu view={v} onDeleted={() => (active === v.id ? open(null) : undefined)} />
          </li>
        ))}
      </ul>
    </nav>
  );
}
