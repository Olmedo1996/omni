import { hasPermission, useActiveTenant } from '@/modules/tenancy';

import { can, type Permission } from '../../domain/contact';

/**
 * What the person may do with contacts (spec 0007 §7, spec 0056): the permissions of their
 * company, custom role included, when the API sent them; else the fixed role's.
 */
export function useContactPermissions(): (p: Permission) => boolean {
  const tenant = useActiveTenant().data;
  return (p) => (tenant?.permissions ? hasPermission(tenant, `contacts.${p}`) : can(tenant?.role, p));
}
