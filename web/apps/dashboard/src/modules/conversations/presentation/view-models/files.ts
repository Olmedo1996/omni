import { useTranslation } from 'react-i18next';

import { formatBytes } from '@/shared/i18n/format';

import type { Attachment } from '../../domain/conversation';

/** Formats a file size in the language of the interface. */
export function useBytesText() {
  const { i18n } = useTranslation();
  return (bytes: number) => formatBytes(bytes, i18n.language);
}

/** How a message shows its files: ready images together in a grid, the rest one under another. */
export function splitFiles(files: readonly Attachment[]): { images: Attachment[]; others: Attachment[] } {
  const images: Attachment[] = [];
  const others: Attachment[] = [];
  for (const f of files) (f.kind === 'image' && f.status === 'ready' ? images : others).push(f);
  return { images, others };
}

/** Columns of the image grid: one image alone, then two per row. */
export const gridColumns = (count: number): 1 | 2 => (count <= 1 ? 1 : 2);
