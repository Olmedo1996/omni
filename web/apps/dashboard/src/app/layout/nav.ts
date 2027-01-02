// What the menu holds (spec 0087, the redesign): one entry per section on the rail and, beside
// it, the panel of the section with its pages in groups. Pure, so that who sees what is tested
// without rendering the shell.

/** The pages the menu links to. */
export type NavTo =
  | '/'
  | '/welcome'
  | '/contacts'
  | '/reminders'
  | '/calls'
  | '/search'
  | '/reports'
  | '/reports/me'
  | '/sales/campaigns'
  | '/sales/pipeline'
  | '/sales/pipeline/report'
  | '/sales/pipelines'
  | '/sales/catalog'
  | '/sales/consent'
  | '/automation/rules'
  | '/automation/sla'
  | '/automation/replies'
  | '/automation/macros'
  | '/automation/ai'
  | '/automation/knowledge'
  | '/settings/general'
  | '/settings/start'
  | '/settings/appearance'
  | '/settings/members'
  | '/settings/roles'
  | '/settings/inboxes'
  | '/settings/teams'
  | '/settings/attributes'
  | '/settings/integrations'
  | '/settings/audit'
  | '/settings/security/sign-in'
  | '/settings/security/sensitive-data'
  | '/settings/notifications'
  | '/settings/profile';

/** The key of each text under `common.shell`. */
export type NavKey =
  | 'inbox'
  | 'home'
  | 'search'
  | 'contacts'
  | 'allContacts'
  | 'reminders'
  | 'calls'
  | 'sales'
  | 'automation'
  | 'reports'
  | 'myMetrics'
  | 'reportSummary'
  | 'reportAgents'
  | 'reportTeams'
  | 'reportInboxes'
  | 'reportSla'
  | 'reportCsat'
  | 'reportAssistant'
  | 'reportTone'
  | 'campaigns'
  | 'pipeline'
  | 'pipelineReport'
  | 'pipelines'
  | 'catalog'
  | 'consent'
  | 'settings'
  | 'general'
  | 'firstSteps'
  | 'appearance'
  | 'signIn'
  | 'sensitiveData'
  | 'inboxes'
  | 'attributes'
  | 'sla'
  | 'automations'
  | 'replies'
  | 'macros'
  | 'members'
  | 'roles'
  | 'teams'
  | 'audit'
  | 'ai'
  | 'knowledge'
  | 'integrations'
  | 'profile'
  | 'notifications';

export type GroupKey =
  | 'followUp'
  | 'automation'
  | 'shortcuts'
  | 'ai'
  | 'company'
  | 'channels'
  | 'team'
  | 'account'
  | 'none';

/** The tabs of the company's reports (spec 0033) the panel links to. */
export type ReportTab = 'agents' | 'teams' | 'inboxes' | 'sla' | 'csat' | 'assistant' | 'tone';

export interface NavEntry {
  to: NavTo;
  key: NavKey;
  /** The tab of the reports page, for its entries. */
  tab?: ReportTab;
}

export interface NavGroup {
  key: GroupKey;
  entries: NavEntry[];
}

export type Section = 'inbox' | 'contacts' | 'sales' | 'automation' | 'reports' | 'settings';

/** One entry of the rail: where it goes, and the panel of its section. */
export interface SectionEntry extends NavEntry {
  section: Section;
  groups: NavGroup[];
}

/** What the menu needs to know about the person in the active company; null without one. */
export interface NavCompany {
  isAdmin: boolean;
  canReadReports: boolean;
  /** campaigns.read and campaigns.manage (spec 0059). */
  canReadCampaigns?: boolean;
  canManageCampaigns?: boolean;
  /** deals.read and deals.manage (spec 0060). */
  canReadDeals?: boolean;
  canManageDeals?: boolean;
  /** catalog.manage (spec 0067). */
  canManageCatalog?: boolean;
}

const SECTION_OF: readonly (readonly [string, Section])[] = [
  ['/settings', 'settings'],
  ['/sales', 'sales'],
  ['/automation', 'automation'],
  ['/reports', 'reports'],
  ['/contacts', 'contacts'],
];

/** The section an address belongs to: it marks the rail and picks the panel. */
export function sectionOf(pathname: string): Section {
  for (const [prefix, section] of SECTION_OF) {
    if (pathname === prefix || pathname.startsWith(`${prefix}/`)) return section;
  }
  // The inbox, a conversation, the search, the calls and the reminders.
  return 'inbox';
}

const when = <T>(yes: boolean | undefined, value: T): T[] => (yes ? [value] : []);
const nonEmpty = (groups: NavGroup[]) => groups.filter((g) => g.entries.length > 0);

function inboxGroups(): NavGroup[] {
  // The teams and the saved views come from their modules (slots of the shell).
  return [
    {
      key: 'followUp',
      entries: [
        // WhatsApp calls (spec 0069): everyone who reads conversations.
        { to: '/calls', key: 'calls' },
        { to: '/reminders', key: 'reminders' },
      ],
    },
  ];
}

function salesGroups(c: NavCompany): NavGroup[] {
  return nonEmpty([
    {
      key: 'none',
      entries: [
        // The pipeline (spec 0060) for who may read it, its stages for who manages it.
        ...when(c.canReadDeals, { to: '/sales/pipeline', key: 'pipeline' } as NavEntry),
        ...when(c.canReadDeals, { to: '/sales/pipeline/report', key: 'pipelineReport' } as NavEntry),
        // Campaigns (spec 0059) for who may read them, the opt-out words for who manages them.
        ...when(c.canReadCampaigns, { to: '/sales/campaigns', key: 'campaigns' } as NavEntry),
        // The catalog (spec 0067) for who manages it.
        ...when(c.canManageCatalog, { to: '/sales/catalog', key: 'catalog' } as NavEntry),
        ...when(c.canManageCampaigns, { to: '/sales/consent', key: 'consent' } as NavEntry),
        ...when(c.canManageDeals, { to: '/sales/pipelines', key: 'pipelines' } as NavEntry),
      ],
    },
  ]);
}

