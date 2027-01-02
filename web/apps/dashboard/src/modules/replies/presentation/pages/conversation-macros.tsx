import { Button } from '@omni/ui/components/button';
import { Input } from '@omni/ui/components/input';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { PlayIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { byScopeThen, type Macro, type MacroApplication } from '../../domain/reply';
import { useMacros } from '../hooks/queries';
import { useActionText } from '../view-models/actions';
import { MacroPreviewDialog } from './macro-preview-dialog';

/** More macros than this and the section gets a search box (spec 0024 §9). */
const SEARCH_FROM = 8;

/** What the last macro applied here did, shown under the list. */
function AppliedNote({ macro, result }: { macro: Macro; result: MacroApplication }) {
  const { t } = useTranslation();
  const text = useActionText();
  if (result.duplicate) {
    return (
      <p role="status" className="text-xs text-muted-foreground">
        {t('replies.preview.duplicate')}
      </p>
    );
  }
  return (
    <div role="status" className="flex flex-col gap-1 text-xs">
      <p className="font-medium">{t('replies.preview.applied', { count: result.results.length })}</p>
      <ul className="flex flex-col gap-0.5 text-muted-foreground">
        {result.results.map((r) => {
          const action = macro.actions[r.index];
          if (!action) return null;
          return (
            <li key={r.index} className="truncate">
              {text(action)}
              {r.outcome === 'unchanged' ? ` (${t('replies.preview.unchanged')})` : ''}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Right panel → Macros: the person's macros, personal first; one opens its preview. */
export function ConversationMacros({
  conversationId,
  onResolved,
}: {
  conversationId: string;
  /** The macro resolved the conversation: the inbox may open the next one (spec 0026 §4). */
  onResolved?: () => void;
}) {
  const { t } = useTranslation();
  const macros = useMacros();
  const [query, setQuery] = useState('');
  const [chosen, setChosen] = useState<Macro | null>(null);
  const [open, setOpen] = useState(false);
  const [applied, setApplied] = useState<{ macro: Macro; result: MacroApplication } | null>(null);

  const all = [...(macros.data ?? [])].sort(byScopeThen((m) => m.name));
  const q = query.trim().toLowerCase();
  const shown = q === '' ? all : all.filter((m) => m.name.toLowerCase().includes(q));

  return (
    <section aria-label={t('replies.panel.title')} className="flex flex-col gap-3 p-4 text-sm">
      <h2 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{t('replies.panel.title')}</h2>
      {macros.isPending ? (
        <Skeleton className="h-8 w-full" />
      ) : macros.isError ? (
        <p className="text-muted-foreground">{t('replies.panel.loadError')}</p>
      ) : all.length === 0 ? (
        <p className="text-muted-foreground">
          {t('replies.panel.empty')}{' '}
          <Link to="/automation/macros" className="underline underline-offset-4">
            {t('replies.panel.manage')}
          </Link>
        </p>
      ) : (
        <>
          {all.length > SEARCH_FROM ? (
            <Input
              aria-label={t('replies.panel.search')}
              placeholder={t('replies.panel.search')}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          ) : null}
          <ul className="flex flex-col gap-1">
            {shown.map((m) => (
              <li key={m.id}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="w-full justify-start"
                  onClick={() => {
                    setChosen(m);
                    setOpen(true);
                  }}
                >
                  <PlayIcon aria-hidden="true" />
                  <span className="truncate">{m.name}</span>
                  <span className="ml-auto text-xs text-muted-foreground">{t(`replies.scopes.${m.scope}`)}</span>
                </Button>
              </li>
            ))}
          </ul>
        </>
      )}
      {applied ? <AppliedNote macro={applied.macro} result={applied.result} /> : null}
      <MacroPreviewDialog
        conversationId={conversationId}
        macro={chosen}
        open={open}
        onOpenChange={setOpen}
        onApplied={(macro, result) => setApplied({ macro, result })}
        onResolved={onResolved}
      />
    </section>
  );
}
