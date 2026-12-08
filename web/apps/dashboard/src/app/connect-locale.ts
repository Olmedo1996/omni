// With a session the account's language rules; without one, the device's (spec 0006 §5.1).
import { hashKey, type QueryClient } from '@tanstack/react-query';

import { CURRENT_USER_QUERY_KEY, LOCALE_MUTATION_KEY, type User } from '@/modules/identity';
import i18n, { setLocale } from '@/shared/i18n';
import { storedLocale } from '@/shared/preferences/locale';
import { onPreferenceChange } from '@/shared/preferences/storage';

/** Returns how to disconnect. */
export function connectLocale(queryClient: QueryClient): () => void {
  const userHash = hashKey(CURRENT_USER_QUERY_KEY);
  const unsubscribe = queryClient.getQueryCache().subscribe((event) => {
    // Only when the account arrives from the server (or a save): applying it on any cache event
    // would let a tab with old data overwrite the language another tab just chose.
    if (event.type !== 'updated' || event.action.type !== 'success' || event.query.queryHash !== userHash) return;
    const user = event.query.state.data as User | null;
    // While a change is being saved, what the person chose wins over what the server still says.
    if (user && !queryClient.isMutating({ mutationKey: LOCALE_MUTATION_KEY })) void setLocale(user.locale);
  });
  // Another tab: it only matters without a session. Not setLocale: the device already has it.
  const stopStorage = onPreferenceChange('omni.locale', () => {
    const stored = storedLocale();
    if (stored && !queryClient.getQueryData(CURRENT_USER_QUERY_KEY)) void i18n.changeLanguage(stored);
  });
  return () => {
    unsubscribe();
    stopStorage();
  };
}
