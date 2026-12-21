// The query keys of the module, apart so the module index can export them without the hooks:
// realtime (attributes.changed, views.changed) marks them stale.
export const ATTRIBUTES_KEY = ['attributes'] as const;
export const VIEWS_KEY = ['views'] as const;
