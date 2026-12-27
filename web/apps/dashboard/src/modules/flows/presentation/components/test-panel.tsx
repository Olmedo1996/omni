import { Button } from '@omni/ui/components/button';
import { Input } from '@omni/ui/components/input';
import { cn } from '@omni/ui/lib/utils';
import { RotateCcwIcon, SendIcon, XIcon } from 'lucide-react';
import { type FormEvent, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { FlowOption } from '../../domain/flow';

export interface TestEntry {
  id: number;
  from: 'bot' | 'you' | 'note';
  text: string;
  options?: FlowOption[];
}

/** Probar: a chat with the draft, as the customer would see it (spec 0063 §9). */
export function TestPanel({
  entries,
  started,
  waitingAnswer,
  canTimeout,
  askCondition,
  finished,
  busy,
  error,
  onStart,
  onAnswer,
  onOption,
  onTimeout,
  onCondition,
  onClose,
}: {
  entries: TestEntry[];
  started: boolean;
  waitingAnswer: boolean;
  canTimeout: boolean;
  askCondition: boolean;
  finished: boolean;
  busy: boolean;
  error?: string;
  onStart: () => void;
  onAnswer: (text: string) => void;
  onOption: (position: number) => void;
  onTimeout: () => void;
  onCondition: (holds: boolean) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const end = useRef<HTMLDivElement>(null);
  const count = entries.length;
  useEffect(() => {
    void count;
    end.current?.scrollIntoView?.({ block: 'end' });
  }, [count]);
  const last = [...entries].reverse().find((e) => e.from === 'bot');
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const v = text.trim();
    if (!v) return;
    setText('');
    onAnswer(v);
  };
  return (
    <div className="flex h-full flex-col gap-3" data-testid="test-panel">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h2 className="text-sm font-semibold">{t('flows.test.title')}</h2>
          <p className="text-xs text-muted-foreground">{t('flows.test.hint')}</p>
        </div>
        <Button type="button" size="icon" variant="ghost" aria-label={t('flows.builder.closeTest')} onClick={onClose}>
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      <div
        className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto rounded-md border bg-muted/30 p-2"
        role="log"
        aria-live="polite"
      >
        {entries.map((e) => (
          <div
            key={e.id}
            className={cn(
              'max-w-[85%] whitespace-pre-line break-words rounded-lg px-3 py-2 text-sm',
              e.from === 'you' && 'self-end bg-primary text-primary-foreground',
              e.from === 'bot' && 'self-start border bg-card',
              e.from === 'note' && 'self-center bg-transparent px-0 text-center text-xs text-muted-foreground',
            )}
          >
            <span className="sr-only">
              {e.from === 'you' ? t('flows.test.you') : e.from === 'bot' ? t('flows.test.bot') : ''}
            </span>
            {e.text}
            {e.options && e.options.length > 0 ? (
              <div className="mt-2 flex flex-wrap gap-1">
                {e.options.map((o, i) => (
                  <Button
                    key={o.id}
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={busy || !waitingAnswer || e !== last}
                    onClick={() => onOption(i + 1)}
                  >
                    {o.title}
                  </Button>
                ))}
              </div>
            ) : null}
          </div>
        ))}
        <div ref={end} />
      </div>
      {error ? (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      ) : null}
      {askCondition ? (
        <div className="flex flex-col gap-2 rounded-md border p-2">
          <p className="text-sm">{t('flows.test.condition')}</p>
          <div className="flex gap-2">
            <Button type="button" size="sm" disabled={busy} onClick={() => onCondition(true)}>
              {t('flows.test.yes')}
            </Button>
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => onCondition(false)}>
              {t('flows.test.no')}
            </Button>
          </div>
        </div>
      ) : null}
      {started && !finished && waitingAnswer ? (
        <form className="flex gap-2" onSubmit={submit}>
          <Input
            aria-label={t('flows.test.answer')}
            placeholder={t('flows.test.answer')}
            value={text}
            maxLength={1024}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
          />
          <Button type="submit" size="icon" disabled={busy || text.trim() === ''} aria-label={t('flows.test.send')}>
            <SendIcon aria-hidden="true" />
          </Button>
        </form>
      ) : null}
      <div className="flex flex-wrap gap-2">
        {started ? (
          <Button type="button" variant="outline" size="sm" disabled={busy} onClick={onStart}>
            <RotateCcwIcon aria-hidden="true" />
            {t('flows.test.restart')}
          </Button>
        ) : (
          <Button type="button" size="sm" disabled={busy} onClick={onStart}>
            {t('flows.test.start')}
          </Button>
        )}
        {started && !finished && canTimeout ? (
          <Button type="button" variant="outline" size="sm" disabled={busy} onClick={onTimeout}>
            {t('flows.test.timeout')}
          </Button>
        ) : null}
      </div>
    </div>
  );
}
