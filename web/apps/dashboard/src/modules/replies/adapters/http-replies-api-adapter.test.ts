import { describe, expect, it } from 'vitest';

import { MacroChangedError, NotApplicableError, ShortcutTakenError, ValidationError } from '../domain/errors';
import { toActionDto, toError } from './http-replies-api-adapter';

const res = (status: number, data: unknown) => ({ status, data, headers: new Headers() });

describe('replies adapter', () => {
  it('reads the problems of a macro that cannot be applied, by action', () => {
    const err = toError(
      res(422, {
        code: 'macro_not_applicable',
        errors: [
          { field: 'actions.1', code: 'variable_missing' },
          { field: 'actions.3', code: 'not_assignable' },
        ],
      }),
    );
    expect(err).toBeInstanceOf(NotApplicableError);
    expect((err as NotApplicableError).problems).toEqual([
      { index: 1, reason: 'variable_missing' },
      { index: 3, reason: 'not_assignable' },
    ]);
  });

  it('maps the codes of the contract', () => {
    expect(toError(res(409, { code: 'reply_shortcut_taken' }))).toBeInstanceOf(ShortcutTakenError);
    expect(toError(res(409, { code: 'macro_changed' }))).toBeInstanceOf(MacroChangedError);
    expect(
      toError(res(422, { code: 'validation_failed', errors: [{ field: 'shortcut', code: 'invalid' }] })),
    ).toBeInstanceOf(ValidationError);
  });

  it('sends only the fields of the action type', () => {
    expect(toActionDto({ type: 'assign', to: 'me', userId: 'u1' })).toEqual({ type: 'assign', to: 'me' });
    expect(toActionDto({ type: 'assign', to: 'user', userId: 'u1' })).toEqual({
      type: 'assign',
      to: 'user',
      user_id: 'u1',
    });
    expect(toActionDto({ type: 'set_team', body: 'x' })).toEqual({ type: 'set_team', team_id: null });
    expect(toActionDto({ type: 'resolve', tags: ['a'] })).toEqual({ type: 'resolve' });
  });
});
