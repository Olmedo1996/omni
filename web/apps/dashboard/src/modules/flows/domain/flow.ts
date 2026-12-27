// Conversation flows (spec 0063): what the builder draws and what Probar answers. Pure: the
// canvas library and the HTTP calls live elsewhere.

export const NODE_TYPES = [
  'start',
  'message',
  'question',
  'ask',
  'condition',
  'action',
  'wait',
  'handoff',
  'assistant',
  'end',
] as const;
export type NodeType = (typeof NODE_TYPES)[number];

/** The blocks a person adds from the palette: the flow has exactly one Start. */
export const PALETTE: readonly NodeType[] = NODE_TYPES.filter((t) => t !== 'start');

export const LIMITS = {
  name: 80,
  description: 500,
  nodes: 100,
  edges: 200,
  text: 1024,
  options: 10,
  optionTitle: 20,
  optionDescription: 72,
  listButton: 20,
  key: 40,
  actions: 10,
  tags: 10,
  tag: 32,
  /** Minutes: a question or ask waits up to seven days, a wait block too. */
  maxMinutes: 10080,
  minTimeout: 5,
} as const;

/** The default a question or ask waits for the answer when its timeout is 0. */
export const DEFAULT_TIMEOUT_MINUTES = 1440;

export interface FlowOption {
  /** The exit of the option: it never changes, so renaming the option keeps its arrow. */
  id: string;
  title: string;
  description?: string;
}

export const FLOW_ACTIONS = ['add_tags', 'remove_tags', 'set_priority', 'set_team', 'assign'] as const;
export type FlowActionType = (typeof FLOW_ACTIONS)[number];
export const PRIORITIES = ['none', 'low', 'medium', 'high', 'urgent'] as const;
export type Priority = (typeof PRIORITIES)[number];

export interface FlowAction {
  type: FlowActionType;
  tags?: string[];
  priority?: Priority;
  /** set_team: null takes the conversation out of its team. */
  teamId?: string | null;
  /** assign: null leaves it without an owner. */
  userId?: string | null;
}

export const VALIDATIONS = ['text', 'email', 'phone', 'number'] as const;
export type Validation = (typeof VALIDATIONS)[number];
export const SAVE_TO = ['', 'contact.name', 'contact.email', 'contact.phone', 'attribute'] as const;
export type SaveTo = (typeof SAVE_TO)[number];

/** A condition group in the wire shape of rules ({match, conditions, groups}); the rules module edits it. */
export type ConditionsJson = Record<string, unknown>;

/** What a block is set to; only the fields of its type count. */
export interface NodeData {
  text?: string;
  options?: FlowOption[];
  listButton?: string;
  timeoutMinutes?: number;
  key?: string;
  validate?: Validation;
  saveTo?: SaveTo;
  attribute?: string;
  retry?: string;
  conditions?: ConditionsJson;
  actions?: FlowAction[];
  minutes?: number;
  teamId?: string | null;
  resolve?: boolean;
}

export interface Position {
  x: number;
  y: number;
}

export interface FlowNode {
  id: string;
  type: NodeType;
  position: Position;
  data: NodeData;
}

export interface FlowEdge {
  id: string;
  source: string;
  /** The exit of the source block the arrow leaves from. */
  sourceHandle: string;
  target: string;
}

export interface Graph {
  nodes: FlowNode[];
  edges: FlowEdge[];
}

/** Something that keeps the draft from being published, on a block, one of its exits or the flow. */
export interface Problem {
  nodeId?: string;
  handle?: string;
  code: string;
}

export type FlowStatus = 'draft' | 'published' | 'archived';

export interface FlowSummary {
  id: string;
  name: string;
  description: string;
  status: FlowStatus;
  /** The number of the version that runs; 0 when never published. */
  publishedVersion: number;
  activeRuns: number;
  version: number;
  updatedAt: Date;
}

export interface Flow {
  id: string;
  name: string;
  description: string;
  status: FlowStatus;
  publishedVersion: number;
  version: number;
  graph: Graph;
  problems: Problem[];
  warnings: Problem[];
  createdAt: Date;
  updatedAt: Date;
}

export interface FlowChanges {
  name?: string;
  description?: string;
  graph?: Graph;
}

// Probar (spec 0063 §9): one step of the draft without a conversation.

export type TestState = 'active' | 'completed' | 'handed_off' | 'stopped' | 'failed';

