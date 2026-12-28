import { type QueryClient, useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Contact, ContactFields } from '../../domain/contact';
import type { MergeInput } from '../../domain/merge';
import { CONTACTS_KEY } from './queries';

/** What changes a contact also changes the lists and its history. */
function refresh(queryClient: QueryClient, id?: string) {
  void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'list'] });
  if (id) void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'history', id] });
}

export function useCreateContact() {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (fields: Partial<ContactFields>) => c.contacts.create(fields),
    onSuccess: (saved) => {
      queryClient.setQueryData([...CONTACTS_KEY, 'detail', saved.id], saved);
      refresh(queryClient);
    },
  });
}

export function useUpdateContact(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ fields, version }: { fields: Partial<ContactFields>; version: number }) =>
      c.contacts.update(id, fields, version),
    onSuccess: (saved) => {
      queryClient.setQueryData([...CONTACTS_KEY, 'detail', id], saved);
      refresh(queryClient, id);
    },
  });
}

/** Block, unblock and restore answer with the contact; delete and erase refresh what is on screen. */
export function useContactAction(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  const keep = (saved: Contact) => {
    queryClient.setQueryData([...CONTACTS_KEY, 'detail', id], saved);
    refresh(queryClient, id);
  };
  const settled = () => {
    void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', id] });
    void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'notes', id] });
    refresh(queryClient, id);
  };
  return {
    block: useMutation({ mutationFn: (reason: string) => c.contacts.block(id, reason), onSuccess: keep }),
    unblock: useMutation({ mutationFn: () => c.contacts.unblock(id), onSuccess: keep }),
    restore: useMutation({ mutationFn: () => c.contacts.restore(id), onSuccess: keep }),
    remove: useMutation({ mutationFn: () => c.contacts.delete(id), onSettled: settled }),
    erase: useMutation({ mutationFn: () => c.contacts.erase(id), onSettled: settled }),
  };
}

export function useNoteActions(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  const settled = () => {
    void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'notes', id] });
  };
  return {
    add: useMutation({ mutationFn: (body: string) => c.contacts.addNote(id, body), onSuccess: settled }),
    edit: useMutation({
      mutationFn: ({ noteId, body }: { noteId: string; body: string }) => c.contacts.editNote(id, noteId, body),
      onSuccess: settled,
    }),
    remove: useMutation({ mutationFn: (noteId: string) => c.contacts.deleteNote(id, noteId), onSettled: settled }),
  };
}

/** Adding, editing and deleting what the AI remembers of a contact (spec 0064). */
export function useMemoryActions(id: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  const settled = () => {
    void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'memories', id] });
  };
  return {
    add: useMutation({ mutationFn: (text: string) => c.contacts.addMemory(id, text.trim()), onSuccess: settled }),
    edit: useMutation({
      mutationFn: ({ memoryId, text, version }: { memoryId: string; text: string; version: number }) =>
        c.contacts.editMemory(id, memoryId, text.trim(), version),
      onSettled: settled,
    }),
    remove: useMutation({
      mutationFn: (memoryId: string) => c.contacts.deleteMemory(id, memoryId),
      onSettled: settled,
    }),
  };
}

/** Merge and undo change both contacts: everything of the two is read again (spec 0037). */
export function useMergeActions() {
  const c = useContainer();
  const queryClient = useQueryClient();
  const all = () => void queryClient.invalidateQueries({ queryKey: CONTACTS_KEY });
  return {
    merge: useMutation({
      mutationFn: ({ keptId, input }: { keptId: string; input: MergeInput }) => c.contacts.merge(keptId, input),
      onSettled: all,
    }),
    undo: useMutation({
      mutationFn: ({ keptId, mergeId }: { keptId: string; mergeId: string }) => c.contacts.undoMerge(keptId, mergeId),
      onSettled: all,
    }),
  };
}
