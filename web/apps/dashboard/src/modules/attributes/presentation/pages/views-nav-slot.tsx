import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '@omni/ui/components/sidebar';
import { Link } from '@tanstack/react-router';
import { ListFilterIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { encodeFilter } from '../../domain/filter';
import { groupViews, type SavedView } from '../../domain/view';
import { useViews } from '../hooks/queries';
import { ViewMenu } from './view-menu';

loadLazyTexts();

const ACTIVE =
  'aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-medium aria-[current=page]:text-sidebar-accent-foreground';

/**
 * The views of the inbox in the menu (spec 0038 §9): «Views» (personal) and «Company views»
 * (shared). Each one is the inbox with its filter in the address. Nothing when there are none.
 */
export function ViewsNavSlot() {
  const { t } = useTranslation();
  const views = useViews('conversation').data ?? [];
  const { mine, shared } = groupViews(views);
  return (
    <>
      <Group label={t('attributes.views.nav')} views={mine} />
      <Group label={t('attributes.views.shared')} views={shared} />
    </>
  );
}

function Group({ label, views }: { label: string; views: SavedView[] }) {
  if (views.length === 0) return null;
  return (
    <SidebarGroup>
      <SidebarGroupLabel>{label}</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          {views.map((v) => (
            <SidebarMenuItem key={v.id} className="group/view relative">
              <SidebarMenuButton asChild tooltip={v.name} className={`${ACTIVE} pr-8`}>
                <Link
                  to="/"
                  search={{ view: v.id, filter: encodeFilter(v.filter) }}
                  activeOptions={{ exact: true, includeSearch: true }}
                >
                  <ListFilterIcon aria-hidden="true" />
                  <span>{v.name}</span>
                </Link>
              </SidebarMenuButton>
              <ViewMenu
                view={v}
                className="absolute top-1 right-1 opacity-0 group-hover/view:opacity-100 focus-visible:opacity-100 group-data-[collapsible=icon]:hidden"
              />
            </SidebarMenuItem>
          ))}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}
