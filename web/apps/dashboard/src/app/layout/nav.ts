// What the menu holds (spec 0057 §4): the rail of sections and the grouped Settings column. Pure, so
// that who sees what is tested without rendering the shell.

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
  | '/campaigns'
  | '/pipeline'
  | '/settings/pipelines'
  | '/settings/catalog'
  | '/settings/consent'
  | '/settings/general'
  | '/settings/start'
  | '/settings/appearance'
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
  | '/settings/security/sensitive-data'
  | '/settings/notifications'
  | '/settings/profile';

/** The key of each text under `common.shell`. */
export type NavKey =
  | 'inbox'
  | 'home'
  | 'search'
  | 'contacts'
  | 'reminders'
  | 'calls'
  | 'reports'
  | 'myMetrics'
  | 'campaigns'
  | 'pipeline'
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
  | 'company'
  | 'channels'
  | 'conversations'
  | 'productivity'
  | 'team'
  | 'ai'
  | 'integrations'
  | 'sales'
  | 'account';

export interface NavEntry {
  to: NavTo;
  key: NavKey;
}

export interface NavGroup {
  key: GroupKey;
  entries: NavEntry[];
}

export type Section =
  | 'inbox'
  | 'search'
  | 'contacts'
  | 'reminders'
  | 'calls'
  | 'reports'
  | 'myMetrics'
  | 'campaigns'
  | 'pipeline'
  | 'settings';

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

/** The section an address belongs to: it marks the rail and picks the column. */
export function sectionOf(pathname: string): Section {
  if (pathname.startsWith('/settings')) return 'settings';
  if (pathname.startsWith('/search')) return 'search';
  if (pathname.startsWith('/contacts')) return 'contacts';
  if (pathname.startsWith('/reminders')) return 'reminders';
  if (pathname.startsWith('/calls')) return 'calls';
  if (pathname.startsWith('/campaigns')) return 'campaigns';
  if (pathname.startsWith('/pipeline')) return 'pipeline';
  if (pathname.startsWith('/reports/me')) return 'myMetrics';
  if (pathname.startsWith('/reports')) return 'reports';
  return 'inbox';
}

/** The rail: one entry per section, in this order. Without a company, home and the profile. */
export function railEntries(company: NavCompany | null): (NavEntry & { section: Section })[] {
  if (!company) {
    return [
      { to: '/welcome', key: 'home', section: 'inbox' },
      { to: '/settings/profile', key: 'settings', section: 'settings' },
    ];
  }
  return [
    { to: '/', key: 'inbox', section: 'inbox' },
    // `/` opens it from anywhere (spec 0032).
    { to: '/search', key: 'search', section: 'search' },
    { to: '/contacts', key: 'contacts', section: 'contacts' },
    { to: '/reminders', key: 'reminders', section: 'reminders' },
    // WhatsApp calls (spec 0069): everyone who reads conversations.
    { to: '/calls', key: 'calls', section: 'calls' },
    // The company's reports are for who may read them; everyone has their own (spec 0033 §3).
    ...(company.canReadReports ? [{ to: '/reports', key: 'reports', section: 'reports' } as const] : []),
    { to: '/reports/me', key: 'myMetrics', section: 'myMetrics' },
    // Campaigns (spec 0059) for who may read them.
    ...(company.canReadCampaigns ? [{ to: '/campaigns', key: 'campaigns', section: 'campaigns' } as const] : []),
    // The sales pipeline (spec 0060) for who may read it.
    ...(company.canReadDeals ? [{ to: '/pipeline', key: 'pipeline', section: 'pipeline' } as const] : []),
    { to: '/settings/general', key: 'settings', section: 'settings' },
  ];
}

/**
 * The Settings column in groups (spec 0057 §4). Each page keeps who may see it: the admin-only
 * ones are those of specs 0019, 0022, 0031, 0034, 0038, 0040, 0043, 0050 and 0056. Empty groups
 * are left out.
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
  const only = (entry: NavEntry): NavEntry[] => (admin ? [entry] : []);
  const groups: NavGroup[] = [
    {
      key: 'company',
      entries: [
        // What a new company sets up first (spec 0071), for admins.
        ...only({ to: '/settings/start', key: 'firstSteps' }),
        { to: '/settings/general', key: 'general' },
        // Only admins change the company's look (spec 0057 §3).
        ...only({ to: '/settings/appearance', key: 'appearance' }),
        ...only({ to: '/settings/security/sign-in', key: 'signIn' }),
        // What omni hides before it stores a text (spec 0066), for admins.
        ...only({ to: '/settings/security/sensitive-data', key: 'sensitiveData' }),
      ],
    },
    {
      key: 'channels',
      entries: [
        { to: '/settings/inboxes', key: 'inboxes' },
        // The opt-out words of campaigns (spec 0059), for who manages them.
        ...(company.canManageCampaigns ? [{ to: '/settings/consent', key: 'consent' } as const] : []),
      ],
    },
    {
      key: 'conversations',
      entries: [
        ...only({ to: '/settings/attributes', key: 'attributes' }),
        ...only({ to: '/settings/sla', key: 'sla' }),
        ...only({ to: '/settings/automations', key: 'automations' }),
      ],
    },
    {
      key: 'productivity',
      // Everyone has replies and macros: the shared ones and their own (spec 0024 §3).
      entries: [
        { to: '/settings/replies', key: 'replies' },
        { to: '/settings/macros', key: 'macros' },
      ],
    },
    {
      key: 'team',
      entries: [
        { to: '/settings/members', key: 'members' },
        ...only({ to: '/settings/roles', key: 'roles' }),
        ...only({ to: '/settings/teams', key: 'teams' }),
        ...only({ to: '/settings/audit', key: 'audit' }),
      ],
    },
    {
      key: 'ai',
      // Everyone reads the knowledge base (spec 0041 §3); only admins connect providers (0040).
      entries: [...only({ to: '/settings/ai', key: 'ai' }), { to: '/settings/knowledge', key: 'knowledge' }],
    },
    { key: 'integrations', entries: only({ to: '/settings/integrations', key: 'integrations' }) },
    // The pipelines and their stages (spec 0060) and the catalog (spec 0067), for who manages them.
    {
      key: 'sales',
      entries: [
        ...(company.canManageDeals ? [{ to: '/settings/pipelines', key: 'pipelines' } as const] : []),
        ...(company.canManageCatalog ? [{ to: '/settings/catalog', key: 'catalog' } as const] : []),
      ],
    },
    account,
  ];
  return groups.filter((g) => g.entries.length > 0);
}
