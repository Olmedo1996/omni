import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ContactSettings } from '../../domain/duplicate';
import { CONTACTS_KEY } from './queries';

// Possible duplicates and the contact settings (spec 0065). Only lazy pages import this file.

/** Pages of the open pairs of the company, newest first. */
export function useDuplicates(enabled = true) {
  const c = useContainer();
  return useInfiniteQuery({
    enabled,
    queryKey: [...CONTACTS_KEY, 'duplicates'],
    queryFn: ({ pageParam }) => c.contacts.listDuplicates(pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  });
}

/** The open pairs of one contact, for the notice of its page. */
export function useContactDuplicates(id: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONTACTS_KEY, 'duplicates', 'of', id],
    queryFn: () => c.contacts.contactDuplicates(id),
    enabled,
  });
}

export function useDismissDuplicate() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (duplicateId: string) => c.contacts.dismissDuplicate(duplicateId),
    onSettled: () => void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'duplicates'] }),
  });
}

export function useContactSettings(enabled: boolean) {
  const c = useContainer();
  return useQuery({ queryKey: [...CONTACTS_KEY, 'settings'], queryFn: () => c.contacts.getSettings(), enabled });
}

export function useSaveContactSettings() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (s: ContactSettings) => c.contacts.saveSettings(s),
    onSuccess: (saved) => queryClient.setQueryData([...CONTACTS_KEY, 'settings'], saved),
    onError: () => void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'settings'] }),
  });
}
