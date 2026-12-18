import { AlertTriangleIcon, FileIcon, XIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { cx as cn } from '../view-models/classes';
import type { DraftFile } from '../view-models/drafts';
import { useBytesText } from '../view-models/files';
import { errorMessage } from '../view-models/messages';

/**
 * The files of the message being written (spec 0029 §9): name, size, an upload bar and an X.
 * A file that failed, or that the channel cannot send, says so in red.
 */
export function ComposerFiles({ files, onRemove }: { files: readonly DraftFile[]; onRemove: (key: string) => void }) {
  const { t } = useTranslation();
  const bytes = useBytesText();
  if (files.length === 0) return null;
  return (
    <ul className="flex flex-wrap gap-2" aria-live="polite">
      {files.map((f) => {
        const bad = f.state === 'failed' || f.unsupported;
        return (
          <li
            key={f.key}
            className={cn(
              'relative flex w-56 items-center gap-2 overflow-hidden rounded-md border px-2 py-1.5 text-xs',
              bad && 'border-destructive/50 text-destructive',
            )}
          >
            {bad ? (
              <AlertTriangleIcon className="size-4 shrink-0" aria-hidden="true" />
            ) : (
              <FileIcon className="size-4 shrink-0" aria-hidden="true" />
            )}
            <span className="min-w-0 flex-1">
              <span className="block truncate font-medium">{f.name}</span>
              <span className={cn('block', !bad && 'text-muted-foreground')}>
                {f.unsupported
                  ? t('attachments.files.unsupported')
                  : f.state === 'failed'
                    ? errorMessage(t, f.error)
                    : bytes(f.size)}
              </span>
              <span className="sr-only">
                {f.state === 'uploading'
                  ? t('attachments.files.uploading', { name: f.name })
                  : f.state === 'ready' && !f.unsupported
                    ? t('attachments.files.uploaded', { name: f.name })
                    : ''}
              </span>
            </span>
            <button
              type="button"
              onClick={() => onRemove(f.key)}
              aria-label={t('attachments.files.remove', { name: f.name })}
              className="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <XIcon className="size-3.5" aria-hidden="true" />
            </button>
            {f.state === 'uploading' ? (
              <span aria-hidden="true" className="absolute inset-x-0 bottom-0 h-0.5 overflow-hidden bg-muted">
                <span className="block h-full w-1/3 animate-pulse bg-primary motion-reduce:animate-none" />
              </span>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}
