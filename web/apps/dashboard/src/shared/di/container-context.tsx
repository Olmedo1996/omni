import { createContext, type ReactNode, useContext } from 'react';

import type { Container } from './container';

const ContainerContext = createContext<Container | null>(null);

export function ContainerProvider({ container, children }: { container: Container; children: ReactNode }) {
  return <ContainerContext.Provider value={container}>{children}</ContainerContext.Provider>;
}

/** The container of the app, so hooks reach use cases without importing adapters. */
export function useContainer(): Container {
  const container = useContext(ContainerContext);
  if (container === null) throw new Error('useContainer must be used inside <ContainerProvider>');
  return container;
}
