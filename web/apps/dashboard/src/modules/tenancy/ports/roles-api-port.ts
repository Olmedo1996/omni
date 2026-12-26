import type { CustomRole, CustomRoleInput, GrantablePermission, RoleChoice } from '../domain/custom-role';
import type { Member } from '../domain/member';

/** The company's custom roles and how members get one (spec 0056 §7). */
export interface RolesApiPort {
  /** The roles by name, and what a role may add, in the order to show it. */
  list(): Promise<{ items: CustomRole[]; grantable: GrantablePermission[] }>;
  create(input: CustomRoleInput): Promise<CustomRole>;
  update(id: string, input: CustomRoleInput, version: number): Promise<CustomRole>;
  /** Its members first go to moveTo. */
  remove(id: string, version: number, moveTo: RoleChoice): Promise<void>;
  /** Gives a member a fixed or a custom role. */
  setMemberRole(userId: string, choice: RoleChoice): Promise<Member>;
}
