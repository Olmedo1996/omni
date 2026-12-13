import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '@omni/ui/components/sidebar';
import { Link } from '@tanstack/react-router';
import { UsersRoundIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { ownTeams } from '../../domain/team';
import { useTeams } from '../hooks/queries';

const ACTIVE =
  'aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-medium aria-[current=page]:text-sidebar-accent-foreground';

/**
 * The Teams section of the menu (spec 0019 §8, libredesk style): "My teams" and each team of the
 * person. Every entry is the inbox with `?team=` in the address. Nothing when they have no team.
 */
export function TeamsNavSlot() {
  const { t } = useTranslation();
  const mine = ownTeams(useTeams().data ?? []);
  if (mine.length === 0) return null;
  const entries = [
    { team: 'mine', label: t('teams.nav.mine') },
    ...mine.map((team) => ({ team: team.id, label: team.name })),
  ];
  return (
    <SidebarGroup>
      <SidebarGroupLabel>{t('teams.nav.title')}</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          {entries.map((e) => (
            <SidebarMenuItem key={e.team}>
              <SidebarMenuButton asChild tooltip={e.label} className={ACTIVE}>
                <Link to="/" search={{ team: e.team }} activeOptions={{ exact: true, includeSearch: true }}>
                  <UsersRoundIcon aria-hidden="true" />
                  <span>{e.label}</span>
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
          ))}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}
