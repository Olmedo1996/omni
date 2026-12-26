import { describe, expect, it } from 'vitest';

import { blankAction, defaultWeek } from '../domain/automation';
import { NameTakenError, ValidationError } from '../domain/errors';
import { toActionDto, toError, toFieldsDto } from './http-automations-api-adapter';

const res = (status: number, data: unknown) => ({ status, data, headers: new Headers() });

describe('automations adapter', () => {
  it('sends only the fields of each action type', () => {
    expect(toActionDto({ type: 'assign', userId: 'u1', body: 'x' })).toEqual({ type: 'assign', user_id: 'u1' });
    expect(toActionDto({ type: 'snooze', hours: 3, until: 'next_opening' })).toEqual({
      type: 'snooze',
      until: 'next_opening',
    });
    expect(toActionDto(blankAction('set_team'))).toEqual({ type: 'set_team', team_id: null });
    expect(toActionDto(blankAction('resolve'))).toEqual({ type: 'resolve' });
  });

  it('sends groups only when there are some', () => {
    const dto = toFieldsDto({
      name: 'R',
      description: '',
      event: 'message_received',
      conditions: { match: 'any', conditions: [{ field: 'tags', op: 'has_any', values: ['vip'] }], groups: [] },
      actions: [blankAction('resolve')],
      stopAfterMatch: true,
      waitMinutes: null,
    });
    expect(dto.conditions).toEqual({ match: 'any', conditions: [{ field: 'tags', op: 'has_any', values: ['vip'] }] });
    expect(dto.stop_after_match).toBe(true);
  });

  it('translates the problem codes', () => {
    expect(toError(res(409, { code: 'automation_name_taken' }))).toBeInstanceOf(NameTakenError);
    const v = toError(
      res(422, { code: 'validation_failed', errors: [{ field: 'actions[0].body', code: 'unknown_variable' }] }),
    );
    expect(v).toBeInstanceOf(ValidationError);
    expect((v as ValidationError).fields).toEqual([{ field: 'actions[0].body', code: 'unknown_variable' }]);
  });

  it('starts business hours on weekdays', () => {
    const week = defaultWeek();
    expect(week).toHaveLength(7);
    expect(week[0]?.mode).toBe('closed');
    expect(week[1]).toEqual({ mode: 'range', opens: '09:00', closes: '18:00' });
  });
});
