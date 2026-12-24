import { Button } from '@omni/ui/components/button';
import { SmilePlusIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  currentReaction,
  groupReactions,
  nextReaction,
  QUICK_REACTIONS,
  type Reaction,
  type ReactionMode,
} from '../../domain/reactions';
import { cx as cn } from '../view-models/classes';

/**
 * The reactions under a message and the button to react (spec 0045): one chip per emoji with
 * who put it, and six quick reactions. The company's reaction goes to the contact; a note or a
 * channel without reactions keeps the person's own, seen only by the team.
 */
export function Reactions({
  reactions,
  mode,
  me,
  people,
  mine,
  onReact,
}: {
  reactions: readonly Reaction[];
  mode: ReactionMode;
  me?: string | null;
  people?: ReadonlyMap<string, string>;
  /** The message is the company's: the row aligns to the right. */
  mine: boolean;
  /** Sends the choice ("" removes); absent shows the reactions without the button. */
  onReact?: (emoji: string) => void;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const groups = groupReactions(reactions);
  const canReact = onReact !== undefined && mode !== null;
  if (groups.length === 0 && !canReact) return null;
  const current = currentReaction(reactions, mode, me ?? null);
  const who = (r: Reaction) =>
    r.actor === 'contact'
      ? t('conversations.reactions.contact')
      : r.userId !== null && r.userId === me
        ? t('conversations.thread.you')
        : (r.userId ? people?.get(r.userId) : undefined) || t('conversations.activity.someone');
  const choose = (emoji: string) => {
    setOpen(false);
    onReact?.(nextReaction(current, emoji));
  };
  const blocked = mode?.kind === 'blocked' ? t(`conversations.reactions.blocked.${mode.reason}`) : null;
  return (
    <div className={cn('flex flex-wrap items-center gap-1 px-1', mine ? 'justify-end' : 'justify-start')}>
      {groups.map((g) => {
        const names = g.reactions.map(who).join(', ');
        const failed = g.reactions.find((r) => r.delivery === 'failed');
        const pending = g.reactions.some((r) => r.delivery === 'pending');
        const selected = current?.emoji === g.emoji;
        const label = failed
          ? t('conversations.reactions.failed', { emoji: g.emoji, names })
          : t('conversations.reactions.chip', { emoji: g.emoji, names });
        return (
          <button
            key={g.emoji}
            type="button"
            disabled={!canReact || mode?.kind === 'blocked'}
            aria-pressed={canReact ? selected : undefined}
            aria-label={label}
            title={label}
            onClick={() => choose(g.emoji)}
            className={cn(
              'inline-flex items-center gap-1 rounded-full border bg-background px-2 py-0.5 text-xs shadow-sm',
              selected && 'border-primary bg-primary/10',
              pending && 'opacity-60',
              failed && 'border-destructive',
              'disabled:cursor-default',
            )}
          >
            <span aria-hidden="true">{g.emoji}</span>
            {g.reactions.length > 1 ? <span className="text-muted-foreground">{g.reactions.length}</span> : null}
          </button>
        );
      })}
      {canReact ? (
        <div className="relative">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className={cn(
              'size-6 text-muted-foreground opacity-0 transition-opacity group-hover/msg:opacity-100 focus-visible:opacity-100',
              (open || groups.length > 0) && 'opacity-100',
            )}
            aria-label={blocked ?? t('conversations.reactions.add')}
            title={blocked ?? t('conversations.reactions.add')}
            aria-expanded={open}
            disabled={blocked !== null}
            onClick={() => setOpen((o) => !o)}
          >
            <SmilePlusIcon aria-hidden="true" className="size-4" />
          </Button>
          {open ? (
            <div
              role="toolbar"
              aria-label={t('conversations.reactions.picker')}
              className={cn(
                'absolute bottom-full z-20 mb-1 flex items-center gap-0.5 rounded-lg border bg-popover p-1 shadow-md',
                mine ? 'right-0' : 'left-0',
              )}
              onKeyDown={(e) => {
                if (e.key === 'Escape') setOpen(false);
              }}
            >
              {QUICK_REACTIONS.map((emoji) => (
                <button
                  key={emoji}
                  type="button"
                  aria-label={t('conversations.reactions.react', { emoji })}
                  aria-pressed={current?.emoji === emoji}
                  className={cn(
                    'rounded-md px-1.5 py-1 text-lg hover:bg-accent',
                    current?.emoji === emoji && 'bg-accent',
                  )}
                  onClick={() => choose(emoji)}
                >
                  {emoji}
                </button>
              ))}
              {current ? (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="ml-1 h-8 px-2 text-xs"
                  onClick={() => choose(current.emoji)}
                >
                  {t('conversations.reactions.remove')}
                </Button>
              ) : null}
              {mode?.kind === 'own' ? (
                <span className="px-2 text-xs whitespace-nowrap text-muted-foreground">
                  {t('conversations.reactions.teamOnly')}
                </span>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
