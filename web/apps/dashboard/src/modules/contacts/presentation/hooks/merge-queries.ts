import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import { CONTACTS_KEY } from './queries';

// Apart from queries.ts, which the app loads at start (useContact): these load with the contact page.

/** Both contacts before a merge (spec 0037); off until the other one is chosen. */
export function useMergePreview(keptId: string, otherId: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONTACTS_KEY, 'merge-preview', keptId, otherId],
    queryFn: () => c.contacts.previewMerge(keptId, otherId ?? ''),
    enabled: otherId !== null,
    retry: false,
  });
}

/** The merges into a contact that can still be undone. */
export function useMerges(id: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({ queryKey: [...CONTACTS_KEY, 'merges', id], queryFn: () => c.contacts.listMerges(id), enabled });
}
