// The shell of the pages with menu (spec 0006 §9, rail and columns of spec 0057): it composes what
// the modules export.
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from '@omni/ui/components/sidebar';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@omni/ui/components/tooltip';
import { Link, Outlet, useRouter, useRouterState } from '@tanstack/react-router';
import {
  AlarmClockIcon,
  BarChart3Icon,
  BellIcon,
  BookOpenIcon,
  Building2Icon,
  CableIcon,
  ChevronDownIcon,
  ContactIcon,
  EyeOffIcon,
  GaugeIcon,
  HouseIcon,
  InboxIcon,
  KanbanIcon,
  KeyRoundIcon,
  ListChecksIcon,
  ListOrderedIcon,
  type LucideIcon,
  MailXIcon,
  MegaphoneIcon,
  MessageSquareTextIcon,
  PackageIcon,
  PaletteIcon,
  PhoneIcon,
  PlugIcon,
  ScrollTextIcon,
  SearchIcon,
  Settings2Icon,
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
import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { ViewsNavSlot } from '@/modules/attributes';
import { CallAvailabilityEntry, CallDockSlot } from '@/modules/calls';
import { UserMenuSlot } from '@/modules/identity';
import { NotificationBellSlot } from '@/modules/notifications';
import { TeamsNavSlot } from '@/modules/teams';
import {
  CompanyLogoSlot,
  CompanyThemeSlot,
  hasPermission,
  TenantSwitcherSlot,
  useActiveTenant,
} from '@/modules/tenancy';
import { useSidebarOpen } from '@/shared/preferences/sidebar';

import {
  type GroupKey,
  type NavCompany,
  type NavEntry,
  type NavKey,
  railEntries,
  type Section,
  sectionOf,
  settingsGroups,
} from './nav';
import { InstallMenuEntry, UpdateNotice } from './pwa';

const ICONS: Record<NavKey, LucideIcon> = {
  inbox: InboxIcon,
  home: HouseIcon,
  search: SearchIcon,
  contacts: ContactIcon,
  reminders: AlarmClockIcon,
  calls: PhoneIcon,
  reports: BarChart3Icon,
  myMetrics: GaugeIcon,
  campaigns: MegaphoneIcon,
  pipeline: KanbanIcon,
  pipelines: ListOrderedIcon,
  catalog: PackageIcon,
  consent: MailXIcon,
  settings: Settings2Icon,
  general: Building2Icon,
  firstSteps: ListChecksIcon,
  appearance: PaletteIcon,
  signIn: KeyRoundIcon,
  sensitiveData: EyeOffIcon,
  inboxes: PlugIcon,
  attributes: TagsIcon,
  sla: TimerIcon,
  automations: WorkflowIcon,
  replies: MessageSquareTextIcon,
  macros: WandSparklesIcon,
  members: UsersIcon,
  roles: ShieldCheckIcon,
  teams: UsersRoundIcon,
  audit: ScrollTextIcon,
  ai: SparklesIcon,
  knowledge: BookOpenIcon,
  integrations: CableIcon,
  profile: UserIcon,
  notifications: BellIcon,
};

const CURRENT =
  'aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-medium aria-[current=page]:text-sidebar-accent-foreground';

/** One icon of the rail, named by its tooltip and for screen readers (spec 0057 §9). */
function RailLink({ entry, active }: { entry: NavEntry; active: boolean }) {
  const { t } = useTranslation();
  const Icon = ICONS[entry.key];
  const label = t(`common.shell.${entry.key}`);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {/* The router marks the exact page with aria-current; the section is marked by data-active. */}
        <Link
          to={entry.to}
          activeOptions={{ exact: true }}
          data-active={active || undefined}
          className="flex size-9 items-center justify-center rounded-md text-sidebar-foreground/70 ring-sidebar-ring outline-hidden hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-2 data-active:bg-sidebar-accent data-active:text-sidebar-accent-foreground [&_svg]:size-[1.125rem]"
        >
          <Icon aria-hidden="true" />
          <span className="sr-only">{label}</span>
        </Link>
      </TooltipTrigger>
      <TooltipContent side="right">{label}</TooltipContent>
    </Tooltip>
  );
}

function Entries({ entries }: { entries: NavEntry[] }) {
  const { t } = useTranslation();
  return (
    <SidebarMenu>
      {entries.map((entry) => {
        const Icon = ICONS[entry.key];
        return (
          <SidebarMenuItem key={entry.to}>
            <SidebarMenuButton asChild className={CURRENT}>
              <Link to={entry.to} activeOptions={{ exact: true }}>
                <Icon aria-hidden="true" />
                <span>{t(`common.shell.${entry.key}`)}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        );
      })}
    </SidebarMenu>
  );
}

