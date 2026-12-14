import { useTranslation } from 'react-i18next';

/**
 * Names of a channel and of its fields. They live in the translations under
 * `inboxes.providers.<key>`; a channel without them shows its raw key, so a provider added
 * by the backend never breaks the screen (the i18n test keeps the known ones complete).
 */
export function useProviderText() {
  const { t, i18n } = useTranslation();
  const tr = t as unknown as (key: string) => string;
  const text = (key: string, fallback: string) => (i18n.exists(key) ? tr(key) : fallback);
  return {
    name: (provider: string) => text(`inboxes.providers.${provider}.name`, provider),
    field: (provider: string, field: string) => text(`inboxes.providers.${provider}.fields.${field}`, field),
    /** Where to find the value of a field, when the translations say; undefined otherwise. */
    hint: (provider: string, field: string) => {
      const key = `inboxes.providers.${provider}.hints.${field}`;
      return i18n.exists(key) ? tr(key) : undefined;
    },
  };
}
