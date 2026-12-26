// The shell of the pages with menu (spec 0006 §9): it composes what the modules export.
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from '@omni/ui/components/sidebar';
import { TooltipProvider } from '@omni/ui/components/tooltip';
import { Link, Outlet, useRouter } from '@tanstack/react-router';
import {
  AlarmClockIcon,
  BarChart3Icon,
  BellIcon,
  BookOpenIcon,
  Building2Icon,
  CableIcon,
  ContactIcon,
  GaugeIcon,
  HouseIcon,
  InboxIcon,
  KeyRoundIcon,
  type LucideIcon,
  MessageSquareTextIcon,
  PlugIcon,
  ScrollTextIcon,
  SearchIcon,
  ShieldCheckIcon,
  SparklesIcon,
  TagsIcon,
  TimerIcon,
  UserIcon,
  UsersIcon,
  UsersRoundIcon,
  WandSparklesIcon,
  WorkflowIcon,
} from 'lucide-react';
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';

import { ViewsNavSlot } from '@/modules/attributes';
import { UserMenuSlot } from '@/modules/identity';
import { NotificationBellSlot } from '@/modules/notifications';
import { TeamsNavSlot } from '@/modules/teams';
import { hasPermission, TenantSwitcherSlot, useActiveTenant } from '@/modules/tenancy';
import { useSidebarOpen } from '@/shared/preferences/sidebar';

import { InstallMenuEntry, UpdateNotice } from './pwa';

interface Entry {
  to:
    | '/'
    | '/welcome'
    | '/contacts'
    | '/reminders'
    | '/search'
    | '/reports'
    | '/reports/me'
    | '/settings/general'
    | '/settings/members'
    | '/settings/roles'
    | '/settings/inboxes'
    | '/settings/teams'
    | '/settings/replies'
    | '/settings/macros'
    | '/settings/automations'
    | '/settings/sla'
    | '/settings/attributes'
    | '/settings/ai'
    | '/settings/integrations'
    | '/settings/audit'
    | '/settings/knowledge'
    | '/settings/security/sign-in'
    | '/settings/notifications'
    | '/settings/profile';
  label: string;
  icon: LucideIcon;
}

function Entries({ entries }: { entries: Entry[] }) {
  return (
    <SidebarMenu>
      {entries.map(({ to, label, icon: Icon }) => (
        <SidebarMenuItem key={to}>
          <SidebarMenuButton
            asChild
            tooltip={label}
            className="aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-medium aria-[current=page]:text-sidebar-accent-foreground"
          >
            {/* The router marks the current one with aria-current. */}
            <Link to={to} activeOptions={{ exact: true }}>
              <Icon aria-hidden="true" />
              <span>{label}</span>
            </Link>
          </SidebarMenuButton>
        </SidebarMenuItem>
      ))}
    </SidebarMenu>
  );
}

