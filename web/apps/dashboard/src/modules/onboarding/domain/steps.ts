// The first steps of a new company (spec 0071): what is done is read from the company itself,
// so a step is never marked by hand and a company set up another way shows it done.

export const STEP_KEYS = ['channel', 'invite', 'team', 'replies', 'ai'] as const;
export type StepKey = (typeof STEP_KEYS)[number];

/** Where each step is done. */
export const STEP_LINKS: Record<StepKey, string> = {
  channel: '/settings/inboxes/new',
  invite: '/settings/members',
  team: '/settings/teams',
  replies: '/automation/replies',
  ai: '/automation/ai',
};

/** What the company has; undefined while it loads. */
export interface CompanyCounts {
  inboxes?: number;
  /** People in the company, the admin included, plus pending invitations. */
  people?: number;
  teams?: number;
  replies?: number;
  aiProviders?: number;
}

export interface Step {
  key: StepKey;
  done: boolean;
  /** Still loading: shown without a mark. */
  pending: boolean;
  /** Not needed to work: the AI. */
  optional: boolean;
}

export function firstSteps(c: CompanyCounts): Step[] {
  const step = (key: StepKey, count: number | undefined, min: number, optional = false): Step => ({
    key,
    done: count !== undefined && count >= min,
    pending: count === undefined,
    optional,
  });
  return [
    step('channel', c.inboxes, 1),
    step('invite', c.people, 2),
    step('team', c.teams, 1),
    step('replies', c.replies, 1),
    step('ai', c.aiProviders, 1, true),
  ];
}

/** How many of the needed steps are done, out of how many. */
export function progress(steps: Step[]): { done: number; total: number } {
  const needed = steps.filter((s) => !s.optional);
  return { done: needed.filter((s) => s.done).length, total: needed.length };
}
