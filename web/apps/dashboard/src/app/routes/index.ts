import { createIdentityRoutes } from '@/modules/identity';

import { rootRoute } from './root-route';

/** Composes the route trees each module exposes. No logic here. */
export const routeTree = rootRoute.addChildren([...createIdentityRoutes(rootRoute)]);
