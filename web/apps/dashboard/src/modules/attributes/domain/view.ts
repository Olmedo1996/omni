// Saved views (spec 0038): a named filter of the inbox or of the contacts list, personal or
// shared with the whole company.

import type { Filter, ListType } from './filter';

export interface SavedView {
  id: string;
  type: ListType;
  name: string;
  filter: Filter;
  shared: boolean;
}

export const VIEW_NAME_MAX = 60;

/** Personal views first, then the company's, each by name. */
export function groupViews(views: readonly SavedView[]): { mine: SavedView[]; shared: SavedView[] } {
  const byName = (a: SavedView, b: SavedView) => a.name.localeCompare(b.name);
  return {
    mine: views.filter((v) => !v.shared).sort(byName),
    shared: views.filter((v) => v.shared).sort(byName),
  };
}
