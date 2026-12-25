import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { HelpCenterFields, WrittenFields } from '../../domain/knowledge';
import { KNOWLEDGE_KEY } from './queries';

function useDone() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: KNOWLEDGE_KEY });
}

/** Creates an article or FAQ, or saves one at the version read. */
export function useSaveWritten() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: WrittenFields }) =>
      v.id === null
        ? c.knowledge.createWritten(v.fields)
        : c.knowledge.update(v.id, v.version, {
            title: v.fields.title,
            body: v.fields.body,
            publish: v.fields.publish,
          }),
    onSettled: done,
  });
}

export function useAddPage() {
  const c = useContainer();
  const done = useDone();
  return useMutation({ mutationFn: (url: string) => c.knowledge.addPage(url), onSettled: done });
}

export function usePublish() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { id: string; version: number; publish: boolean }) =>
      c.knowledge.update(v.id, v.version, { publish: v.publish }),
    onSettled: done,
  });
}

export function useRemoveSource() {
  const c = useContainer();
  const done = useDone();
  return useMutation({ mutationFn: (id: string) => c.knowledge.remove(id), onSettled: done });
}

/** Uploads a new PDF, or another file for a PDF source (id and version set). */
export function useSavePdf() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; file: File; title: string; publish: boolean }) =>
      v.id === null
        ? c.knowledge.uploadPdf(v.file, v.title, v.publish)
        : c.knowledge.replacePdf(v.id, v.version, v.file),
    onSettled: done,
  });
}

export function useRefreshPage() {
  const c = useContainer();
  const done = useDone();
  return useMutation({ mutationFn: (id: string) => c.knowledge.refresh(id), onSettled: done });
}

/** Places an article or FAQ in the help center (public, category, address). */
export function usePlaceSource() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: {
      id: string;
      version: number;
      change: { public?: boolean; categoryId?: string | null; slug?: string };
    }) => c.knowledge.place(v.id, v.version, v.change),
    onSettled: done,
  });
}

export function useSaveHelpCenter() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { fields: HelpCenterFields; version: number }) => c.knowledge.saveHelpCenter(v.fields, v.version),
    onSettled: done,
  });
}

/** Sets (file) or removes (null) the logo. */
export function useHelpCenterLogo() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (file: File | null) => (file ? c.knowledge.uploadLogo(file) : c.knowledge.removeLogo()),
    onSettled: done,
  });
}

export function useCreateCategory() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { name: string; description: string }) => c.knowledge.createCategory(v.name, v.description),
    onSettled: done,
  });
}

export function useUpdateCategory() {
  const c = useContainer();
  const done = useDone();
  return useMutation({
    mutationFn: (v: { id: string; version: number; change: { name?: string; slug?: string; description?: string } }) =>
      c.knowledge.updateCategory(v.id, v.version, v.change),
    onSettled: done,
  });
}

export function useRemoveCategory() {
  const c = useContainer();
  const done = useDone();
  return useMutation({ mutationFn: (id: string) => c.knowledge.removeCategory(id), onSettled: done });
}

export function useOrderCategories() {
  const c = useContainer();
  const done = useDone();
  return useMutation({ mutationFn: (ids: string[]) => c.knowledge.orderCategories(ids), onSettled: done });
}
