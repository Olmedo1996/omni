import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useTranslateMessage } from '@/shared/i18n/message';
import { MIN_SEARCH } from '../../application/use-cases/contacts';
import type { MergeField, MergePick, MergePicks } from '../../domain/merge';
import type { MergePanelProps } from '../components/merge-panel';
import { errorMessage } from '../view-models/messages';
import { useMergePreview } from './merge-queries';
import { useMergeActions } from './mutations';
import { useContactList } from './queries';

/**
 * The state of the merge panel of a contact (spec 0037 §4): the search, which contact stays
 * (by default the one with more conversations), the picks and the merge itself.
 */
export function useContactMerge(currentId: string) {
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [pair, setPair] = useState<{ kept: string; other: string } | null>(null);
  const [suggest, setSuggest] = useState(false);
  const [picks, setPicks] = useState<MergePicks | null>(null);
  const searching = query.trim().length >= MIN_SEARCH;
  const list = useContactList({ q: query, sort: 'name', blocked: false, deleted: false }, open && searching && !pair);
  const preview = useMergePreview(pair?.kept ?? currentId, pair?.other ?? null);
  const { merge } = useMergeActions();

  // The first preview of a pair proposes the contact with more conversations as the one that stays.
  useEffect(() => {
    const p = preview.data;
    if (!suggest || !p || !pair) return;
    setSuggest(false);
    if (p.suggestedKeptId !== pair.kept) setPair({ kept: pair.other, other: pair.kept });
  }, [suggest, preview.data, pair]);

  const choose = (other: string, suggestKept = true) => {
    merge.reset();
    setPicks(null);
    setPair({ kept: currentId, other });
    setSuggest(suggestKept);
  };
  const reset = () => {
    merge.reset();
    setPicks(null);
    setPair(null);
    setSuggest(false);
  };

  const p = preview.data && pair && preview.data.kept.contact.id === pair.kept ? preview.data : null;
  const err = merge.error ?? (preview.isError ? preview.error : null);
  const panel: MergePanelProps = {
    open,
    onOpenChange: (o) => {
      setOpen(o);
      if (!o) {
        reset();
        setQuery('');
      }
    },
    query,
    onQueryChange: setQuery,
    results:
      searching && !pair ? (list.data?.pages.flatMap((pg) => pg.items) ?? []).filter((c) => c.id !== currentId) : null,
    onChoose: (id) => choose(id),
    preview: p,
    loading: pair !== null && (preview.isLoading || (suggest && !preview.isError)),
    picks,
    onPick: (field: MergeField, pick: MergePick) => p && setPicks({ ...(picks ?? p.picks), [field]: pick }),
    onSwap: () => {
      if (!pair) return;
      merge.reset();
      setPicks(null);
      setPair({ kept: pair.other, other: pair.kept });
    },
    onChangeOther: reset,
    onSubmit: () => {
      if (!p) return;
      merge.mutate(
        {
          keptId: p.kept.contact.id,
          input: {
            otherId: p.other.contact.id,
            keptVersion: p.kept.contact.version,
            otherVersion: p.other.contact.version,
            picks: picks ?? p.picks,
          },
        },
        {
          onSuccess: (kept) => {
            setOpen(false);
            reset();
            setQuery('');
            if (kept.id !== currentId) void navigate({ to: '/contacts/$contactId', params: { contactId: kept.id } });
          },
        },
      );
    },
    pending: merge.isPending,
    error: err ? translate(errorMessage(err)) : undefined,
  };

  /** Opens the panel, with the other contact already chosen when it is known (a duplicate). */
  const start = (other?: string) => {
    setOpen(true);
    if (other) choose(other, false);
  };
  return { panel, start };
}
