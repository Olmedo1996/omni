import { useQuery } from '@tanstack/react-query';
import { useMemo } from 'react';

import { useCurrentUser } from '@/modules/identity';
import { INBOXES_KEY } from '@/modules/inboxes';
import { useCompanyMembers } from '@/modules/tenancy';
import { useContainer } from '@/shared/di/container-context';

import type { Mentionable } from '../../domain/mentions';

/**
 * Who a note in this inbox can mention (spec 0030 §4): its members and the company's admins, who
 * see every inbox; never oneself. Undefined until both lists load.
 */
export function useMentionables(inboxId: string): Mentionable[] | undefined {
  const c = useContainer();
  const members = useQuery({
    queryKey: [...INBOXES_KEY, 'members', inboxId],
    queryFn: () => c.inboxes.listMembers(inboxId),
  }).data;
  const company = useCompanyMembers().data;
  const me = useCurrentUser().data?.id;
  return useMemo(() => {
    if (!members || !company) return undefined;
    const out = new Map<string, Mentionable>();
    for (const m of members) out.set(m.userId, { userId: m.userId, displayName: m.displayName });
    for (const m of company)
      if (m.role === 'admin') out.set(m.userId, { userId: m.userId, displayName: m.displayName });
    if (me) out.delete(me);
    return [...out.values()].sort((a, b) => a.displayName.localeCompare(b.displayName));
  }, [members, company, me]);
}

/** The names of the company's people by id, to show the mentions of a note. */
export function usePeopleNames(): ReadonlyMap<string, string> {
  const company = useCompanyMembers().data;
  return useMemo(() => new Map((company ?? []).map((m) => [m.userId, m.displayName])), [company]);
}
