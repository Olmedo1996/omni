import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/inter/index.css';
import '@omni/ui/styles.css';
import '@/shared/i18n';
import { applyStoredAppearance } from '@/modules/tenancy';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';
import { watchTheme } from '@/shared/preferences/theme';
import { startPwa } from '@/shared/pwa/pwa';

import { connectLocale } from './app/connect-locale';
import { createQueryClient } from './app/query-client';
import { createAppRouter } from './app/router';

const container = createContainer();
// A 401 in the middle of use (spec 0003 §9): forget everything cached and ask to log in again.
const queryClient = createQueryClient({
  onUnauthenticated: () => {
    queryClient.clear();
    void router.navigate({ to: '/login', search: { expired: 1 } });
  },
  // The company was taken away (spec 0004 §9): forget its data; the guard of / chooses again.
  onNoActiveTenant: () => {
    queryClient.clear();
    void router.navigate({ to: '/' });
  },
  // Another tab switched the company (spec 0004 §4): this tab shows data of the old one, so it
  // starts again from / with nothing kept in memory.
  onActiveTenantChanged: () => window.location.assign('/'),
});
connectLocale(queryClient);
watchTheme();
// The company's look kept on this device, before the first paint (spec 0057 §9).
applyStoredAppearance();
startPwa();
const router = createAppRouter({ container, queryClient });

const root = document.getElementById('root');
if (!root) throw new Error('missing #root');

createRoot(root).render(
  <StrictMode>
    <ContainerProvider container={container}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ContainerProvider>
  </StrictMode>,
);
