import { Button } from '@omni/ui/components/button';
import { SquareIcon, Trash2Icon } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { VoiceState } from '../view-models/voice';

function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/**
 * The voice note being recorded (spec 0084): its time and Detener, then a player to listen to
 * it before it goes with the message, or Descartar.
 */
export function VoiceBar({
  state,
  onStop,
  onCancel,
  onAttach,
}: {
  state: VoiceState;
  onStop: () => void;
  onCancel: () => void;
  onAttach: (file: File) => void;
}) {
  const { t } = useTranslation();
  const [now, setNow] = useState(() => Date.now());
  const recording = state.step === 'recording';
  useEffect(() => {
    if (!recording) return;
    const id = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(id);
  }, [recording]);

  if (state.step === 'idle') return null;
  if (state.step === 'failed') {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t(`conversations.voice.${state.reason}`)}
      </p>
    );
  }
  return (
    <div className="flex items-center gap-2 rounded-md border px-2 py-1.5" aria-live="polite">
      {state.step === 'recording' ? (
        <>
          <span aria-hidden="true" className="size-2.5 animate-pulse rounded-full bg-destructive" />
          <span className="text-sm tabular-nums">
            {t('conversations.voice.recording', { time: clock(now - state.startedAt) })}
          </span>
          <span className="flex-1" />
          <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
            <Trash2Icon aria-hidden="true" />
            {t('conversations.voice.discard')}
          </Button>
          <Button type="button" size="sm" variant="secondary" onClick={onStop}>
            <SquareIcon aria-hidden="true" />
            {t('conversations.voice.stop')}
          </Button>
        </>
      ) : (
        <>
          {/* biome-ignore lint/a11y/useMediaCaption: a voice note the agent just recorded has no captions */}
          <audio controls src={state.url} className="h-8 min-w-0 flex-1" aria-label={t('conversations.voice.listen')} />
          <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
            <Trash2Icon aria-hidden="true" />
            {t('conversations.voice.discard')}
          </Button>
          <Button type="button" size="sm" onClick={() => onAttach(state.file)}>
            {t('conversations.voice.attach')}
          </Button>
        </>
      )}
    </div>
  );
}
