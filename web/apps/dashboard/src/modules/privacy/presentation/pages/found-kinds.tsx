import { useTranslation } from 'react-i18next';

import { useKindsText } from '../components/kinds-text';

/** «Datos ocultos: tarjeta, Pedido» under the try box (spec 0066 §9). */
export function FoundKinds({ kinds }: { kinds: readonly string[] }) {
  const { t } = useTranslation();
  const text = useKindsText();
  return <p className="text-sm">{t('privacy.messageMark', { kinds: text(kinds) })}</p>;
}
