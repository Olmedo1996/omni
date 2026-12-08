import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

import type { PlainMessageKey } from '.';

/** Translated tab title of a page: "Miembros · omni". */
export function useDocumentTitle(key: PlainMessageKey): void {
  const { t } = useTranslation();
  const title = t(key);
  useEffect(() => {
    document.title = `${title} · omni`;
  }, [title]);
}
