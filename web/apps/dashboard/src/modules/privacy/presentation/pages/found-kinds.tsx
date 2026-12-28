import { useTranslation } from 'react-i18next';

import { redactionLabel } from '../../domain/privacy';

/** «Datos ocultos: tarjeta, Pedido»: the kinds omni hid, named for people (spec 0066 §9). */
export function useKindsText() {
  const { t } = useTranslation();
  return (kinds: readonly string[]) =>
    kinds
      .map((k) => {
        const l = redactionLabel(k);
        return 'custom' in l ? l.custom : t(`privacy.found.${l.builtin}`);
      })
      .join(', ');
}

export function FoundKinds({ kinds }: { kinds: readonly string[] }) {
  const { t } = useTranslation();
  const text = useKindsText();
  return <p className="text-sm">{t('privacy.messageMark', { kinds: text(kinds) })}</p>;
}
