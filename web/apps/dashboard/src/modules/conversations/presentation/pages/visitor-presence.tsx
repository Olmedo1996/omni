import { useTranslation } from 'react-i18next';

import type { Conversation } from '../../domain/conversation';
import { useVisitorTyping } from '../hooks/typing';

/**
 * Under the thread of a web chat (spec 0028): the visitor writing, or a notice that they do not
 * have the chat open, so the person knows the answer waits for them to come back.
 */
export function VisitorPresence({ c }: { c: Conversation }) {
  const { t } = useTranslation();
  const typing = useVisitorTyping(c.id);
  const offline = c.visitor !== undefined && !c.visitor.online && !typing;
  return (
    <div aria-live="polite" className="px-4 text-xs text-muted-foreground empty:hidden">
      {typing ? <p className="py-1">{t('webchat.inbox.typing')}</p> : null}
      {offline ? <p className="py-1">{t('webchat.inbox.offline')}</p> : null}
    </div>
  );
}
