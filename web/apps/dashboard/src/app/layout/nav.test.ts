import { describe, expect, it } from 'vitest';

import { railEntries, sectionOf, settingsGroups } from './nav';

const keys = (groups: ReturnType<typeof settingsGroups>) =>
  Object.fromEntries(groups.map((g) => [g.key, g.entries.map((e) => e.key)]));

describe('menu (spec 0057 §4)', () => {
  it('puts each address in its section', () => {
    expect(sectionOf('/')).toBe('inbox');
    expect(sectionOf('/c/123')).toBe('inbox');
    expect(sectionOf('/settings/teams/abc')).toBe('settings');
    expect(sectionOf('/reports/me')).toBe('myMetrics');
    expect(sectionOf('/reports')).toBe('reports');
    expect(sectionOf('/contacts/x')).toBe('contacts');
  });

  it('groups every settings page for an admin', () => {
    expect(keys(settingsGroups({ isAdmin: true, canReadReports: true }))).toEqual({
      company: ['firstSteps', 'general', 'appearance', 'signIn', 'sensitiveData'],
      channels: ['inboxes'],
      conversations: ['attributes', 'sla', 'automations'],
      productivity: ['replies', 'macros'],
      team: ['members', 'roles', 'teams', 'audit'],
      ai: ['ai', 'knowledge'],
      integrations: ['integrations'],
      account: ['profile', 'notifications'],
    });
  });

  it('gives an agent only what they may open, without empty groups', () => {
    expect(keys(settingsGroups({ isAdmin: false, canReadReports: false }))).toEqual({
      company: ['general'],
      channels: ['inboxes'],
      productivity: ['replies', 'macros'],
      team: ['members'],
      ai: ['knowledge'],
      account: ['profile', 'notifications'],
    });
    const rail = railEntries({ isAdmin: false, canReadReports: false }).map((e) => e.key);
    expect(rail).not.toContain('reports');
    expect(rail).toContain('myMetrics');
  });

  it('shows campaigns to who may read them and their words to who manages them (spec 0059)', () => {
    const base = { isAdmin: false, canReadReports: false };
    expect(railEntries(base).map((e) => e.key)).not.toContain('campaigns');
    expect(railEntries({ ...base, canReadCampaigns: true }).map((e) => e.key)).toContain('campaigns');
    expect(sectionOf('/campaigns/x')).toBe('campaigns');
    expect(keys(settingsGroups({ ...base, canManageCampaigns: true })).channels).toEqual(['inboxes', 'consent']);
  });

  it('shows the pipeline to who may read it and its settings to who manages it (spec 0060)', () => {
    const base = { isAdmin: false, canReadReports: false };
    expect(railEntries(base).map((e) => e.key)).not.toContain('pipeline');
    expect(railEntries({ ...base, canReadDeals: true }).map((e) => e.key)).toContain('pipeline');
    expect(sectionOf('/pipeline/x')).toBe('pipeline');
    expect(keys(settingsGroups(base)).sales).toBeUndefined();
    expect(keys(settingsGroups({ ...base, canManageDeals: true })).sales).toEqual(['pipelines']);
  });

  it('without a company leaves home and the profile', () => {
    expect(railEntries(null).map((e) => e.to)).toEqual(['/welcome', '/settings/profile']);
    expect(keys(settingsGroups(null))).toEqual({ account: ['profile'] });
  });
});
