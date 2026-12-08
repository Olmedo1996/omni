import { QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router';
import { render } from '@testing-library/react';
import { onTestFinished } from 'vitest';

import { connectLocale } from '@/app/connect-locale';
import { createQueryClient } from '@/app/query-client';
import { createAppRouter } from '@/app/router';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';
import { watchTheme } from '@/shared/preferences/theme';

/**
 * Renders the whole app (router, guard, container with HTTP adapters) at `path`. The network is
 * whatever MSW handlers the test installs. Returns the router to inspect the location.
 */
export function renderApp(path: string) {
  const container = createContainer();
  const queryClient = createQueryClient({
    onUnauthenticated: () => {
      queryClient.clear();
      void router.navigate({ to: '/login', search: { expired: 1 } });
    },
    onNoActiveTenant: () => {
      queryClient.clear();
      void router.navigate({ to: '/' });
    },
  });
  queryClient.setDefaultOptions({ queries: { ...queryClient.getDefaultOptions().queries, gcTime: 0 } });
  onTestFinished(connectLocale(queryClient));
  onTestFinished(watchTheme());
  const router = createAppRouter({ container, queryClient }, createMemoryHistory({ initialEntries: [path] }));
  render(
    <ContainerProvider container={container}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ContainerProvider>,
  );
  return { router, queryClient };
}
