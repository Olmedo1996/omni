import { describe, expect, it } from 'vitest';

import { FlowNotPublishableError } from '../domain/errors';
import { graphDto, problemOfField, toError, toGraph } from './http-flows-api-adapter';

describe('flows adapter (spec 0063)', () => {
  it('reads the graph of the contract and writes it back the same', () => {
    const wire = {
      nodes: [
        { id: 'start', type: 'start', position: { x: 0, y: 0 }, data: {} },
        {
          id: 'ask-1',
          type: 'ask',
          position: { x: 10.4, y: 20.6 },
          data: { text: 'Tu correo', key: 'correo', validate: 'email', save_to: 'contact.email', timeout_minutes: 60 },
        },
        { id: 'hand-1', type: 'handoff', position: { x: 0, y: 0 }, data: { team_id: null } },
        {
          id: 'act-1',
          type: 'action',
          position: { x: 0, y: 0 },
          data: { actions: [{ type: 'assign', user_id: 'u1' }] },
        },
      ],
      edges: [{ id: 'e1', source: 'start', source_handle: 'next', target: 'ask-1' }],
    };
    const g = toGraph(wire);
    expect(g.nodes[1]?.data).toEqual({
      text: 'Tu correo',
      key: 'correo',
      validate: 'email',
      saveTo: 'contact.email',
      timeoutMinutes: 60,
    });
    expect(g.edges[0]?.sourceHandle).toBe('next');
    const back = graphDto(g) as { nodes: { position: unknown; data: unknown }[] };
    expect(back.nodes[1]?.position).toEqual({ x: 10, y: 21 });
    expect(back.nodes[2]?.data).toEqual({ team_id: null });
    expect(back.nodes[3]?.data).toEqual({ actions: [{ type: 'assign', user_id: 'u1' }] });
  });

  it('turns the refusal to publish into problems on blocks and exits', () => {
    expect(problemOfField('nodes.ask-1.timeout', 'exit_missing')).toEqual({
      nodeId: 'ask-1',
      handle: 'timeout',
      code: 'exit_missing',
    });
    expect(problemOfField('graph', 'no_start')).toEqual({ code: 'no_start' });
    const err = toError({
      status: 422,
      headers: new Headers(),
      data: { code: 'flow_not_publishable', errors: [{ field: 'nodes.m1', code: 'text_required' }] },
    });
    expect(err).toBeInstanceOf(FlowNotPublishableError);
    expect((err as FlowNotPublishableError).problems).toEqual([{ nodeId: 'm1', code: 'text_required' }]);
  });
});
