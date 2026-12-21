import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { AttributeChanges, AttributeModel, NewAttribute, ValuesChange } from '../../domain/attribute';
import type { Filter, ListType } from '../../domain/filter';
import { ATTRIBUTES_KEY, VIEWS_KEY } from './keys';

export function useSaveDefinition() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; version: number; changes: AttributeChanges } | { create: NewAttribute }) =>
      'create' in v
        ? c.attributes.createDefinition(v.create)
        : c.attributes.updateDefinition(v.id, v.version, v.changes),
    onSettled: () => qc.invalidateQueries({ queryKey: ATTRIBUTES_KEY }),
  });
}

export function useDeleteDefinition() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.attributes.deleteDefinition(id),
    onSettled: () => qc.invalidateQueries({ queryKey: ATTRIBUTES_KEY }),
  });
}

/** Saves values of a contact or a conversation; the host refetches what shows them. */
export function useSetValues(model: AttributeModel, id: string, onSaved?: () => void) {
  const c = useContainer();
  return useMutation({
    mutationFn: (change: ValuesChange) => c.attributes.setValues(model, id, change),
    onSuccess: () => onSaved?.(),
  });
}

export function useCreateView() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { type: ListType; name: string; filter: Filter; shared: boolean }) =>
      c.attributes.createView(v.type, v.name, v.filter, v.shared),
    onSettled: () => qc.invalidateQueries({ queryKey: VIEWS_KEY }),
  });
}

export function useUpdateView() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; name?: string; filter?: Filter }) =>
      c.attributes.updateView(v.id, { name: v.name, filter: v.filter }),
    onSettled: () => qc.invalidateQueries({ queryKey: VIEWS_KEY }),
  });
}

export function useDeleteView() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.attributes.deleteView(id),
    onSettled: () => qc.invalidateQueries({ queryKey: VIEWS_KEY }),
  });
}
