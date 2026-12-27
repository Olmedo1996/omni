import type { Choices } from '@/modules/automations';
import { useInboxes } from '@/modules/inboxes';
import { useSlaPolicies } from '@/modules/sla';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';

/** The inboxes, people and teams blocks and conditions may name. */
export function useChoices(): Choices {
  const inboxes = (useInboxes(false).data ?? []).map((i) => ({ value: i.id, label: i.name }));
  const people = (useCompanyMembers().data ?? []).map((m) => ({ value: m.userId, label: m.displayName }));
  const teams = (useTeams().data ?? []).map((x) => ({ value: x.id, label: x.name }));
  const policies = (useSlaPolicies().data ?? []).map((p) => ({ value: p.id, label: p.name }));
  return { inboxes, people, teams, policies };
}