export interface TestRun {
  nodeId?: string;
  waiting?: boolean;
  waitUntil?: string | null;
  retries?: number;
  steps?: number;
  answers?: Record<string, string>;
  state?: TestState;
  reason?: string;
}

export type TestInput =
  | { kind: 'start' }
  | { kind: 'answer'; text?: string; option?: number }
  | { kind: 'timeout' }
  | { kind: 'resume'; condition: boolean };

export interface TestMessage {
  text: string;
  options: FlowOption[];
  listButton: string;
}

export type TestEffectKind = 'actions' | 'saved' | 'handoff' | 'assistant' | 'end';

export interface TestEffect {
  kind: TestEffectKind;
  detail: string;
  teamId: string | null;
  actions: FlowAction[];
}

export interface TestResult {
  run: TestRun;
  visited: string[];
  messages: TestMessage[];
  effects: TestEffect[];
  /** The run paused at the condition block run.nodeId: the person says whether it holds. */
  askCondition: boolean;
}

// Exits: the same handles the server reads (internal/modules/flows/domain/graph.go).

export const HANDLE = {
  next: 'next',
  yes: 'yes',
  no: 'no',
  other: 'other',
  timeout: 'timeout',
  invalid: 'invalid',
} as const;

export interface Exit {
  handle: string;
  /** A required exit must have an arrow to publish; the others are optional. */
  required: boolean;
}

/** The exits of a block, in the order they are drawn. */
export function exits(node: Pick<FlowNode, 'type' | 'data'>): Exit[] {
  switch (node.type) {
    case 'start':
    case 'message':
    case 'action':
    case 'wait':
      return [{ handle: HANDLE.next, required: true }];
    case 'question':
      return [
        ...(node.data.options ?? []).map((o) => ({ handle: o.id, required: true })),
        { handle: HANDLE.other, required: false },
        { handle: HANDLE.timeout, required: false },
      ];
    case 'ask':
      return [
        { handle: HANDLE.next, required: true },
        { handle: HANDLE.invalid, required: false },
        { handle: HANDLE.timeout, required: false },
      ];
    case 'condition':
      return [
        { handle: HANDLE.yes, required: true },
        { handle: HANDLE.no, required: true },
      ];
    default:
      return [];
  }
}

/** Whether arrows may reach the block: nothing goes back to Start. */
export const hasEntry = (type: NodeType) => type !== 'start';

/** A new id that no block (or option) of the list uses, like message-3. */
export function freshId(prefix: string, taken: Iterable<string>): string {
  const used = new Set(taken);
  for (let n = 1; ; n++) {
    const id = `${prefix}-${n}`;
    if (!used.has(id)) return id;
  }
}

/** What a new block of the type starts with. */
export function blankData(type: NodeType, optionIds: Iterable<string> = []): NodeData {
  switch (type) {
    case 'message':
      return { text: '' };
    case 'question': {
      const first = freshId('opt', optionIds);
      const second = freshId('opt', [...optionIds, first]);
      return {
        text: '',
        options: [
          { id: first, title: '' },
          { id: second, title: '' },
        ],
        timeoutMinutes: 0,
      };
    }
    case 'ask':
      return { text: '', key: '', validate: 'text', saveTo: '', timeoutMinutes: 0 };
    case 'condition':
      return { conditions: { match: 'all', conditions: [] } };
    case 'action':
      return { actions: [{ type: 'add_tags', tags: [] }] };
    case 'wait':
      return { minutes: 60 };
    case 'handoff':
      return { text: '', teamId: null };
    case 'end':
      return { resolve: false };
    default:
      return {};
  }
}

/** A flow with only its Start block, which a new flow begins with. */
export function blankGraph(): Graph {
  return { nodes: [{ id: 'start', type: 'start', position: { x: 0, y: 0 }, data: {} }], edges: [] };
}

/** Every option id in the graph, so a new option never repeats one. */
export function optionIds(graph: Graph): string[] {
  return graph.nodes.flatMap((n) => (n.data.options ?? []).map((o) => o.id));
}

/** Adds a block of the type at the position, with a fresh id. */
export function addNode(graph: Graph, type: NodeType, position: Position): { graph: Graph; id: string } {
  const id = freshId(
    type,
    graph.nodes.map((n) => n.id),
  );
  const node: FlowNode = { id, type, position, data: blankData(type, optionIds(graph)) };
  return { graph: { ...graph, nodes: [...graph.nodes, node] }, id };
}

