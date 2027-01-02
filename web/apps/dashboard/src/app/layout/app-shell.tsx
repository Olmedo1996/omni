// The shell of the pages with menu (spec 0006 §9, rail and columns of spec 0057): it composes what
// the modules export.
import {
  Sidebar,
  SidebarContent,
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
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@omni/ui/components/tooltip';
import { Link, Outlet, useRouter, useRouterState } from '@tanstack/react-router';
import {
  AlarmClockIcon,
  BarChart3Icon,
  BellIcon,
  BookOpenIcon,
  BotIcon,
  Building2Icon,
  CableIcon,
  ContactIcon,
  EyeOffIcon,
  GaugeIcon,
  HeartPulseIcon,
  HouseIcon,
  InboxIcon,
  KanbanIcon,
  KeyRoundIcon,
  ListChecksIcon,
  ListOrderedIcon,
  type LucideIcon,
  MailXIcon,
  MegaphoneIcon,
  MenuIcon,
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
  StarIcon,
  TagsIcon,
  TimerIcon,
  UserIcon,
  UsersIcon,
  UsersRoundIcon,
  WandSparklesIcon,
  WorkflowIcon,
  ZapIcon,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { ViewsNavSlot } from '@/modules/attributes';
import { CallAvailabilityEntry, CallDockSlot } from '@/modules/calls';
import { UserMenuSlot } from '@/modules/identity';
import { NotificationBellSlot } from '@/modules/notifications';
import { CommandPaletteSlot, type PalettePage } from '@/modules/search';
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
  BOTTOM_BAR,
  type GroupKey,
  type NavCompany,
  type NavEntry,
  type NavKey,
  type SectionEntry,
  sectionOf,
  sections,
} from './nav';
import { InstallMenuEntry, UpdateNotice } from './pwa';

const ICONS: Record<NavKey, LucideIcon> = {
  inbox: InboxIcon,
  home: HouseIcon,
  search: SearchIcon,
  contacts: ContactIcon,
  allContacts: UsersIcon,
  reminders: AlarmClockIcon,
  calls: PhoneIcon,
  sales: KanbanIcon,
  automation: WorkflowIcon,
  reports: BarChart3Icon,
  reportSummary: BarChart3Icon,
  myMetrics: GaugeIcon,
  reportAgents: UsersIcon,
  reportTeams: UsersRoundIcon,
  reportInboxes: InboxIcon,
  reportSla: TimerIcon,
  reportCsat: StarIcon,
  reportAssistant: BotIcon,
  reportTone: HeartPulseIcon,
  campaigns: MegaphoneIcon,
  pipeline: KanbanIcon,
  pipelineReport: BarChart3Icon,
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
  automations: ZapIcon,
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

const RAIL_ITEM =
  'flex size-9 items-center justify-center rounded-lg text-muted-foreground ring-sidebar-ring outline-hidden hover:bg-border hover:text-foreground focus-visible:ring-2 data-active:bg-primary-soft data-active:text-primary-soft-foreground [&_svg]:size-[1.125rem]';

/** One icon of the rail, named by its tooltip and for screen readers (spec 0087). */
function RailLink({ entry, active }: { entry: SectionEntry; active: boolean }) {
  const { t } = useTranslation();
  const Icon = ICONS[entry.key];
  const label = t(`common.shell.${entry.key}`);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {/* The router marks the exact page with aria-current; the section is marked by data-active. */}
        <Link to={entry.to} activeOptions={{ exact: true }} data-active={active || undefined} className={RAIL_ITEM}>
          <Icon aria-hidden="true" />
          <span className="sr-only">{label}</span>
        </Link>
      </TooltipTrigger>
      <TooltipContent side="right">{label}</TooltipContent>
    </Tooltip>
  );
}

/** The entry that opens the menu's search box (Ctrl K). */
function RailSearch({ onOpen }: { onOpen: () => void }) {
  const { t } = useTranslation();
  const label = t('common.shell.searchAll');
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button type="button" onClick={onOpen} aria-keyshortcuts="Control+K" className={RAIL_ITEM}>
          <SearchIcon aria-hidden="true" />
          <span className="sr-only">{label}</span>
        </button>
      </TooltipTrigger>
      <TooltipContent side="right">
        {label} <kbd className="ml-1 rounded border px-1 text-xs">{t('common.shell.searchHint')}</kbd>
      </TooltipContent>
    </Tooltip>
  );
}

const CURRENT = 'data-active:bg-primary-soft data-active:font-medium data-active:text-primary-soft-foreground';

/** Whether an entry is the page shown: the reports tabs also look at `?tab=`. */
function isCurrent(entry: NavEntry, pathname: string, tab: string | undefined): boolean {
  if (pathname !== entry.to) return false;
  if (entry.to !== '/reports') return true;
  return (entry.tab ?? undefined) === (tab || undefined);
}

