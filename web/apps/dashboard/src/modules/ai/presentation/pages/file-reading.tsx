import { Button } from '@omni/ui/components/button';
import { FileTextIcon, Loader2Icon, RotateCwIcon, ScanTextIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import {
  FAILURE_REASONS,
  type FailureReason,
  type ReadingKind,
  readingKindOf,
  retriable,
  transcriptPreview,
} from '../../domain/ai';
import { useRequestReading } from '../hooks/mutations';
import { useAiSummary, useReadings } from '../hooks/queries';
import { errorText, reasonText } from '../view-models/messages';

loadLazyTexts();

export interface FileReadingProps {
  conversationId: string;
  attachmentId: string;
  /** The file's kind: an audio is transcribed, an image is read; any other shows nothing. */
  fileKind: string;
}

/**
 * What the AI read from a file of the thread (spec 0054 §9): an audio's transcript or what an
 * image says, with «Ver más» when it is long; a working state while the provider reads it; why
 * it failed with «Reintentar»; or «Transcribir» / «Leer imagen» on a file nobody read. Nothing
 * when the company has no model for it.
 */
export function FileReading({ conversationId, attachmentId, fileKind }: FileReadingProps) {
  const kind = readingKindOf(fileKind);
  return kind ? <Reading conversationId={conversationId} attachmentId={attachmentId} kind={kind} /> : null;
}

function Reading({
  conversationId,
  attachmentId,
  kind,
}: {
  conversationId: string;
  attachmentId: string;
  kind: ReadingKind;
}) {
  const { t } = useTranslation();
  const summary = useAiSummary().data;
  const image = kind === 'image';
  const can = summary?.enabled === true && (image ? summary.features.vision : summary.features.transcription);
  const readings = useReadings(conversationId, summary?.enabled === true);
  const request = useRequestReading(conversationId);
  const [open, setOpen] = useState(false);
  const reading = readings.data?.find((r) => r.attachmentId === attachmentId && r.kind === kind);
  if (!can && !reading) return null;

  const ask = () => request.mutate({ attachmentId, kind });
  const error = request.error ? (
    <p role="alert" className="text-destructive text-xs">
      {errorText(t, request.error)}
    </p>
  ) : null;

  if (!reading) {
    if (readings.isPending) return null;
    const Icon = image ? ScanTextIcon : FileTextIcon;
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
          <Icon aria-hidden="true" />
          {image ? t('ai.imageReading.request') : t('ai.transcript.request')}
        </Button>
        {error}
      </div>
    );
  }
  if (reading.status === 'pending' || reading.status === 'running') {
    return (
      <p role="status" aria-live="polite" className="flex items-center gap-1.5 text-muted-foreground text-xs">
        <Loader2Icon className="size-3 animate-spin motion-reduce:animate-none" aria-hidden="true" />
        {image ? t('ai.imageReading.working') : t('ai.transcript.working')}
      </p>
    );
  }
  if (reading.status === 'done') {
    const preview = transcriptPreview(reading.text);
    return (
      <div className="max-w-[320px] rounded-md bg-background/60 px-2 py-1.5 text-xs">
        <p className="mb-0.5 font-medium text-muted-foreground">
          {image ? t('ai.imageReading.label') : t('ai.transcript.label')}
        </p>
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
  const provider = (FAILURE_REASONS as readonly string[]).includes(reason);
  const why = image
    ? provider
      ? t('ai.imageReading.provider', { reason: reasonText(t, reason as FailureReason) })
      : t(`ai.imageReading.reasons.${reason}`, { defaultValue: t('ai.imageReading.reasons.unavailable') })
    : t(`ai.transcript.reasons.${reason}`, { defaultValue: t('ai.transcript.reasons.unavailable') });
  return (
    <div className="flex flex-col items-start gap-1">
      <p className="text-muted-foreground text-xs">{why}</p>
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