/** Whether a new arrow from the exit of source to target is allowed (one arrow per exit). */
export function canConnect(graph: Graph, source: string, handle: string, target: string): boolean {
  if (source === target) return false;
  const to = graph.nodes.find((n) => n.id === target);
  const from = graph.nodes.find((n) => n.id === source);
  if (!to || !from || !hasEntry(to.type)) return false;
  return exits(from).some((e) => e.handle === handle);
}

/** Adds an arrow, replacing the one the exit had: an exit leads to one block. */
export function connect(graph: Graph, source: string, handle: string, target: string): Graph {
  if (!canConnect(graph, source, handle, target)) return graph;
  const edges = graph.edges.filter((e) => !(e.source === source && e.sourceHandle === handle));
  const id = freshId(
    'e',
    graph.edges.map((e) => e.id),
  );
  return { ...graph, edges: [...edges, { id, source, sourceHandle: handle, target }] };
}

/** Removes blocks (never Start) and arrows, with the arrows of the removed blocks. */
export function remove(graph: Graph, nodeIds: Iterable<string>, edgeIds: Iterable<string> = []): Graph {
  const gone = new Set([...nodeIds].filter((id) => graph.nodes.find((n) => n.id === id)?.type !== 'start'));
  const goneEdges = new Set(edgeIds);
  return {
    nodes: graph.nodes.filter((n) => !gone.has(n.id)),
    edges: graph.edges.filter((e) => !goneEdges.has(e.id) && !gone.has(e.source) && !gone.has(e.target)),
  };
}

/** Changes the data of a block; arrows of exits it no longer has (a removed option) go away. */
export function setData(graph: Graph, nodeId: string, data: NodeData): Graph {
  const nodes = graph.nodes.map((n) => (n.id === nodeId ? { ...n, data } : n));
  const node = nodes.find((n) => n.id === nodeId);
  if (!node) return graph;
  const handles = new Set(exits(node).map((e) => e.handle));
  return { nodes, edges: graph.edges.filter((e) => e.source !== nodeId || handles.has(e.sourceHandle)) };
}

/** Copies a block next to itself with a new id and new option ids; arrows are not copied. */
export function duplicate(graph: Graph, nodeId: string): { graph: Graph; id: string } | null {
  const node = graph.nodes.find((n) => n.id === nodeId);
  if (!node || node.type === 'start') return null;
  const id = freshId(
    node.type,
    graph.nodes.map((n) => n.id),
  );
  const taken = optionIds(graph);
  const options = node.data.options?.map((o) => {
    const fresh = freshId('opt', taken);
    taken.push(fresh);
    return { ...o, id: fresh };
  });
  const data: NodeData = { ...node.data, ...(options ? { options } : {}) };
  const copy: FlowNode = { id, type: node.type, position: { x: node.position.x + 40, y: node.position.y + 40 }, data };
  return { graph: { ...graph, nodes: [...graph.nodes, copy] }, id };
}

export function move(graph: Graph, nodeId: string, position: Position): Graph {
  return { ...graph, nodes: graph.nodes.map((n) => (n.id === nodeId ? { ...n, position } : n)) };
}

/** The problems of one block, and of the flow as a whole (no block). */
export function problemsOf(problems: readonly Problem[], nodeId?: string): Problem[] {
  return problems.filter((p) => (nodeId === undefined ? !p.nodeId : p.nodeId === nodeId));
}

/** Answer keys are letters, digits and underscores, starting with a letter (like the server). */
export const validKey = (k: string) => /^[a-z][a-z0-9_]{0,39}$/.test(k);

/** The keys the blocks save answers under, for {{answers.key}} in texts. */
export function answerKeys(graph: Graph): string[] {
  const keys = graph.nodes.map((n) => n.data.key ?? '').filter((k) => k !== '');
  return [...new Set(keys)];
}

/** Splits minutes into the unit a person reads best. */
export function splitMinutes(m: number): { value: number; unit: 'minutes' | 'hours' | 'days' } {
  if (m > 0 && m % 1440 === 0) return { value: m / 1440, unit: 'days' };
  if (m > 0 && m % 60 === 0) return { value: m / 60, unit: 'hours' };
  return { value: m, unit: 'minutes' };
}

export const UNIT_MINUTES = { minutes: 1, hours: 60, days: 1440 } as const;
export type Unit = keyof typeof UNIT_MINUTES;