function Entries({ entries }: { entries: NavEntry[] }) {
  const { t } = useTranslation();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const tab = useRouterState({ select: (s) => (s.location.search as { tab?: string }).tab });
  return (
    <SidebarMenu>
      {entries.map((entry) => {
        const Icon = ICONS[entry.key];
        const current = isCurrent(entry, pathname, tab);
        return (
          <SidebarMenuItem key={`${entry.to}-${entry.tab ?? ''}`}>
            <SidebarMenuButton asChild className={CURRENT} data-active={current || undefined}>
              {entry.tab ? (
                <Link to="/reports" search={{ tab: entry.tab }} aria-current={current ? 'page' : undefined}>
                  <Icon aria-hidden="true" />
                  <span>{t(`common.shell.${entry.key}`)}</span>
                </Link>
              ) : (
                <Link to={entry.to} activeOptions={{ exact: true }}>
                  <Icon aria-hidden="true" />
                  <span>{t(`common.shell.${entry.key}`)}</span>
                </Link>
              )}
            </SidebarMenuButton>
          </SidebarMenuItem>
        );
      })}
    </SidebarMenu>
  );
}

/** A group of the section panel with its heading, as in the design. */
function Group({ name, entries }: { name: GroupKey; entries: NavEntry[] }) {
  const { t } = useTranslation();
  return (
    <SidebarGroup className="py-1">
      {name === 'none' ? null : <SidebarGroupLabel>{t(`common.shell.groups.${name}`)}</SidebarGroupLabel>}
      <SidebarGroupContent>
        <Entries entries={entries} />
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

/** The panel beside the rail: the pages of the section, and the inbox's teams and views. */
function SectionPanel({ entry, title = true }: { entry: SectionEntry | undefined; title?: boolean }) {
  const { t } = useTranslation();
  if (!entry) return null;
  return (
    <>
      {/* Not a heading: the page below has its own, often with the same name. */}
      {title ? <div className="px-4 pt-1 pb-1 text-section font-semibold">{t(`common.shell.${entry.key}`)}</div> : null}
      {entry.section === 'contacts' ? <Group name="none" entries={[{ to: '/contacts', key: 'allContacts' }]} /> : null}
      {entry.section === 'inbox' ? (
        <>
          <TeamsNavSlot />
          {/* The saved views of the inbox (spec 0038 §9). */}
          <ViewsNavSlot />
        </>
      ) : null}
      {entry.groups.map((g) => (
        <Group key={g.key} name={g.key} entries={g.entries} />
      ))}
    </>
  );
}

function useCompany(): { tenant: ReturnType<typeof useActiveTenant>['data']; company: NavCompany | null } {
  const tenant = useActiveTenant().data;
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
  return { tenant, company };
}

function AppSidebar({ onSearch }: { onSearch: () => void }) {
  const { t } = useTranslation();
  // Without a company there is nothing of a company to go to, only the way back to /welcome.
  const { tenant, company } = useCompany();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const section = sectionOf(pathname);
  const all = tenant === undefined ? [] : sections(company);
  const current = all.find((e) => e.section === section);
  const { isMobile, setOpenMobile } = useSidebar();
  const footer = (
    <>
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
    </>
  );
  if (isMobile) {
    // The phone's menu (spec 0087, «Más»): one column with the labels and the pages of the
    // section under it, as the design's full menu.
    return (
      <Sidebar
        title={t('common.shell.menu')}
        description={t('common.shell.menuDescription')}
        closeLabel={t('common.shell.closeMenu')}
      >
        <nav aria-label={t('common.shell.mainNav')} className="flex min-h-0 flex-1 flex-col">
          <SidebarHeader>
            <CompanyLogoSlot />
            <TenantSwitcherSlot />
          </SidebarHeader>
          <SidebarContent>
            <SidebarGroup>
              <SidebarMenu>
                {tenant ? (
                  <SidebarMenuItem>
                    <SidebarMenuButton
                      onClick={() => {
                        setOpenMobile(false);
                        onSearch();
                      }}
                    >
                      <SearchIcon aria-hidden="true" />
                      <span>{t('common.shell.searchAll')}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ) : null}
                {all.map((entry) => {
                  const Icon = ICONS[entry.key];
                  const here = entry.section === section;
                  return (
                    <SidebarMenuItem key={entry.key}>
                      <SidebarMenuButton asChild className={CURRENT} data-active={here || undefined}>
                        <Link to={entry.to} activeOptions={{ exact: true }}>
                          <Icon aria-hidden="true" />
                          <span>{t(`common.shell.${entry.key}`)}</span>
                        </Link>
                      </SidebarMenuButton>
                      {here ? (
                        <div className="ml-4 border-l pl-1">
                          <SectionPanel entry={entry} title={false} />
                        </div>
                      ) : null}
                    </SidebarMenuItem>
                  );
                })}
              </SidebarMenu>
            </SidebarGroup>
          </SidebarContent>
          <div
            data-slot="sidebar-footer"
            className="group flex items-center gap-2 border-t p-2"
            data-collapsible="icon"
          >
            {footer}
          </div>
        </nav>
      </Sidebar>
    );
  }
  return (
    <Sidebar
      title={t('common.shell.menu')}
      description={t('common.shell.menuDescription')}
      closeLabel={t('common.shell.closeMenu')}
    >
      <nav aria-label={t('common.shell.mainNav')} className="flex min-h-0 flex-1">
        {/* The rail of sections (spec 0087): it stays when the panel is hidden. */}
        <div className="flex w-(--sidebar-width-icon) shrink-0 flex-col items-center gap-1 py-3">
          {tenant ? <RailSearch onOpen={onSearch} /> : null}
          <div className="mt-1 flex flex-col items-center gap-1">
            {all.map((entry) => (
              <RailLink key={entry.key} entry={entry} active={entry.section === section} />
            ))}
          </div>
          <div className="flex-1" />
          {/* The rail always shows the icon form of the bell and the person's menu. */}
          <div data-slot="sidebar-footer" className="group flex flex-col items-center gap-1" data-collapsible="icon">
            <SidebarTrigger label={t('common.shell.toggleMenu')} className="size-9" />
            {footer}
          </div>
        </div>
        <section
          aria-label={t('common.shell.sectionPanel')}
          className="my-2 flex min-w-0 flex-1 flex-col rounded-l-2xl border border-r-0 bg-sidebar group-data-[collapsible=icon]:hidden"
        >
          <SidebarHeader>
            {/* The company's own logo, when it has one (spec 0057). */}
            <CompanyLogoSlot />
            <TenantSwitcherSlot />
          </SidebarHeader>
          <SidebarContent>{tenant === undefined ? null : <SectionPanel entry={current} />}</SidebarContent>
        </section>
      </nav>
    </Sidebar>
  );
}

/** The phone's bar at the foot (spec 0087): the first sections and «Más», which opens the menu. */
function BottomBar() {
  const { t } = useTranslation();
  const { tenant, company } = useCompany();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const section = sectionOf(pathname);
  if (!tenant) return null;
  const item =
    'flex min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-lg py-1 text-[0.6875rem] font-medium text-muted-foreground data-active:text-primary-soft-foreground [&_svg]:size-5';
  return (
    <nav
      aria-label={t('common.shell.bottomNav')}
      className="sticky bottom-0 z-20 flex h-14 shrink-0 items-stretch gap-1 border-t bg-background px-2 pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      {sections(company)
        .slice(0, BOTTOM_BAR)
        .map((entry) => {
          const Icon = ICONS[entry.key];
          return (
            <Link key={entry.key} to={entry.to} data-active={entry.section === section || undefined} className={item}>
              <Icon aria-hidden="true" />
              <span className="max-w-full truncate">{t(`common.shell.${entry.key}`)}</span>
            </Link>
          );
        })}
      <SidebarTrigger label={t('common.shell.more')} variant="ghost" className={`${item} h-auto w-auto`}>
        <MenuIcon aria-hidden="true" />
        <span>{t('common.shell.more')}</span>
      </SidebarTrigger>
    </nav>
  );
}

/** Ctrl K (or Cmd K) opens the menu's search box, also inside a field, but for the inbox. */
function usePaletteShortcut(open: () => void, enabled: boolean) {
  useEffect(() => {
    if (!enabled) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'k' || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      // A page with its own commands (the inbox) keeps Ctrl K; the rail's button still searches.
      if (document.querySelector('[data-command-palette]')) return;
      e.preventDefault();
      open();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, enabled]);
}

/** Every page of the menu, for the search box: the sections and the pages of their panels. */
function usePalettePages(company: NavCompany | null): PalettePage[] {
  const { t } = useTranslation();
  const router = useRouter();
  return useMemo(() => {
    if (!company) return [];
    const out: PalettePage[] = [];
    for (const s of sections(company)) {
      const section = t(`common.shell.${s.key}`);
      out.push({ id: s.key, label: section, go: () => void router.navigate({ to: s.to }) });
      for (const g of s.groups) {
        for (const e of g.entries) {
          out.push({
            id: `${s.key}-${e.key}`,
            label: `${t(`common.shell.${e.key}`)} · ${section}`,
            go: () => void router.navigate(e.tab ? { to: '/reports', search: { tab: e.tab } } : { to: e.to }),
          });
        }
      }
    }
    return out;
  }, [company, router, t]);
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
  const [palette, setPalette] = useState(false);
  const openPalette = useCallback(() => setPalette(true), []);
  const { tenant, company } = useCompany();
  const pages = usePalettePages(company);
  usePaletteShortcut(openPalette, Boolean(tenant));
  return (
    <TooltipProvider>
      <SidebarProvider open={open} onOpenChange={setOpen} className="bg-canvas">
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
        <AppSidebar onSearch={openPalette} />
        {/* The content is a panel on the canvas (spec 0087), joined to the section panel. */}
        <SidebarInset className="h-svh overflow-hidden md:my-2 md:mr-2 md:h-[calc(100svh-1rem)] md:rounded-r-2xl md:border md:peer-data-[state=collapsed]:rounded-l-2xl">
          <main id="content" ref={content} tabIndex={-1} className="flex min-h-0 min-w-0 flex-1 flex-col overflow-auto">
            <Outlet />
          </main>
          <BottomBar />
        </SidebarInset>
        {tenant ? <CommandPaletteSlot open={palette} onOpenChange={setPalette} pages={pages} /> : null}
      </SidebarProvider>
    </TooltipProvider>
  );
}
