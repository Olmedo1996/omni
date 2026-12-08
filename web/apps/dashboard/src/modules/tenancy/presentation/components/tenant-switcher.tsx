import { Avatar, AvatarFallback } from '@omni/ui/components/avatar';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { SidebarError, SidebarMenu, SidebarMenuButton, SidebarMenuItem } from '@omni/ui/components/sidebar';
import { ChevronsUpDownIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { TenantSummary } from '../../domain/tenant';

export interface TenantSwitcherProps {
  activeId: string | undefined;
  tenants: TenantSummary[];
  pending: boolean;
  error?: Message;
  onSwitch: (id: string) => void;
}

/** The active company with the role; a menu only when there are others (spec 0006 §9). */
export function TenantSwitcher({ activeId, tenants, pending, error, onSwitch }: TenantSwitcherProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const active = tenants.find((company) => company.id === activeId);
  if (!active) return null;

  const current = (
    <>
      <Avatar aria-hidden="true">
        <AvatarFallback>{active.name.slice(0, 1).toUpperCase()}</AvatarFallback>
      </Avatar>
      <span className="grid min-w-0 flex-1">
        <span className="sr-only">{t('tenancy.switcher.label')}</span>
        <span className="truncate font-medium">{active.name}</span>
        <span className="truncate text-xs text-muted-foreground">{t(`tenancy.roles.${active.role}`)}</span>
      </span>
    </>
  );

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        {tenants.length === 1 ? (
          <div
            title={`${active.name} · ${t(`tenancy.roles.${active.role}`)}`}
            className="flex items-center gap-2 overflow-hidden p-2 group-data-[collapsible=icon]:p-0"
          >
            {current}
          </div>
        ) : (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <SidebarMenuButton size="lg" tooltip={active.name} disabled={pending} aria-busy={pending || undefined}>
                {current}
                <ChevronsUpDownIcon aria-hidden="true" />
              </SidebarMenuButton>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="min-w-56">
              <DropdownMenuRadioGroup
                value={active.id}
                onValueChange={onSwitch}
                aria-label={t('tenancy.switcher.label')}
              >
                {tenants.map((company) => (
                  <DropdownMenuRadioItem key={company.id} value={company.id}>
                    {company.name} · {t(`tenancy.roles.${company.role}`)}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
        {error ? <SidebarError>{translate(error)}</SidebarError> : null}
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
