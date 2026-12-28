import { LockIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { useKindsText } from '../pages/found-kinds';

/** «Datos ocultos: tarjeta» beside a message omni hid data in (spec 0066 §9). */
export function RedactedMark({ kinds }: { kinds: readonly string[] }) {
  const { t } = useTranslation();
  const text = useKindsText();
  if (kinds.length === 0) return null;
  return (
    <span className="inline-flex items-center gap-1" title={t('privacy.messageMarkHint')}>
      <LockIcon aria-hidden="true" className="size-3" />
      {t('privacy.messageMark', { kinds: text(kinds) })}
    </span>
  );
}
