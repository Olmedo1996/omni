import { Button } from '@omni/ui/components/button';
import { FileTextIcon, Loader2Icon, RotateCwIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { retriable, transcriptPreview } from '../../domain/ai';
import { useRequestReading } from '../hooks/mutations';
import { useAiSummary, useReadings } from '../hooks/queries';
import { errorText } from '../view-models/messages';

loadLazyTexts();

export interface AudioTranscriptProps {
  conversationId: string;
  attachmentId: string;
}

/**
 * The transcript under an audio of the thread (spec 0054 §9): the text with «Ver más» when it
 * is long, «Transcribiendo…» while the provider works, why it failed with «Reintentar», or
 * «Transcribir» on an audio nobody transcribed; nothing when the company has no model for it.
 */
export function AudioTranscript({ conversationId, attachmentId }: AudioTranscriptProps) {
  const { t } = useTranslation();
  const summary = useAiSummary().data;
  const can = summary?.enabled === true && summary.features.transcription;
  const readings = useReadings(conversationId, can);
  const request = useRequestReading(conversationId);
  const [open, setOpen] = useState(false);
  const reading = readings.data?.find((r) => r.attachmentId === attachmentId);
  if (!can && !reading) return null;

  const ask = () => request.mutate(attachmentId);
  const error = request.error ? (
    <p role="alert" className="text-destructive text-xs">
      {errorText(t, request.error)}
    </p>
  ) : null;

  if (!reading) {
    if (readings.isPending) return null;
    return (
      <div className="flex flex-col items-start gap-1">
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 px-2 text-xs"
          onClick={ask}
          disabled={request.isPending}
        >
          <FileTextIcon aria-hidden="true" />
          {t('ai.transcript.request')}
        </Button>
        {error}
      </div>
    );
  }
  if (reading.status === 'pending' || reading.status === 'running') {
    return (
      <p role="status" aria-live="polite" className="flex items-center gap-1.5 text-muted-foreground text-xs">
        <Loader2Icon className="size-3 animate-spin motion-reduce:animate-none" aria-hidden="true" />
        {t('ai.transcript.working')}
      </p>
    );
  }
  if (reading.status === 'done') {
    const preview = transcriptPreview(reading.text);
    return (
      <div className="max-w-[320px] rounded-md bg-background/60 px-2 py-1.5 text-xs">
        <p className="mb-0.5 font-medium text-muted-foreground">{t('ai.transcript.label')}</p>
        <p className="whitespace-pre-wrap break-words" lang={reading.language || undefined}>
          {open ? reading.text : preview.text}
        </p>
        {preview.cut ? (
          <button
            type="button"
            className="mt-0.5 underline underline-offset-2"
            aria-expanded={open}
            onClick={() => setOpen((o) => !o)}
          >
            {open ? t('ai.transcript.less') : t('ai.transcript.more')}
          </button>
        ) : null}
      </div>
    );
  }
  const reason = reading.reason ?? 'unavailable';
  return (
    <div className="flex flex-col items-start gap-1">
      <p className="text-muted-foreground text-xs">
        {t(`ai.transcript.reasons.${reason}`, { defaultValue: t('ai.transcript.reasons.unavailable') })}
      </p>
      {can && retriable(reading) ? (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 px-2 text-xs"
          onClick={ask}
          disabled={request.isPending}
        >
          <RotateCwIcon aria-hidden="true" />
          {t('ai.transcript.retry')}
        </Button>
      ) : null}
      {error}
    </div>
  );
}
