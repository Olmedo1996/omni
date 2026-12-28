import { Button } from '@omni/ui/components/button';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { displayName } from '../../domain/contact';
import type { ContactDuplicate, DuplicateContact } from '../../domain/duplicate';

export interface DuplicateListProps {
  items: ContactDuplicate[];
  /** Opens the merge of the two contacts (spec 0037 panel). */
  onReview: (d: ContactDuplicate) => void;
  onDismiss: (d: ContactDuplicate) => void;
  /** The pair being dismissed. */
  pendingId: string | null;
  dateText: (d: Date) => string;
}

function Side({ c }: { c: DuplicateContact }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-col">
      <Link to="/contacts/$contactId" params={{ contactId: c.id }} className="truncate font-medium hover:underline">
        {displayName(c) || t('contactMerge.unnamed')}
      </Link>
      <span className="truncate text-muted-foreground text-xs">{[c.email, c.phone].filter(Boolean).join(' · ')}</span>
    </div>
  );
}

/** The open possible duplicates (spec 0065 §6): two contacts per row and what they share. */
export function DuplicateList(props: DuplicateListProps) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col divide-y rounded-lg border">
      {props.items.map((d) => (
        <li key={d.id} className="flex flex-col gap-3 p-4 md:flex-row md:items-center">
          <div className="grid min-w-0 flex-1 grid-cols-1 gap-3 sm:grid-cols-2">
            <Side c={d.contacts[0]} />
            <Side c={d.contacts[1]} />
          </div>
          <div className="flex min-w-0 flex-col text-sm md:w-64">
            <span>{t(`contactMerge.duplicates.reason.${d.reason}`, { value: d.value })}</span>
            <span className="text-muted-foreground text-xs">
              {t(`contactMerge.duplicates.source.${d.source}`)} · {props.dateText(d.createdAt)}
            </span>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" onClick={() => props.onReview(d)}>
              {t('contactMerge.duplicates.review')}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={props.pendingId === d.id}
              onClick={() => props.onDismiss(d)}
            >
              {t('contactMerge.duplicates.dismiss')}
            </Button>
          </div>
        </li>
      ))}
    </ul>
  );
}
