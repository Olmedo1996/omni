import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { AttributeModel } from '../../domain/attribute';
import type { ListType } from '../../domain/filter';
import { ATTRIBUTES_KEY, VIEWS_KEY } from './keys';

/** The definitions of a model; the same list feeds the settings, the panels and the filter. */
export function useDefinitions(model: AttributeModel, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...ATTRIBUTES_KEY, 'list', model],
    queryFn: () => c.attributes.listDefinitions(model),
    staleTime: 60_000,
    enabled,
  });
}

/** How many records hold a value: asked when the delete confirmation opens. */
export function useUsage(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...ATTRIBUTES_KEY, 'usage', id],
    queryFn: () => c.attributes.usage(id ?? ''),
    enabled: id !== null,
    staleTime: 0,
  });
}

/** The views of a list the person sees: their own and the company's. */
export function useViews(type: ListType) {
  const c = useContainer();
  return useQuery({ queryKey: [...VIEWS_KEY, type], queryFn: () => c.attributes.listViews(type), staleTime: 60_000 });
}
