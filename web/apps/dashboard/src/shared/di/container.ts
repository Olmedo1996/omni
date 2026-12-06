// Composition root (ADR-0036): here, and only here, adapters are instantiated and wired to the
// use cases. No DI library. Each module adds its factory when it needs one. This file is the
// only place outside a module allowed to import the module's adapters and use cases.

import { HttpIdentityApiAdapter } from '@/modules/identity/adapters/http-identity-api-adapter';
import { createGetCurrentUser, type GetCurrentUser } from '@/modules/identity/application/use-cases/get-current-user';
import type { IdentityApiPort } from '@/modules/identity/ports/identity-api-port';

export interface Container {
  identity: {
    getCurrentUser: GetCurrentUser;
  };
}

/** Ports the container needs. Tests pass fakes for some of them; the rest use the HTTP adapters. */
export interface ContainerPorts {
  identityApi: IdentityApiPort;
}

export function createContainer(overrides: Partial<ContainerPorts> = {}): Container {
  const ports: ContainerPorts = {
    identityApi: overrides.identityApi ?? new HttpIdentityApiAdapter(),
  };
  return {
    identity: {
      getCurrentUser: createGetCurrentUser(ports.identityApi),
    },
  };
}