/** A group of the Settings column, folded with its heading; open until the person folds it. */
function Group({ name, entries }: { name: GroupKey; entries: NavEntry[] }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(true);
  const id = useId();
  return (
    <SidebarGroup className="py-1">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen((v) => !v)}
        className="flex h-7 items-center gap-1 rounded-md px-2 text-left text-xs font-medium text-sidebar-foreground/70 ring-sidebar-ring outline-hidden hover:text-sidebar-foreground focus-visible:ring-2"
      >
        <span className="flex-1">{t(`common.shell.groups.${name}`)}</span>
        <ChevronDownIcon aria-hidden="true" className={`size-3.5 transition-transform ${open ? '' : '-rotate-90'}`} />
      </button>
      <SidebarGroupContent id={id} hidden={!open}>
        <Entries entries={entries} />
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

/** The column beside the rail: the Settings groups there, the inbox's teams and views elsewhere. */
function SectionColumn({ section, company }: { section: Section; company: NavCompany | null }) {
  if (section === 'settings') {
    return (
      <>
        {settingsGroups(company).map((g) => (
          <Group key={g.key} name={g.key} entries={g.entries} />
        ))}
      </>
    );
  }
  if (!company) return null;
  return (
    <>
      <TeamsNavSlot />
      {/* The saved views of the inbox and of the contacts (spec 0038 §9). */}
      <ViewsNavSlot />
    </>
  );
}

function AppSidebar() {
  const { t } = useTranslation();
  // Without a company there is nothing of a company to go to, only the way back to /welcome.
  const tenant = useActiveTenant().data;
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const section = sectionOf(pathname);
  const company: NavCompany | null = tenant
    ? {
        isAdmin: tenant.role === 'admin',
        canReadReports: hasPermission(tenant, 'reports.read'),
        canReadCampaigns: hasPermission(tenant, 'campaigns.read'),
        canManageCampaigns: hasPermission(tenant, 'campaigns.manage'),
        // Every built-in role reads deals; a custom role says it in its permissions.
        canReadDeals: tenant.permissions ? hasPermission(tenant, 'deals.read') : true,
        canManageDeals: hasPermission(tenant, 'deals.manage'),
        canManageCatalog: hasPermission(tenant, 'catalog.manage'),
      }
    : null;
  return (
    <Sidebar
      title={t('common.shell.menu')}
      description={t('common.shell.menuDescription')}
      closeLabel={t('common.shell.closeMenu')}
    >
      <nav aria-label={t('common.shell.mainNav')} className="flex min-h-0 flex-1">
        {/* The rail of sections (spec 0057 §4): it stays when the column is folded. */}
        <div className="flex w-(--sidebar-width-icon) shrink-0 flex-col items-center gap-1 border-r border-sidebar-border py-2">
          {/* Undefined while we do not know yet. */}
          {tenant === undefined
            ? null
            : railEntries(company).map((entry) => (
                <RailLink key={entry.to} entry={entry} active={entry.section === section} />
              ))}
          <div className="flex-1" />
          {/* The rail always shows the icon form of the bell and the person's menu. */}
          <div data-slot="sidebar-footer" className="group flex flex-col items-center gap-1" data-collapsible="icon">
            {/* The notices are of a company (spec 0030 §3). */}
            {tenant ? <NotificationBellSlot /> : null}
            <UserMenuSlot
              extra={
                <>
                  {tenant ? <CallAvailabilityEntry /> : null}
                  <InstallMenuEntry />
                </>
              }
            />
          </div>
        </div>
        <div className="flex min-w-0 flex-1 flex-col group-data-[collapsible=icon]:hidden">
          <SidebarHeader>
            {/* The company's own logo, when it has one (spec 0057). */}
            <CompanyLogoSlot />
            <TenantSwitcherSlot />
          </SidebarHeader>
          <SidebarContent>
            {tenant === undefined ? null : <SectionColumn section={section} company={company} />}
          </SidebarContent>
        </div>
      </nav>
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

/** The call window (spec 0069): calls ring in a company, wherever the person is in it. */
function CallDockMount() {
  const tenant = useActiveTenant().data;
  return tenant ? <CallDockSlot /> : null;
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
        {/* The company's look (spec 0057). */}
        <CompanyThemeSlot />
        <UpdateNotice />
        <CallDockMount />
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
