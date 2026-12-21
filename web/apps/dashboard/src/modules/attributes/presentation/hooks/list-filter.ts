import { useMemo } from 'react';

import { decodeFilter, encodeFilter, type Filter, fieldsOf, type ListType, prune } from '../../domain/filter';
import { useDefinitions } from './queries';

export interface ListFilterState {
  /** The filter to show and edit, without conditions on attributes that no longer exist. */
  filter: Filter | null;
  /** What the list sends to the server; undefined without a filter. */
  param: string | undefined;
  /** How many conditions were dropped because their attribute is gone (spec 0038 §4). */
  dropped: number;
  /** False while the attributes a condition names are still loading: the list waits. */
  ready: boolean;
}

/** Reads the `filter` of the address of a list and leaves out conditions on deleted attributes. */
export function useListFilter(type: ListType, raw: string | undefined): ListFilterState {
  const decoded = useMemo(() => decodeFilter(raw), [raw]);
  const needs = decoded?.conditions.some((c) => c.field.includes('attr.')) ?? false;
  const own = useDefinitions(type, needs);
  const contact = useDefinitions('contact', needs && type === 'conversation');
  return useMemo(() => {
    if (!decoded) return { filter: null, param: undefined, dropped: 0, ready: true };
    if (!needs) return { filter: decoded, param: encodeFilter(decoded), dropped: 0, ready: true };
    const loaded = own.isSuccess && (type === 'contact' || contact.isSuccess);
    if (!loaded) {
      // Without the definitions the filter goes as it is; the server says what is wrong.
      const failed = own.isError || contact.isError;
      return { filter: decoded, param: encodeFilter(decoded), dropped: 0, ready: failed };
    }
    const { filter, dropped } = prune(decoded, fieldsOf(type, own.data ?? [], contact.data ?? []));
    return {
      filter: filter.conditions.length > 0 ? filter : null,
      param: encodeFilter(filter),
      dropped,
      ready: true,
    };
  }, [decoded, needs, own.isSuccess, own.isError, own.data, contact.isSuccess, contact.isError, contact.data, type]);
}
