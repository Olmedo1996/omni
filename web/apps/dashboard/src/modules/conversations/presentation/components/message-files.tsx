import {
  AlertTriangleIcon,
  DownloadIcon,
  FileArchiveIcon,
  FileIcon,
  ImageOffIcon,
  Loader2Icon,
  RotateCwIcon,
} from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Attachment, attachmentUrl } from '../../domain/conversation';
import { cx as cn } from '../view-models/classes';
import { gridColumns, splitFiles, useBytesText } from '../view-models/files';

const CHIP =
  'flex max-w-[320px] items-center gap-2 rounded-md border bg-background/60 px-2 py-1.5 text-xs text-foreground';

/**
 * The files of a message (spec 0029 §9): ready images in a grid that opens the viewer, audio
 * and video with the browser's player, documents as a chip to download, and the state of a
 * file still downloading or that could not be kept.
 */
export function MessageFiles({
  files,
  onOpenImage,
  settingsLink,
  fileExtra,
}: {
  files: readonly Attachment[];
  /** Opens the viewer on one of `images`, the ready images of the message in order. */
  onOpenImage: (images: Attachment[], index: number) => void;
  /** Where an admin changes the kinds the inbox accepts; absent for everyone else. */
  settingsLink?: ReactNode;
  /** Drawn under a ready audio or image: what the AI read from it (spec 0054). */
  fileExtra?: (file: Attachment) => ReactNode;
}) {
  const { images, others } = splitFiles(files);
  if (files.length === 0) return null;
  return (
    <div className="mb-1 flex flex-col gap-1.5">
      {images.length > 0 ? (
        <div className={cn('grid max-w-[320px] gap-1', gridColumns(images.length) === 2 && 'grid-cols-2')}>
          {images.map((img, i) => (
            <ImageTile key={img.id} file={img} square={images.length > 1} onOpen={() => onOpenImage(images, i)} />
          ))}
        </div>
      ) : null}
      {fileExtra ? images.map((img) => <div key={`reading-${img.id}`}>{fileExtra(img)}</div>) : null}
      {others.map((f) => (
        <OtherFile key={f.id} file={f} settingsLink={settingsLink} fileExtra={fileExtra} />
      ))}
    </div>
  );
}

function ImageTile({ file, square, onOpen }: { file: Attachment; square: boolean; onOpen: () => void }) {
  const { t } = useTranslation();
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  if (failed) {
    return (
      <div className={CHIP}>
        <ImageOffIcon className="size-4 shrink-0" aria-hidden="true" />
        <span className="min-w-0 flex-1 truncate">{t('attachments.files.loadFailed', { name: file.filename })}</span>
        <button
          type="button"
          className="inline-flex items-center gap-1 underline underline-offset-2"
          onClick={() => {
            setFailed(false);
            setAttempt((a) => a + 1);
          }}
        >
          <RotateCwIcon className="size-3" aria-hidden="true" />
          {t('attachments.files.retry')}
        </button>
      </div>
    );
  }
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={t('attachments.files.open', { name: file.filename })}
      className="block overflow-hidden rounded-md bg-muted outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <img
        key={attempt}
        src={attempt === 0 ? attachmentUrl(file.id) : `${attachmentUrl(file.id)}?retry=${attempt}`}
        alt={file.filename}
        loading="lazy"
        decoding="async"
        onError={() => setFailed(true)}
        className={cn('block max-w-[320px]', square ? 'aspect-square size-full object-cover' : 'max-h-80 w-auto')}
      />
    </button>
  );
}

function OtherFile({
  file,
  settingsLink,
  fileExtra,
}: {
  file: Attachment;
  settingsLink?: ReactNode;
  fileExtra?: (file: Attachment) => ReactNode;
}) {
  const { t } = useTranslation();
  const bytes = useBytesText();
  if (file.status === 'pending') {
    return (
      <div className={CHIP} role="status" aria-live="polite">
        <Loader2Icon className="size-4 shrink-0 animate-spin motion-reduce:animate-none" aria-hidden="true" />
        <span className="min-w-0 flex-1 truncate">{t('attachments.files.downloading')}</span>
      </div>
    );
  }
  if (file.status === 'failed') {
    if (file.failureReason === 'kind_not_accepted') {
      return (
        <div className={cn(CHIP, 'flex-wrap bg-muted text-muted-foreground')}>
          <FileIcon className="size-4 shrink-0" aria-hidden="true" />
          <span className="min-w-0 flex-1">{t(`attachments.files.notAccepted.${file.kind}`)}</span>
          {settingsLink}
        </div>
      );
    }
    return (
      <div className={cn(CHIP, 'border-destructive/40 text-destructive')}>
        <AlertTriangleIcon className="size-4 shrink-0" aria-hidden="true" />
        <span className="min-w-0 flex-1">{t(`attachments.files.failed.${file.failureReason ?? 'unavailable'}`)}</span>
      </div>
    );
  }
  const url = attachmentUrl(file.id);
  if (file.kind === 'audio') {
    return (
      <div className="flex flex-col gap-1">
        {/* biome-ignore lint/a11y/useMediaCaption: customers' voice notes come with no captions; the transcript is under it. */}
        <audio controls preload="none" src={url} className="w-[280px] max-w-full" aria-label={file.filename} />
        {fileExtra?.(file)}
      </div>
    );
  }
  if (file.kind === 'video') {
    return (
      // biome-ignore lint/a11y/useMediaCaption: customers' videos come with no captions.
      <video
        controls
        preload="metadata"
        src={url}
        className="max-h-80 w-[320px] max-w-full rounded-md bg-black"
        aria-label={file.filename}
      />
    );
  }
  const Icon = file.kind === 'archive' ? FileArchiveIcon : FileIcon;
  return (
    <div className={CHIP}>
      <Icon className="size-4 shrink-0" aria-hidden="true" />
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{file.filename}</span>
        <span className="block text-muted-foreground">{bytes(file.size)}</span>
      </span>
      <a
        href={url}
        download={file.filename}
        aria-label={t('attachments.files.download', { name: file.filename })}
        className="rounded p-1 hover:bg-muted"
      >
        <DownloadIcon className="size-4" aria-hidden="true" />
      </a>
    </div>
  );
}
