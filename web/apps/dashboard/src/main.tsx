import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import { createQueryClient } from './app/query-client';
import { createAppRouter } from './app/router';

const container = createContainer();
const queryClient = createQueryClient();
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
