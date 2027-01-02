import { useNavigate } from '@tanstack/react-router';
import { useEffect, useId, useMemo, useState } from 'react';

import { type CannedReply, type ReplyOptions, rankReplies, render, type Values } from '../../domain/reply';
import { ReplyMenu } from '../components/reply-menu';
import { useReplies } from '../hooks/queries';
import { useVariableLabel } from '../view-models/variables';

/** Most rows the menu draws; typing more narrows it. */
const MAX_SHOWN = 50;

/** A key the composer offers the open menu; true when the menu used it. */
export type MenuKeyHandler = (key: string) => boolean;

/** What the composer passes to the menu it opens with `/` (spec 0024 §4). */
export interface ReplyMenuSlot {
  /** What was typed after `/`, in lowercase. */
  query: string;
  /**
   * Puts the text in place of `/query`; `missing` names, as people read them, the variables left
   * without a value; `options` are the reply's choices for the contact (spec 0062), if any.
   */
  onInsert: (text: string, missing: string[], options?: ReplyOptions) => void;
  onClose: () => void;
  /** The menu registers how it handles arrows, Enter, Tab and Esc while it is open. */
  bindKeys: (handler: MenuKeyHandler | null) => void;
}

/**
 * The `/` menu of the composer: the replies of the person, ranked as they type, with the
 * variables filled from the open conversation when one is picked.
 */
export function ComposerReplyMenu({ query, values, onInsert, onClose, bindKeys }: ReplyMenuSlot & { values: Values }) {
  const id = useId();
  const navigate = useNavigate();
  const replies = useReplies();
  const shown = useMemo(() => rankReplies(replies.data ?? [], query).slice(0, MAX_SHOWN), [replies.data, query]);
  const [active, setActive] = useState(0);
  const index = Math.min(active, Math.max(shown.length - 1, 0));

  // A new query starts again at the top.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset on each new query.
  useEffect(() => setActive(0), [query]);

  const label = useVariableLabel();
  const pick = (r: CannedReply) => {
    const out = render(r.body, values);
    onInsert(out.text, out.missing.map(label), r.options ?? undefined);
  };

  useEffect(() => {
    bindKeys((key) => {
      switch (key) {
        case 'ArrowDown':
          setActive(shown.length === 0 ? 0 : (index + 1) % shown.length);
          return true;
        case 'ArrowUp':
          setActive(shown.length === 0 ? 0 : (index - 1 + shown.length) % shown.length);
          return true;
        case 'Enter':
        case 'Tab': {
          const r = shown[index];
          if (!r) return false;
          pick(r);
          return true;
        }
        case 'Escape':
          onClose();
          return true;
        default:
          return false;
      }
    });
    return () => bindKeys(null);
  });

  return (
    <ReplyMenu
      id={id}
      replies={shown}
      active={index}
      loading={replies.isPending}
      failed={replies.isError}
      onPick={pick}
      onHover={setActive}
      onCreate={() => void navigate({ to: '/automation/replies' })}
    />
  );
}
