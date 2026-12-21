import { useNavigate } from '@tanstack/react-router';
import { useMemo } from 'react';

import { type Choices, type ListAddress, ListFilterBar } from '@/modules/attributes';
import { useInboxes } from '@/modules/inboxes';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';

import type { InboxSearch } from '../../domain/conversation';
import { useTagSuggestions } from '../hooks/queries';

/**
 * «Filter» and «Save view» of the inbox (spec 0038 §4): the filter lives in the address, so a copied
 * link opens the same list; changing it keeps the team view and the open conversation.
 */
export function AdvancedFilter({ search, conversationId }: { search: InboxSearch; conversationId: string | null }) {
  const navigate = useNavigate();
  const inboxes = useInboxes(false).data;
  const members = useCompanyMembers().data;
  const teams = useTeams().data;
  const tags = useTagSuggestions().data;
  const choices = useMemo<Choices>(
    () => ({
      inbox: (inboxes ?? []).map((i) => ({ value: i.id, label: i.name })),
      person: (members ?? []).map((m) => ({ value: m.userId, label: m.displayName || m.email })),
      team: (teams ?? []).map((x) => ({ value: x.id, label: x.name })),
      tag: (tags ?? []).map((x) => ({ value: x.tag, label: x.tag })),
    }),
    [inboxes, members, teams, tags],
  );
  const go = ({ filter, view }: ListAddress) => {
    const next: InboxSearch = { team: search.team, filter, view };
    if (conversationId) void navigate({ to: '/c/$conversationId', params: { conversationId }, search: next });
    else void navigate({ to: '/', search: next });
  };
  return (
    <div className="border-b px-3 py-2">
      <ListFilterBar
        type="conversation"
        address={{ filter: search.filter, view: search.view }}
        choices={choices}
        onChange={go}
      />
    </div>
  );
}
