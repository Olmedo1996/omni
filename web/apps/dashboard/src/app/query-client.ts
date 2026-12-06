import { QueryClient } from '@tanstack/react-query';

// The generated fetch client resolves HTTP errors (401, 503) as data with their status,
// so `retry` only applies to network failures.
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: 1,
        gcTime: 5 * 60 * 1000,
        refetchOnWindowFocus: false,
      },
    },
  });
}
