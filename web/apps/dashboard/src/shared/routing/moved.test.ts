import { describe, expect, it } from 'vitest';

import { movedTo } from './moved';

describe('moved pages (spec 0087)', () => {
  it('sends an old address to its new section, keeping what follows', () => {
    expect(movedTo('/settings/automations')).toBe('/automation/rules');
    expect(movedTo('/settings/automations/flows/abc')).toBe('/automation/flows/abc');
    expect(movedTo('/settings/knowledge/help-center')).toBe('/automation/knowledge/help-center');
    expect(movedTo('/campaigns/123/edit')).toBe('/sales/campaigns/123/edit');
    expect(movedTo('/pipeline/p1/report')).toBe('/sales/pipeline/p1/report');
    expect(movedTo('/settings/pipelines')).toBe('/sales/pipelines');
  });

  it('leaves the rest alone', () => {
    expect(movedTo('/settings/members')).toBeNull();
    expect(movedTo('/settings/aix')).toBeNull();
    expect(movedTo('/pipelines')).toBeNull();
    expect(movedTo('/')).toBeNull();
  });
});
