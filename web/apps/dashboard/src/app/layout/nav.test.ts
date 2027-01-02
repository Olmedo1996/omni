import { describe, expect, it } from 'vitest';

import { type NavGroup, sectionOf, sections, settingsGroups } from './nav';

const keys = (groups: NavGroup[]) => Object.fromEntries(groups.map((g) => [g.key, g.entries.map((e) => e.key)]));
const admin = {
  isAdmin: true,
  canReadReports: true,
  canReadCampaigns: true,
  canManageCampaigns: true,
  canReadDeals: true,
  canManageDeals: true,
  canManageCatalog: true,
};
const agent = { isAdmin: false, canReadReports: false, canReadDeals: true };
const section = (c: typeof admin | typeof agent, s: string) => sections(c).find((e) => e.section === s);

describe('menu (spec 0087)', () => {
  it('puts each address in its section', () => {
    expect(sectionOf('/')).toBe('inbox');
    expect(sectionOf('/c/123')).toBe('inbox');
    expect(sectionOf('/calls')).toBe('inbox');
    expect(sectionOf('/search')).toBe('inbox');
    expect(sectionOf('/contacts/x')).toBe('contacts');
    expect(sectionOf('/sales/campaigns/x')).toBe('sales');
    expect(sectionOf('/automation/flows/x')).toBe('automation');
    expect(sectionOf('/reports/me')).toBe('reports');
    expect(sectionOf('/settings/teams/abc')).toBe('settings');
    expect(sectionOf('/salesy')).toBe('inbox');
  });

  it('shows the sections of the design in order', () => {
    expect(sections(admin).map((s) => s.key)).toEqual([
      'inbox',
      'contacts',
      'sales',
      'automation',
      'reports',
      'settings',
    ]);
  });

  it('gives an admin every page, grouped', () => {
    expect(keys(section(admin, 'sales')?.groups ?? [])).toEqual({
      none: ['pipeline', 'pipelineReport', 'campaigns', 'catalog', 'consent', 'pipelines'],
    });
    expect(keys(section(admin, 'automation')?.groups ?? [])).toEqual({
      automation: ['automations', 'sla'],
      shortcuts: ['replies', 'macros'],
      ai: ['ai', 'knowledge'],
    });
    expect(keys(settingsGroups(admin))).toEqual({
      company: ['firstSteps', 'general', 'appearance', 'signIn', 'sensitiveData'],
      channels: ['inboxes', 'attributes', 'integrations'],
      team: ['members', 'roles', 'teams', 'audit'],
      account: ['profile', 'notifications'],
    });
    expect(section(admin, 'reports')?.groups[0]?.entries.map((e) => e.tab ?? e.key)).toEqual([
      'reportSummary',
      'myMetrics',
      'agents',
      'teams',
      'inboxes',
      'sla',
      'csat',
      'assistant',
      'tone',
    ]);
  });

  it('gives an agent only what they may open, without empty groups', () => {
    expect(keys(settingsGroups(agent))).toEqual({
      company: ['general'],
      channels: ['inboxes'],
      team: ['members'],
      account: ['profile', 'notifications'],
    });
    expect(keys(section(agent, 'automation')?.groups ?? [])).toEqual({
      shortcuts: ['replies', 'macros'],
      ai: ['knowledge'],
    });
    expect(section(agent, 'automation')?.to).toBe('/automation/replies');
    expect(section(agent, 'reports')?.to).toBe('/reports/me');
    expect(section(agent, 'reports')?.groups[0]?.entries.map((e) => e.key)).toEqual(['myMetrics']);
    expect(keys(section(agent, 'sales')?.groups ?? [])).toEqual({ none: ['pipeline', 'pipelineReport'] });
  });

  it('leaves out Ventas for who may open nothing of it', () => {
    const none = { isAdmin: false, canReadReports: false, canReadDeals: false };
    expect(sections(none).map((s) => s.key)).not.toContain('sales');
  });

  it('without a company leaves the welcome page and the profile', () => {
    expect(sections(null).map((e) => e.to)).toEqual(['/welcome', '/settings/profile']);
    expect(keys(settingsGroups(null))).toEqual({ account: ['profile'] });
  });
});