function AppSidebar() {
  const { t } = useTranslation();
  // Without a company there is nothing of a company to go to, only the way back to /welcome.
  const company = useActiveTenant().data;
  const hasCompany = Boolean(company);
  const profile: Entry = { to: '/settings/profile', label: t('common.shell.profile'), icon: UserIcon };
  const settings: Entry[] = hasCompany
    ? [
        { to: '/settings/general', label: t('common.shell.company'), icon: Building2Icon },
        { to: '/settings/members', label: t('common.shell.members'), icon: UsersIcon },
        { to: '/settings/inboxes', label: t('common.shell.inboxes'), icon: PlugIcon },
        // Everyone has replies and macros: the shared ones, and their own (spec 0024 §3).
        { to: '/settings/replies', label: t('common.shell.replies'), icon: MessageSquareTextIcon },
        { to: '/settings/macros', label: t('common.shell.macros'), icon: WandSparklesIcon },
        // Everyone reads the knowledge base; admins and supervisors write it (spec 0041 §3).
        { to: '/settings/knowledge', label: t('common.shell.knowledge'), icon: BookOpenIcon },
        // Only admins manage teams (spec 0019 §8); the others meet them in the inbox.
        ...(company?.role === 'admin'
          ? [
              // Only admins make custom roles (spec 0056 §3).
              { to: '/settings/roles', label: t('common.shell.roles'), icon: ShieldCheckIcon } as Entry,
              { to: '/settings/teams', label: t('common.shell.teams'), icon: UsersRoundIcon } as Entry,
              // Only admins manage automation rules (spec 0031 §3).
              { to: '/settings/automations', label: t('common.shell.automations'), icon: WorkflowIcon } as Entry,
              // Only admins manage SLA policies (spec 0034 §3).
              { to: '/settings/sla', label: t('common.shell.sla'), icon: TimerIcon } as Entry,
              // Only admins define custom attributes (spec 0038 §3).
              { to: '/settings/attributes', label: t('common.shell.attributes'), icon: TagsIcon } as Entry,
              // Only admins connect AI providers and see what they cost (spec 0040 §3).
              { to: '/settings/ai', label: t('common.shell.ai'), icon: SparklesIcon } as Entry,
              // Only admins create API keys and webhooks (spec 0043 §3).
              { to: '/settings/integrations', label: t('common.shell.integrations'), icon: CableIcon } as Entry,
              // Only admins read the audit log (spec 0050 §3).
              { to: '/settings/audit', label: t('common.shell.audit'), icon: ScrollTextIcon } as Entry,
              // Only admins choose how people sign in (spec 0022 §8).
              { to: '/settings/security/sign-in', label: t('common.shell.signIn'), icon: KeyRoundIcon } as Entry,
            ]
          : []),
        { to: '/settings/notifications', label: t('common.shell.notifications'), icon: BellIcon },
        profile,
      ]
    : [profile];
  return (
    <Sidebar
      title={t('common.shell.menu')}
      description={t('common.shell.menuDescription')}
      closeLabel={t('common.shell.closeMenu')}
    >
      <SidebarHeader>
        <TenantSwitcherSlot />
      </SidebarHeader>
      <SidebarContent>
        <nav aria-label={t('common.shell.mainNav')}>
          {/* Undefined while we do not know yet. */}
          {company === undefined ? null : (
            <SidebarGroup>
              <SidebarGroupContent>
                <Entries
                  entries={[
                    hasCompany
                      ? { to: '/', label: t('common.shell.inbox'), icon: InboxIcon }
                      : { to: '/welcome', label: t('common.shell.home'), icon: HouseIcon },
                    ...(hasCompany
                      ? [
                          // Search of the company (spec 0032); `/` opens it from anywhere.
                          { to: '/search', label: t('common.shell.search'), icon: SearchIcon } as Entry,
                          { to: '/contacts', label: t('common.shell.contacts'), icon: ContactIcon } as Entry,
                          // The person's reminders (spec 0052).
                          { to: '/reminders', label: t('common.shell.reminders'), icon: AlarmClockIcon } as Entry,
                          // The company's reports are for admins and supervisors; everyone has
                          // their own numbers (spec 0033 §3).
                          ...(hasPermission(company, 'reports.read')
                            ? [{ to: '/reports', label: t('common.shell.reports'), icon: BarChart3Icon } as Entry]
                            : []),
                          { to: '/reports/me', label: t('common.shell.myMetrics'), icon: GaugeIcon } as Entry,
                        ]
                      : []),
                  ]}
                />
              </SidebarGroupContent>
            </SidebarGroup>
          )}
          {hasCompany ? <TeamsNavSlot /> : null}
          {/* The saved views of the inbox (spec 0038 §9). */}
          {hasCompany ? <ViewsNavSlot /> : null}
          <SidebarGroup>
            <SidebarGroupLabel>{t('common.shell.settings')}</SidebarGroupLabel>
            <SidebarGroupContent>
              <Entries entries={settings} />
            </SidebarGroupContent>
          </SidebarGroup>
        </nav>
      </SidebarContent>
      <SidebarFooter>
        {/* Side by side when open; stacked when the menu shows only icons, so both fit. */}
        <div className="flex items-center gap-1 group-data-[collapsible=icon]:flex-col-reverse">
          <div className="min-w-0 flex-1">
            <UserMenuSlot extra={<InstallMenuEntry />} />
          </div>
          {/* The notices are of a company (spec 0030 §3). */}
          {hasCompany ? <NotificationBellSlot /> : null}
        </div>
      </SidebarFooter>
    </Sidebar>
  );
}

/**
 * `/` outside a field opens the search (spec 0032 §9), or focuses its box when it is open. The
 * inbox's own keys (j, k, x, ?) are other keys, so nothing is taken from it.
 */
function SearchShortcut() {
  const router = useRouter();
  const company = useActiveTenant().data;
  useEffect(() => {
    if (!company) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
      const el = e.target instanceof HTMLElement ? e.target : null;
      if (el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))) return;
      if (document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"]')) return;
      e.preventDefault();
      const box = document.querySelector<HTMLInputElement>('input[type="search"]');
      if (box) box.focus();
      else void router.navigate({ to: '/search' });
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [company, router]);
  return null;
}

/** The drawer closes when the user goes somewhere. */
function CloseDrawerOnNavigation() {
  const router = useRouter();
  const { setOpenMobile } = useSidebar();
  useEffect(() => router.subscribe('onBeforeNavigate', () => setOpenMobile(false)), [router, setOpenMobile]);
  return null;
}

export function AppShell() {
  const { t } = useTranslation();
  const [open, setOpen] = useSidebarOpen();
  const content = useRef<HTMLElement>(null);
  return (
    <TooltipProvider>
      <SidebarProvider open={open} onOpenChange={setOpen}>
        {/* biome-ignore lint/a11y/useValidAnchor: a skip link is a link to a section of the page. */}
        <a
          href="#content"
          className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-primary-foreground"
          onClick={(event) => {
            // Focus the content without adding "#content" to the address.
            event.preventDefault();
            content.current?.focus();
          }}
        >
          {t('common.shell.skipToContent')}
        </a>
        <CloseDrawerOnNavigation />
        <SearchShortcut />
        <UpdateNotice />
        <AppSidebar />
        <SidebarInset>
          <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2">
            <SidebarTrigger label={t('common.shell.toggleMenu')} />
          </header>
          <main id="content" ref={content} tabIndex={-1} className="flex min-w-0 flex-1 flex-col">
            <Outlet />
          </main>
        </SidebarInset>
      </SidebarProvider>
    </TooltipProvider>
  );
}
