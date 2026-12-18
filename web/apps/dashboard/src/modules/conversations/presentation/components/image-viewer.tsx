import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { type Attachment, attachmentUrl } from '../../domain/conversation';

/**
 * The images of one message, one at a time and as large as the screen allows (spec 0029 §9).
 * Esc closes and the arrow keys move between them. Loaded on demand: it is not in the thread's chunk.
 */
export default function ImageViewer({
  images,
  index,
  onIndex,
  onClose,
}: {
  images: readonly Attachment[];
  index: number;
  onIndex: (index: number) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const image = images[index];
  if (!image) return null;
  const many = images.length > 1;
  const go = (step: number) => onIndex((index + step + images.length) % images.length);
  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent
        closeLabel={t('attachments.files.close')}
        className="top-1/2 max-h-[92vh] max-w-[min(92vw,1200px)] -translate-y-1/2 items-center"
        onKeyDown={(e) => {
          if (!many) return;
          if (e.key === 'ArrowRight') go(1);
          else if (e.key === 'ArrowLeft') go(-1);
          else return;
          e.preventDefault();
        }}
      >
        <DialogTitle className="max-w-full truncate pr-8">{image.filename}</DialogTitle>
        <DialogDescription className={many ? undefined : 'sr-only'}>
          {t('attachments.files.viewer', { index: index + 1, total: images.length })}
        </DialogDescription>
        <img
          src={attachmentUrl(image.id)}
          alt={image.filename}
          className="max-h-[75vh] max-w-full rounded-md object-contain"
        />
        {many ? (
          <div className="flex gap-2">
            <Button type="button" size="sm" variant="outline" onClick={() => go(-1)}>
              <ChevronLeftIcon aria-hidden="true" />
              {t('attachments.files.previous')}
            </Button>
            <Button type="button" size="sm" variant="outline" onClick={() => go(1)}>
              {t('attachments.files.next')}
              <ChevronRightIcon aria-hidden="true" />
            </Button>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
