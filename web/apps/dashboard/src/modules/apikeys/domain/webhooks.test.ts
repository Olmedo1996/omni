import { describe, expect, it } from 'vitest';

import { prettyBody, webhookProblems } from './webhooks';

describe('webhookProblems', () => {
  it('accepts a complete form', () => {
    expect(
      webhookProblems({ name: 'CRM', url: 'https://hooks.example.com/x', events: ['message.created'], inboxIds: [] }),
    ).toEqual({});
  });
  it('names each refused field', () => {
    expect(webhookProblems({ name: ' ', url: 'ftp://x', events: [], inboxIds: [] })).toEqual({
      name: 'name_required',
      url: 'url_invalid',
      events: 'events_required',
    });
    expect(
      webhookProblems({
        name: 'a'.repeat(81),
        url: 'https://u:p@x.example',
        events: ['contact.created'],
        inboxIds: [],
      }),
    ).toEqual({
      name: 'name_too_long',
      url: 'url_invalid',
    });
  });
});

describe('prettyBody', () => {
  it('indents JSON and leaves other text alone', () => {
    expect(prettyBody('{"a":1}')).toBe('{\n  "a": 1\n}');
    expect(prettyBody('no json')).toBe('no json');
  });
});