function automationGroups(c: NavCompany): NavGroup[] {
  const admin = c.isAdmin;
  return nonEmpty([
    {
      key: 'automation',
      // Rules, flows and SLA are for admins (specs 0031, 0034, 0051).
      entries: [
        ...when(admin, { to: '/automation/rules', key: 'automations' } as NavEntry),
        ...when(admin, { to: '/automation/sla', key: 'sla' } as NavEntry),
      ],
    },
    {
      key: 'shortcuts',
      // Everyone has replies and macros: the shared ones and their own (spec 0024 §3).
      entries: [
        { to: '/automation/replies', key: 'replies' },
        { to: '/automation/macros', key: 'macros' },
      ],
    },
    {
      key: 'ai',
      // Everyone reads the knowledge base (spec 0041 §3); only admins connect providers (0040).
      entries: [
        ...when(admin, { to: '/automation/ai', key: 'ai' } as NavEntry),
        { to: '/automation/knowledge', key: 'knowledge' },
      ],
    },
  ]);
}

function reportGroups(c: NavCompany): NavGroup[] {
  const tab = (key: NavKey, report: ReportTab): NavEntry => ({ to: '/reports', key, tab: report });
  // The company's reports are for who may read them; everyone has their own (spec 0033 §3).
  const company: NavEntry[] = c.canReadReports
    ? [
        { to: '/reports', key: 'reportSummary' },
        tab('reportAgents', 'agents'),
        tab('reportTeams', 'teams'),
        tab('reportInboxes', 'inboxes'),
        tab('reportSla', 'sla'),
        tab('reportCsat', 'csat'),
        tab('reportAssistant', 'assistant'),
        tab('reportTone', 'tone'),
      ]
    : [];
  return [
    { key: 'none', entries: [...company.slice(0, 1), { to: '/reports/me', key: 'myMetrics' }, ...company.slice(1)] },
  ];
}

/**
 * Settings in groups. Each page keeps who may see it: the admin-only ones are those of specs
 * 0019, 0022, 0038, 0043, 0056, 0057, 0066 and 0071. Empty groups are left out.
 */
export function settingsGroups(company: NavCompany | null): NavGroup[] {
  const account: NavGroup = {
    key: 'account',
    entries: company
      ? [
          { to: '/settings/profile', key: 'profile' },
          { to: '/settings/notifications', key: 'notifications' },
        ]
      : [{ to: '/settings/profile', key: 'profile' }],
  };
  if (!company) return [account];
  const admin = company.isAdmin;
  return nonEmpty([
    {
      key: 'company',
      entries: [
        ...when(admin, { to: '/settings/start', key: 'firstSteps' } as NavEntry),
        { to: '/settings/general', key: 'general' },
        ...when(admin, { to: '/settings/appearance', key: 'appearance' } as NavEntry),
        ...when(admin, { to: '/settings/security/sign-in', key: 'signIn' } as NavEntry),
        ...when(admin, { to: '/settings/security/sensitive-data', key: 'sensitiveData' } as NavEntry),
      ],
    },
    {
      key: 'channels',
      entries: [
        { to: '/settings/inboxes', key: 'inboxes' },
        ...when(admin, { to: '/settings/attributes', key: 'attributes' } as NavEntry),
        ...when(admin, { to: '/settings/integrations', key: 'integrations' } as NavEntry),
      ],
    },
    {
      key: 'team',
      entries: [
        { to: '/settings/members', key: 'members' },
        ...when(admin, { to: '/settings/roles', key: 'roles' } as NavEntry),
        ...when(admin, { to: '/settings/teams', key: 'teams' } as NavEntry),
        ...when(admin, { to: '/settings/audit', key: 'audit' } as NavEntry),
      ],
    },
    account,
  ]);
}

/**
 * The rail, in the order of the design: Bandeja, Contactos, Ventas, Automatización e IA,
 * Informes and Ajustes. A section with nothing the person may open is left out. Without a
 * company, only the welcome page and the profile.
 */
export function sections(company: NavCompany | null): SectionEntry[] {
  if (!company) {
    return [
      { to: '/welcome', key: 'home', section: 'inbox', groups: [] },
      { to: '/settings/profile', key: 'settings', section: 'settings', groups: settingsGroups(null) },
    ];
  }
  const sales = salesGroups(company);
  const automation = automationGroups(company);
  const first = (groups: NavGroup[]) => groups[0]?.entries[0]?.to;
  return [
    { to: '/', key: 'inbox', section: 'inbox', groups: inboxGroups() },
    { to: '/contacts', key: 'contacts', section: 'contacts', groups: [] },
    ...(sales.length
      ? [{ to: first(sales) as NavTo, key: 'sales', section: 'sales', groups: sales } as SectionEntry]
      : []),
    { to: first(automation) as NavTo, key: 'automation', section: 'automation', groups: automation },
    {
      to: company.canReadReports ? '/reports' : '/reports/me',
      key: 'reports',
      section: 'reports',
      groups: reportGroups(company),
    },
    { to: '/settings/general', key: 'settings', section: 'settings', groups: settingsGroups(company) },
  ];
}

/** The sections on the phone's bottom bar; the rest is under «Más». */
export const BOTTOM_BAR = 4;
