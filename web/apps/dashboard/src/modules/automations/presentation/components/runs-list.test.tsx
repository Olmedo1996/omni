import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import type { Run } from '../../domain/automation';

import { RunsList } from './runs-list';

loadLazyTexts();

const run = (result: 'queued' | 'skipped', reason: string | null): Run => ({
  id: `r-${result}`,
  event: 'message_received',
  conversationId: 'c1',
  conversationNumber: 7,
  ruleVersion: 1,
  depth: 0,
  outcome: 'acted',
  actions: [{ index: 0, type: 'ai_classify', result, reason }],
  createdAt: new Date('2026-12-24T10:00:00Z'),
});

describe('history of an AI classification (spec 0040)', () => {
  it('says the step waits, and then why it was skipped', () => {
    render(
      <RunsList
        runs={[run('queued', null), run('skipped', 'ai_budget_reached')]}
        hasMore={false}
        loadingMore={false}
        onMore={() => {}}
        date={(d) => d.toISOString()}
      />,
    );
    expect(screen.getByText('Clasificar con IA: en curso')).toBeInTheDocument();
    expect(
      screen.getByText(/Clasificar con IA: no se pudo \(se alcanzó el presupuesto de IA del mes\)/),
    ).toBeInTheDocument();
  });
});
