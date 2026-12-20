import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { TextField } from '@omni/ui/components/text-field';
import { useTranslation } from 'react-i18next';

import { type ContactSummary, displayName } from '../../domain/contact';
import {
  MERGE_FIELDS,
  type MergeField,
  type MergePick,
  type MergePicks,
  type MergePreview,
  movingProviders,
} from '../../domain/merge';

export interface MergePanelProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  query: string;
  onQueryChange: (q: string) => void;
  /** Search results; null while the query is too short. */
  results: ContactSummary[] | null;
  onChoose: (id: string) => void;
  /** The preview once the other contact is chosen. */
  preview: MergePreview | null;
  loading: boolean;
  picks: MergePicks | null;
  onPick: (field: MergeField, pick: MergePick) => void;
  onSwap: () => void;
  onChangeOther: () => void;
  onSubmit: () => void;
  pending: boolean;
  error?: string;
}

/**
 * The side panel of spec 0037 §9: find the other contact, see both side by side, choose the value
 * of each field and merge. It only shows what it is given.
 */
export function MergePanel(props: MergePanelProps) {
  const { t } = useTranslation();
  const p = props.preview;
  const name = (c: Pick<ContactSummary, 'name' | 'email' | 'phone'>) => displayName(c) || t('contactMerge.unnamed');
  const conflict = p !== null && p.conflictInboxes.length > 0;
  const blocked = p !== null && (p.kept.contact.blocked || p.other.contact.blocked);
  const providers = p ? movingProviders(p.other.contact) : [];

  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetContent closeLabel={t('contactMerge.close')} className="overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>{t('contactMerge.title')}</SheetTitle>
          <SheetDescription>{t('contactMerge.description')}</SheetDescription>
        </SheetHeader>
        <div className="flex flex-col gap-4 px-4 pb-4">
          {p === null && !props.loading ? (
            <>
              <TextField
                id="merge-search"
                label={t('contactMerge.search')}
                hint={t('contactMerge.searchHint')}
                type="search"
                value={props.query}
                onChange={(e) => props.onQueryChange(e.target.value)}
              />
              {props.results !== null && props.results.length === 0 ? (
                <p className="text-muted-foreground">{t('contactMerge.noResults')}</p>
              ) : null}
              {props.results && props.results.length > 0 ? (
                <ul className="flex flex-col gap-2">
                  {props.results.map((r) => (
                    <li key={r.id} className="flex items-center justify-between gap-2 rounded-md border p-2">
                      <span className="min-w-0 truncate">
                        <span className="font-medium">{name(r)}</span>
                        {r.email || r.phone ? (
                          <span className="text-muted-foreground">
                            {' '}
                            · {[r.email, r.phone].filter(Boolean).join(' · ')}
                          </span>
                        ) : null}
                      </span>
                      <Button type="button" size="sm" variant="outline" onClick={() => props.onChoose(r.id)}>
                        {t('contactMerge.choose')}
                      </Button>
                    </li>
                  ))}
                </ul>
              ) : null}
            </>
          ) : null}

          {props.loading ? <p role="status">{t('contactMerge.loading')}</p> : null}

          {p ? (
            <>
              <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
                <div className="rounded-md border p-2">
                  <p className="text-muted-foreground text-xs">{t('contactMerge.keeps')}</p>
                  <p className="font-medium">{name(p.kept.contact)}</p>
                </div>
                <Button type="button" size="sm" variant="ghost" onClick={props.onSwap} disabled={props.pending}>
                  {t('contactMerge.swap')}
                </Button>
                <div className="rounded-md border p-2">
                  <p className="text-muted-foreground text-xs">{t('contactMerge.goes')}</p>
                  <p className="font-medium">{name(p.other.contact)}</p>
                </div>
              </div>
              <div>
                <Button type="button" size="sm" variant="link" className="px-0" onClick={props.onChangeOther}>
                  {t('contactMerge.change')}
                </Button>
              </div>

              <table className="w-full text-left text-sm">
                <thead>
                  <tr>
                    <th className="py-1">{t('contactMerge.field')}</th>
                    <th className="py-1">{t('contactMerge.keeps')}</th>
                    <th className="py-1">{t('contactMerge.goes')}</th>
                  </tr>
                </thead>
                <tbody>
                  {MERGE_FIELDS.map((f) => {
                    const label = t(`contactMerge.fields.${f}`);
                    const chosen = props.picks?.[f] ?? p.picks[f];
                    return (
                      <tr key={f} className="border-t">
                        <th scope="row" className="py-2 font-normal">
                          {label}
                        </th>
                        {(['kept', 'other'] as const).map((side) => {
                          const value = (side === 'kept' ? p.kept.contact : p.other.contact)[f];
                          return (
                            <td key={side} className="py-2">
                              <label className="flex items-center gap-2">
                                <input
                                  type="radio"
                                  name={`merge-${f}`}
                                  aria-label={`${t('contactMerge.pickLabel', { field: label })}: ${value ?? t('contactMerge.empty')}`}
                                  checked={chosen === side}
                                  onChange={() => props.onPick(f, side)}
                                />
                                <span className={value ? '' : 'text-muted-foreground'}>
                                  {value ?? t('contactMerge.empty')}
                                </span>
                              </label>
                            </td>
                          );
                        })}
                      </tr>
                    );
                  })}
                </tbody>
              </table>

              <div className="flex flex-col gap-1 text-sm">
                <p className="font-medium">{t('contactMerge.moves')}</p>
                <p>{t('contactMerge.conversations', { count: p.other.conversations })}</p>
                <p>
                  {providers.length > 0
                    ? t('contactMerge.channels', { list: providers.join(', ') })
                    : t('contactMerge.noChannels')}
                </p>
                <p>{t('contactMerge.notes', { count: p.other.notes })}</p>
              </div>

              {blocked ? (
                <p role="status" className="rounded-md border border-destructive/40 p-2 text-sm">
                  {t('contactMerge.blockedNotice')}
                </p>
              ) : null}
              {conflict ? (
                <p role="alert" className="rounded-md border border-destructive/40 p-2 text-sm">
                  {t('contactMerge.conflict', { inboxes: p.conflictInboxes.map((i) => i.name).join(', ') })}
                </p>
              ) : null}
              <FormError message={props.error} />
              <Button type="button" disabled={conflict || props.pending} onClick={props.onSubmit}>
                {props.pending ? t('contactMerge.submitting') : t('contactMerge.submit')}
              </Button>
            </>
          ) : props.error ? (
            <FormError message={props.error} />
          ) : null}
        </div>
      </SheetContent>
    </Sheet>
  );
}
