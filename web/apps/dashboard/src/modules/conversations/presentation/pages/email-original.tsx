import { Button } from '@omni/ui/components/button';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { emailFrameDocument } from '../../domain/email-frame';
import { useMessageEmail } from '../hooks/queries';

export interface EmailOriginalProps {
  conversationId: string;
  messageId: string;
  /** Who sent it, for the title of the frame. */
  from: string;
}

/**
 * The original mail (spec 0035 §6) in a frame with an empty sandbox: no scripts, no same
 * origin, no forms. Remote images stay blocked until the agent asks for them; links open in a
 * new tab. Loaded on its own (lazy), only when the agent opens it.
 */
export function EmailOriginal({ conversationId, messageId, from }: EmailOriginalProps) {
  const { t } = useTranslation();
  const q = useMessageEmail(conversationId, messageId, true);
  const [images, setImages] = useState(false);
  if (q.isPending) return <p className="text-xs opacity-80">{t('email.loadingOriginal')}</p>;
  if (q.isError || !q.data) return <p className="text-xs opacity-80">{t('email.originalFailed')}</p>;
  return (
    <div className="mt-2 flex flex-col gap-2">
      {q.data.hasRemoteImages && !images ? (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="opacity-80">{t('email.imagesBlocked')}</span>
          <Button type="button" size="sm" variant="outline" onClick={() => setImages(true)}>
            {t('email.loadImages')}
          </Button>
        </div>
      ) : null}
      <iframe
        title={t('email.frameTitle', { from })}
        sandbox="allow-popups allow-popups-to-escape-sandbox"
        referrerPolicy="no-referrer"
        srcDoc={emailFrameDocument(q.data.html, images)}
        className="h-96 w-full resize-y rounded border bg-white"
        data-testid="email-original"
      />
    </div>
  );
}
