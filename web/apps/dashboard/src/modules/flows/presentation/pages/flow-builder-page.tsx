import '@xyflow/react/dist/base.css';

import { Alert, AlertDescription } from '@omni/ui/components/alert';
import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { Input } from '@omni/ui/components/input';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link, useParams } from '@tanstack/react-router';
import {
  Background,
  BackgroundVariant,
  type Connection,
  Controls,
  type Edge,
  type EdgeChangeset,
  MarkerType,
  MiniMap,
  type NodeChangeset,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
} from '@xyflow/react';
import { ArrowLeftIcon, EllipsisVerticalIcon, PlayIcon, Redo2Icon, Undo2Icon } from 'lucide-react';
import { type DragEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  FlowArchivedError,
  FlowConflictError,
  FlowNotFoundError,
  FlowNotPublishableError,
  FlowValidationError,
} from '../../domain/errors';
import {
  addNode,
  canConnect,
  connect,
  duplicate,
  type Flow,
  type FlowNode,
  type Graph,
  LIMITS,
  NODE_TYPES,
  type NodeData,
  type NodeType,
  type Problem,
  remove,
  setData,
  splitMinutes,
  type TestInput,
  type TestResult,
  type TestRun,
} from '../../domain/flow';
import { type BlockData, type BlockNode, FlowNodeView } from '../components/flow-node';
import { NodePanel } from '../components/node-panel';
import { DRAG_TYPE, Palette } from '../components/palette';
import { EdgePanel, FlowPanel, type ProblemView } from '../components/side-panels';
import { type TestEntry, TestPanel } from '../components/test-panel';
import { useArchiveFlow, useFlow, usePublishFlow, useSaveFlow, useTestFlow } from '../hooks/queries';
import { useChoices } from '../hooks/use-choices';
import { exitsWithArrows, problemsByBlock, takesArrows, testLines, waitsForAnswer } from '../view-models/canvas';
import { useDateText } from '../view-models/dates';

loadLazyTexts();

const NODE_TYPES_MAP = { block: FlowNodeView };
const SAVE_DELAY = 800;
const HISTORY = 50;

type SaveState = 'saved' | 'unsaved' | 'saving' | 'error' | 'conflict';

/** /settings/automations/flows/:flowId (spec 0063 §9): the builder of one flow. */
export function FlowBuilderPage() {
  const { t } = useTranslation();
  useDocumentTitle('flows.title');
  const { flowId } = useParams({ strict: false }) as { flowId: string };
  const flow = useFlow(flowId);
  if (flow.isPending) return <Skeleton className="m-6 h-96" />;
  if (flow.isError) {
    return (
      <div className="p-6">
        <Alert variant="destructive">
          <AlertDescription>
            {flow.error instanceof FlowNotFoundError ? t('flows.builder.notFound') : t('flows.builder.loadError')}
          </AlertDescription>
        </Alert>
      </div>
    );
  }
  return (
    <ReactFlowProvider>
      <Builder key={flow.data.id} initial={flow.data} />
    </ReactFlowProvider>
  );
}

interface Selection {
  nodes: string[];
  edges: string[];
}

function Builder({ initial }: { initial: Flow }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  const choices = useChoices();
  const rf = useReactFlow<BlockNode, Edge>();
  const wrapper = useRef<HTMLDivElement>(null);

  const [graph, setGraph] = useState<Graph>(initial.graph);
  const [name, setName] = useState(initial.name);
  const [description, setDescription] = useState(initial.description);
  const [server, setServer] = useState<Flow>(initial);
  const [problems, setProblems] = useState<Problem[]>(initial.problems);
  const [saveState, setSaveState] = useState<SaveState>('saved');
  const [notice, setNotice] = useState<{ tone: 'ok' | 'error'; text: string } | null>(null);
  const [selection, setSelection] = useState<Selection>({ nodes: [], edges: [] });
  const [dims, setDims] = useState<Record<string, { width: number; height: number }>>({});
  const past = useRef<Graph[]>([]);
  const future = useRef<Graph[]>([]);
  const [, setHistoryTick] = useState(0);
  const dragStart = useRef<Graph | null>(null);

  const archived = server.status === 'archived';
  const readOnly = archived || saveState === 'conflict';

  // Saving: every change waits a moment, then the latest draft goes with the version it read.
  const graphRef = useRef(graph);
  const nameRef = useRef(name);
  const descriptionRef = useRef(description);
  const version = useRef(initial.version);
  const edits = useRef(0);
  const saving = useRef<Promise<void> | null>(null);
  graphRef.current = graph;
  nameRef.current = name;
  descriptionRef.current = description;

  const save = useSaveFlow(initial.id);
  const publish = usePublishFlow(initial.id);
  const archive = useArchiveFlow();
  const testFlow = useTestFlow();

  const flush = useCallback(async (): Promise<void> => {
    while (saving.current) await saving.current;
    if (edits.current === 0) return;
    const sent = edits.current;
    const trimmed = nameRef.current.trim();
    const run = (async () => {
      setSaveState('saving');
      try {
        const f = await save.mutateAsync({
          version: version.current,
          changes: {
            graph: graphRef.current,
            description: descriptionRef.current,
            ...(trimmed ? { name: trimmed.slice(0, LIMITS.name) } : {}),
          },
        });
        version.current = f.version;
        setServer(f);
        setProblems(f.problems);
        edits.current -= sent;
        setSaveState(edits.current > 0 ? 'unsaved' : 'saved');
      } catch (e) {
        setSaveState(e instanceof FlowConflictError ? 'conflict' : 'error');
        if (e instanceof FlowArchivedError) setNotice({ tone: 'error', text: t('flows.errors.archived') });
        else if (e instanceof FlowValidationError) setNotice({ tone: 'error', text: t('flows.builder.saveError') });
        throw e;
      }
    })();
    saving.current = run
      .catch(() => undefined)
      .finally(() => {
        saving.current = null;
      });
    await run;
  }, [save, t]);

  const touch = useCallback(() => {
    edits.current += 1;
    setSaveState('unsaved');
  }, []);

  useEffect(() => {
    if (saveState !== 'unsaved') return;
    const timer = setTimeout(() => void flush().catch(() => undefined), SAVE_DELAY);
    return () => clearTimeout(timer);
  });

  /** A change that undo can take back. */
  const commit = useCallback(
    (next: Graph, before?: Graph) => {
      if (readOnly) return;
      past.current = [...past.current, before ?? graphRef.current].slice(-HISTORY);
      future.current = [];
      setGraph(next);
      setHistoryTick((n) => n + 1);
      touch();
    },
    [readOnly, touch],
  );

  const undo = useCallback(() => {
    const prev = past.current.at(-1);
    if (!prev || readOnly) return;
    past.current = past.current.slice(0, -1);
    future.current = [graphRef.current, ...future.current];
    setGraph(prev);
    setHistoryTick((n) => n + 1);
    touch();
  }, [readOnly, touch]);

  const redo = useCallback(() => {
    const next = future.current[0];
    if (!next || readOnly) return;
    future.current = future.current.slice(1);
    past.current = [...past.current, graphRef.current];
    setGraph(next);
    setHistoryTick((n) => n + 1);
    touch();
  }, [readOnly, touch]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return;
      if (!(e.ctrlKey || e.metaKey)) return;
      const k = e.key.toLowerCase();
      if (k === 'z' && !e.shiftKey) {
        e.preventDefault();
        undo();
      } else if ((k === 'z' && e.shiftKey) || k === 'y') {
        e.preventDefault();
        redo();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [undo, redo]);

  // Probar.
  const [testing, setTesting] = useState(false);
  const [entries, setEntries] = useState<TestEntry[]>([]);
  const [run, setRun] = useState<TestRun | null>(null);
  const [last, setLast] = useState<TestResult | null>(null);
  const [testError, setTestError] = useState<string>();
  const entryId = useRef(0);
  const teams = choices.teams;
  const teamName = useCallback(
    (id: string | null | undefined) => teams.find((x) => x.value === id)?.label ?? '',
    [teams],
  );

  const step = async (input: TestInput, said?: string) => {
    setTestError(undefined);
    const fresh = input.kind === 'start';
    const base = fresh ? [] : entries;
    const mine: TestEntry[] = said ? [{ id: entryId.current++, from: 'you', text: said }] : [];
    setEntries([...base, ...mine]);
    try {
      const r = await testFlow.mutateAsync({ graph: graphRef.current, run: fresh ? null : run, input });
      const lines: TestEntry[] = testLines(r).map((l) => {
        const id = entryId.current++;
        if (l.kind === 'bot') return { id, from: 'bot', text: l.text, options: l.options };
        if (l.kind === 'state')
          return { id, from: 'note', text: t(`flows.test.states.${l.state}`, { reason: l.reason }) };
        const e = l.effect;
        const text =
          e.kind === 'handoff' && e.teamId
            ? t('flows.test.effects.handoffTeam', { team: teamName(e.teamId) })
            : t(`flows.test.effects.${e.kind}`, { detail: e.detail });
        return { id, from: 'note', text };
      });
      setEntries([...base, ...mine, ...lines]);
      setRun(r.run);
      setLast(r);
    } catch {
      setTestError(t('flows.test.error'));
    }
  };
  const testNode = testing && last && last.run.state === 'active' ? last.run.nodeId : undefined;

  // What the canvas draws.
  const byBlock = useMemo(() => problemsByBlock(problems), [problems]);
  const blockName = useCallback((type: NodeType) => t(`flows.blocks.${type}.name`), [t]);
  const exitLabel = useCallback(
    (node: FlowNode, handle: string) => {
      const options = node.data.options ?? [];
      const i = options.findIndex((o) => o.id === handle);
      if (i >= 0) return options[i]?.title.trim() || t('flows.exits.option', { n: i + 1 });
      return (['next', 'yes', 'no', 'other', 'timeout', 'invalid'] as const).includes(handle as 'next')
        ? t(`flows.exits.${handle as 'next'}`)
        : handle;
    },
    [t],
  );
  const problemText = useCallback(
    (node: FlowNode | undefined, p: Problem) => {
      if (p.code === 'exit_missing' && node && p.handle)
        return t('flows.problems.exit_missing', { exit: exitLabel(node, p.handle) });
      const key = `flows.problems.${p.code}`;
      const text = translate(key);
      return text && text !== key ? text : t('flows.problems.unknown');
    },
    [t, translate, exitLabel],
  );

  const summary = useCallback(
    (n: FlowNode): string => {
      const d = n.data;
      const textOr = (s?: string) => (s?.trim() ? s.trim() : t('flows.summary.empty'));
      const time = (m: number) => {
        const s = splitMinutes(m);
        return t(`flows.units.${s.unit}_short`, { count: s.value });
      };
      switch (n.type) {
        case 'start':
          return t('flows.blocks.start.hint');
        case 'message':
        case 'question':
          return textOr(d.text);
        case 'ask':
          return d.saveTo
            ? `${textOr(d.text)}\n${t('flows.summary.saveTo', { target: t(`flows.panel.saveTargets.${d.saveTo === 'attribute' ? 'attribute' : (d.saveTo.split('.')[1] as 'name')}`) })}`
            : textOr(d.text);
        case 'condition': {
          const count = Array.isArray(d.conditions?.conditions) ? d.conditions.conditions.length : 0;
          return count === 0 ? t('flows.summary.noConditions') : t('flows.summary.conditions', { count });
        }
        case 'action':
          return (
            (d.actions ?? []).map((a) => t(`flows.panel.actionTypes.${a.type}`)).join('\n') || t('flows.summary.empty')
          );
        case 'wait':
          return t('flows.summary.wait', { time: time(d.minutes ?? 0) });
        case 'handoff': {
          const team = d.teamId ? t('flows.summary.team', { team: teamName(d.teamId) }) : t('flows.summary.sameTeam');
          return d.text?.trim() ? `${d.text.trim()}\n${team}` : team;
        }
        case 'assistant':
          return t('flows.summary.assistant');
        case 'end':
          return d.resolve ? t('flows.summary.resolve') : t('flows.summary.keep');
      }
    },
    [t, teamName],
  );

  const nodes: BlockNode[] = useMemo(
    () =>
      graph.nodes.map((n) => {
        const own = byBlock.get(n.id) ?? [];
        const data: BlockData = {
          node: n,
          title: blockName(n.type),
          summary: summary(n),
          exits: exitsWithArrows(graph, n).map((e) => ({
            handle: e.handle,
            label: exitLabel(n, e.handle),
            missing: e.required && !e.connected,
          })),
          hasEntry: takesArrows(n),
          entryLabel: t('flows.canvas.entry'),
          exitLabel: t('flows.canvas.handle'),
          problems: own.length,
          problemsLabel: t('flows.canvas.problems', { count: own.length }),
          current: n.id === testNode,
          currentLabel: t('flows.canvas.current'),
        };
        return {
          id: n.id,
          type: 'block' as const,
          position: n.position,
          data,
          selected: selection.nodes.includes(n.id),
          deletable: n.type !== 'start' && !readOnly,
          ...(dims[n.id] ? { measured: dims[n.id] } : {}),
        };
      }),
    [graph, byBlock, selection.nodes, dims, testNode, readOnly, blockName, summary, exitLabel, t],
  );

  const edges: Edge[] = useMemo(
    () =>
      graph.edges.map((e) => ({
        id: e.id,
        source: e.source,
        sourceHandle: e.sourceHandle,
        target: e.target,
        type: 'smoothstep',
        selected: selection.edges.includes(e.id),
        deletable: !readOnly,
        markerEnd: { type: MarkerType.ArrowClosed },
      })),
    [graph.edges, selection.edges, readOnly],
  );

  const onNodesChange = useCallback(
    (changes: NodeChangeset<BlockNode>) => {
      let moved: Graph | null = null;
      let dragEnded = false;
      const removed: string[] = [];
      const select: Record<string, boolean> = {};
      const measured: Record<string, { width: number; height: number }> = {};
      for (const c of changes.toArray()) {
        if (c.type === 'dimensions' && c.dimensions) measured[c.id] = c.dimensions;
        else if (c.type === 'select') select[c.id] = c.selected;
        else if (c.type === 'remove') removed.push(c.id);
        else if (c.type === 'position' && c.position && !readOnly) {
          if (c.dragging && !dragStart.current) dragStart.current = graphRef.current;
          const base: Graph = moved ?? graphRef.current;
          const pos = c.position;
          moved = { ...base, nodes: base.nodes.map((n) => (n.id === c.id ? { ...n, position: pos } : n)) };
          if (!c.dragging) dragEnded = true;
        }
      }
      if (Object.keys(measured).length > 0) setDims((d) => ({ ...d, ...measured }));
      if (Object.keys(select).length > 0) {
        setSelection((s) => {
          const keep = s.nodes.filter((id) => select[id] !== false);
          const add = Object.entries(select)
            .filter(([id, on]) => on && !keep.includes(id))
            .map(([id]) => id);
          return { ...s, nodes: [...keep, ...add] };
        });
      }
      if (moved) {
        if (dragEnded || !dragStart.current) {
          commit(moved, dragStart.current ?? undefined);
          dragStart.current = null;
        } else {
          setGraph(moved);
        }
      }
      if (removed.length > 0) commit(remove(graphRef.current, removed));
    },
    [commit, readOnly],
  );

  const onEdgesChange = useCallback(
    (changes: EdgeChangeset<Edge>) => {
      const removed: string[] = [];
      const select: Record<string, boolean> = {};
      for (const c of changes.toArray()) {
        if (c.type === 'select') select[c.id] = c.selected;
        else if (c.type === 'remove') removed.push(c.id);
      }
      if (Object.keys(select).length > 0) {
        setSelection((s) => {
          const keep = s.edges.filter((id) => select[id] !== false);
          const add = Object.entries(select)
            .filter(([id, on]) => on && !keep.includes(id))
            .map(([id]) => id);
          return { ...s, edges: [...keep, ...add] };
        });
      }
      if (removed.length > 0) commit(remove(graphRef.current, [], removed));
    },
    [commit],
  );

  const onConnect = useCallback(
    (c: Connection) => {
      if (c.source && c.target) commit(connect(graphRef.current, c.source, c.sourceHandle ?? '', c.target));
    },
    [commit],
  );

  const isValidConnection = useCallback(
    (c: Connection | Edge) =>
      !readOnly && !!c.source && !!c.target && canConnect(graphRef.current, c.source, c.sourceHandle ?? '', c.target),
    [readOnly],
  );

  /**
   * Adds a block: where it was dropped, or, from a press in the palette, after the chosen block
   * (joined to its first free exit) or in the middle of the view.
   */
  const add = (type: NodeType, at?: { x: number; y: number }) => {
    if (readOnly) return;
    const g = graphRef.current;
    if (g.nodes.length >= LIMITS.nodes) {
      setNotice({ tone: 'error', text: t('flows.builder.tooMany') });
      return;
    }
    const after = !at && selection.nodes.length === 1 ? g.nodes.find((n) => n.id === selection.nodes[0]) : undefined;
    const free = after ? exitsWithArrows(g, after).findIndex((e) => !e.connected) : -1;
    let position = at;
    if (!position && after) {
      position = { x: after.position.x + 320, y: after.position.y + Math.max(0, free) * 160 };
    } else if (!position) {
      const r = wrapper.current?.getBoundingClientRect();
      const center = r ? { x: r.left + r.width / 2, y: r.top + r.height / 2 } : { x: 0, y: 0 };
      const p = rf.screenToFlowPosition(center);
      const shift = (g.nodes.length % 5) * 24;
      position = { x: p.x - 128 + shift, y: p.y - 60 + shift };
    }
    const out = addNode(g, type, position);
    let next = out.graph;
    const handle = after && free >= 0 ? exitsWithArrows(g, after)[free]?.handle : undefined;
    if (after && handle) next = connect(next, after.id, handle, out.id);
    commit(next);
    setSelection({ nodes: [out.id], edges: [] });
    if (!at) {
      // After a chosen block, center between both, so the block it follows stays in view.
      const from = after?.position ?? position;
      const cx = (from.x + position.x) / 2 + 128;
      const cy = (from.y + position.y) / 2 + 60;
      void rf.setCenter(cx, cy, { zoom: rf.getZoom(), duration: 200 });
    }
  };

  const onDrop = (e: DragEvent) => {
    const type = e.dataTransfer.getData(DRAG_TYPE) as NodeType;
    if (!NODE_TYPES.includes(type)) return;
    e.preventDefault();
    const p = rf.screenToFlowPosition({ x: e.clientX, y: e.clientY });
    add(type, { x: p.x - 128, y: p.y - 30 });
  };

  const goTo = (nodeId: string) => {
    const n = graphRef.current.nodes.find((x) => x.id === nodeId);
    if (!n) return;
    setSelection({ nodes: [nodeId], edges: [] });
    void rf.setCenter(n.position.x + 128, n.position.y + 60, { zoom: 1, duration: 300 });
  };

  const doPublish = async () => {
    setNotice(null);
    try {
      await flush();
      const r = await publish.mutateAsync(version.current);
      version.current = r.flow.version;
      setServer(r.flow);
      setProblems(r.flow.problems);
      setNotice({ tone: 'ok', text: t('flows.builder.published', { number: r.number }) });
    } catch (e) {
      if (e instanceof FlowNotPublishableError) {
        setProblems(e.problems);
        setSelection({ nodes: [], edges: [] });
        setNotice({ tone: 'error', text: t('flows.builder.notPublishable') });
      } else if (e instanceof FlowConflictError) {
        setSaveState('conflict');
      } else {
        setNotice({ tone: 'error', text: t('flows.builder.publishError') });
      }
    }
  };

  const setArchived = async (archivedNow: boolean) => {
    setNotice(null);
    try {
      await flush();
      const f = await archive.mutateAsync({ id: initial.id, archived: archivedNow });
      version.current = f.version;
      setServer(f);
    } catch {
      setNotice({ tone: 'error', text: t('flows.errors.generic') });
    }
  };

  // The right panel: Probar, the chosen block or arrow, or the flow.
  const chosenNode = selection.nodes.length === 1 ? graph.nodes.find((n) => n.id === selection.nodes[0]) : undefined;
  const chosenEdge =
    !chosenNode && selection.edges.length === 1 ? graph.edges.find((e) => e.id === selection.edges[0]) : undefined;
  const nodeTitle = (id: string) => {
    const n = graph.nodes.find((x) => x.id === id);
    return n ? `${blockName(n.type)} · ${summary(n).split('\n')[0]}` : id;
  };
  const views = (list: Problem[]): ProblemView[] =>
    list.map((p, i) => {
      const node = p.nodeId ? graph.nodes.find((n) => n.id === p.nodeId) : undefined;
      return {
        key: `${p.nodeId ?? ''}-${p.handle ?? ''}-${p.code}-${i}`,
        text: problemText(node, p),
        ...(node ? { nodeId: node.id, nodeName: blockName(node.type) } : {}),
      };
    });

  let panel: React.ReactNode;
  if (testing) {
    panel = (
      <TestPanel
        entries={entries}
        started={last !== null}
        waitingAnswer={last !== null && waitsForAnswer(graph, last)}
        canTimeout={last?.run.waiting === true && !last.askCondition}
        askCondition={last?.askCondition === true}
        finished={last !== null && last.run.state !== 'active'}
        busy={testFlow.isPending}
        error={testError}
        onStart={() => void step({ kind: 'start' })}
        onAnswer={(text) => void step({ kind: 'answer', text }, text)}
        onOption={(position) => {
          const options = [...entries].reverse().find((e) => e.from === 'bot')?.options ?? [];
          void step({ kind: 'answer', option: position }, options[position - 1]?.title);
        }}
        onTimeout={() => void step({ kind: 'timeout' })}
        onCondition={(holds) => void step({ kind: 'resume', condition: holds })}
        onClose={() => setTesting(false)}
      />
    );
  } else if (chosenNode) {
    panel = (
      <NodePanel
        key={chosenNode.id}
        node={chosenNode}
        name={blockName(chosenNode.type)}
        problems={(byBlock.get(chosenNode.id) ?? []).map((p) => problemText(chosenNode, p))}
        choices={choices}
        disabled={readOnly}
        ruleLink={
          <Link to="/settings/automations" className="text-sm underline underline-offset-4">
            {t('flows.panel.createRule')}
          </Link>
        }
        onChange={(data: NodeData) => commit(setData(graphRef.current, chosenNode.id, data))}
        onDuplicate={() => {
          const out = duplicate(graphRef.current, chosenNode.id);
          if (out) {
            commit(out.graph);
            setSelection({ nodes: [out.id], edges: [] });
          }
        }}
        onRemove={() => {
          commit(remove(graphRef.current, [chosenNode.id]));
          setSelection({ nodes: [], edges: [] });
        }}
        onClose={() => setSelection({ nodes: [], edges: [] })}
      />
    );
  } else if (chosenEdge) {
    const from = graph.nodes.find((n) => n.id === chosenEdge.source);
    panel = (
      <EdgePanel
        from={`${nodeTitle(chosenEdge.source)} → ${from ? exitLabel(from, chosenEdge.sourceHandle) : chosenEdge.sourceHandle}`}
        to={nodeTitle(chosenEdge.target)}
        disabled={readOnly}
        onRemove={() => {
          commit(remove(graphRef.current, [], [chosenEdge.id]));
          setSelection({ nodes: [], edges: [] });
        }}
        onClose={() => setSelection({ nodes: [], edges: [] })}
      />
    );
  } else {
    panel = (
      <FlowPanel
        description={description}
        problems={views(problems)}
        warnings={views(server.warnings)}
        disabled={readOnly}
        onDescription={(v) => {
          setDescription(v);
          touch();
        }}
        onGoTo={goTo}
      />
    );
  }

  const saveText =
    saveState === 'saving'
      ? t('flows.builder.saving')
      : saveState === 'unsaved'
        ? t('flows.builder.unsaved')
        : saveState === 'error'
          ? t('flows.builder.saveError')
          : saveState === 'conflict'
            ? ''
            : t('flows.builder.saved');
  const status =
    server.status === 'archived'
      ? t('flows.status.archived')
      : server.status === 'published'
        ? t('flows.status.published', { version: server.publishedVersion })
        : t('flows.status.draft');

  const names = Object.fromEntries(NODE_TYPES.map((x) => [x, t(`flows.blocks.${x}.name`)])) as Record<NodeType, string>;
  const hints = Object.fromEntries(NODE_TYPES.map((x) => [x, t(`flows.blocks.${x}.hint`)])) as Record<NodeType, string>;

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="flow-builder">
      <header className="flex flex-wrap items-center gap-2 border-b px-4 py-2">
        <Button asChild variant="ghost" size="icon" aria-label={t('flows.builder.back')}>
          <Link to="/settings/automations" search={{ tab: 'flows' }}>
            <ArrowLeftIcon aria-hidden="true" />
          </Link>
        </Button>
        <h1 className="sr-only">{name || t('flows.title')}</h1>
        <Input
          aria-label={t('flows.builder.name')}
          className="h-8 w-64 font-medium"
          value={name}
          maxLength={LIMITS.name}
          disabled={readOnly}
          onChange={(e) => {
            setName(e.target.value);
            touch();
          }}
        />
        <Badge variant={server.status === 'published' ? 'default' : 'secondary'} data-testid="flow-status">
          {status}
        </Badge>
        <span className="text-xs text-muted-foreground" aria-live="polite" data-testid="flow-save-state">
          {saveText}
        </span>
        <span className="sr-only">{date(server.updatedAt)}</span>
        <div className="ml-auto flex items-center gap-1">
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('flows.builder.undo')}
            disabled={readOnly || past.current.length === 0}
            onClick={undo}
          >
            <Undo2Icon aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            aria-label={t('flows.builder.redo')}
            disabled={readOnly || future.current.length === 0}
            onClick={redo}
          >
            <Redo2Icon aria-hidden="true" />
          </Button>
          <Button
            type="button"
            variant={testing ? 'secondary' : 'outline'}
            aria-pressed={testing}
            onClick={() => setTesting((x) => !x)}
          >
            <PlayIcon aria-hidden="true" />
            {t('flows.builder.test')}
          </Button>
          <Button type="button" disabled={readOnly || publish.isPending} onClick={() => void doPublish()}>
            {publish.isPending ? t('flows.builder.publishing') : t('flows.builder.publish')}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon" aria-label={t('flows.builder.menu')}>
                <EllipsisVerticalIcon aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {archived ? (
                <DropdownMenuItem onSelect={() => void setArchived(false)}>
                  {t('flows.builder.restore')}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem onSelect={() => void setArchived(true)}>
                  {t('flows.builder.archive')}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </header>
      {saveState === 'conflict' ? (
        <Alert variant="destructive" className="rounded-none border-x-0 border-t-0">
          <AlertDescription className="flex flex-wrap items-center gap-2">
            {t('flows.builder.conflict')}
            <Button type="button" size="sm" variant="outline" onClick={() => window.location.reload()}>
              {t('flows.builder.reload')}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      {archived ? (
        <Alert className="rounded-none border-x-0 border-t-0">
          <AlertDescription className="flex flex-wrap items-center gap-2">
            {t('flows.builder.archived')}
            <Button type="button" size="sm" variant="outline" onClick={() => void setArchived(false)}>
              {t('flows.builder.restore')}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      {notice ? (
        <div
          role={notice.tone === 'error' ? 'alert' : 'status'}
          className={`border-b px-4 py-2 text-sm ${notice.tone === 'error' ? 'text-destructive' : 'text-foreground'}`}
          data-testid="flow-notice"
        >
          {notice.text}
        </div>
      ) : null}
      <div className="flex min-h-0 flex-1">
        <Palette
          title={t('flows.palette.title')}
          hint={t('flows.palette.hint')}
          names={names}
          hints={hints}
          addLabel={(n) => t('flows.palette.add', { name: n })}
          disabled={readOnly}
          onAdd={(type) => add(type)}
        />
        {/* biome-ignore lint/a11y/noStaticElementInteractions: the drop target of the palette; the palette's buttons add blocks by keyboard */}
        <div
          ref={wrapper}
          className="relative min-w-0 flex-1"
          onDragOver={(e) => {
            if (e.dataTransfer.types.includes(DRAG_TYPE)) {
              e.preventDefault();
              e.dataTransfer.dropEffect = 'move';
            }
          }}
          onDrop={onDrop}
        >
          <ReactFlow<BlockNode, Edge>
            nodes={nodes}
            edges={edges}
            nodeTypes={NODE_TYPES_MAP}
            onNodesChange={onNodesChange}
            onEdgesChange={onEdgesChange}
            onConnect={onConnect}
            isValidConnection={isValidConnection}
            onPaneClick={() => setSelection({ nodes: [], edges: [] })}
            nodesDraggable={!readOnly}
            nodesConnectable={!readOnly}
            deleteKeyCode={readOnly ? null : ['Delete', 'Backspace']}
            fitView
            fitViewOptions={{ maxZoom: 1 }}
            minZoom={0.2}
            maxZoom={2}
            snapToGrid
            snapGrid={[8, 8]}
            aria-label={t('flows.canvas.label')}
            ariaLabelConfig={{
              'controls.ariaLabel': t('flows.canvas.controls'),
              'controls.zoomIn.ariaLabel': t('flows.canvas.zoomIn'),
              'controls.zoomOut.ariaLabel': t('flows.canvas.zoomOut'),
              'controls.fitView.ariaLabel': t('flows.canvas.fitView'),
              'controls.interactive.ariaLabel': t('flows.canvas.interactive'),
              'minimap.ariaLabel': t('flows.canvas.minimap'),
              'handle.ariaLabel': t('flows.canvas.handle'),
              'node.a11yDescription.default': t('flows.canvas.nodeHelp'),
              'node.a11yDescription.keyboardDisabled': t('flows.canvas.nodeHelp'),
              'node.a11yDescription.ariaLiveMessage': ({ x, y }) => t('flows.canvas.moved', { x, y }),
              'edge.a11yDescription.default': t('flows.canvas.edgeHelp'),
            }}
          >
            <Background variant={BackgroundVariant.Dots} gap={16} size={1} />
            <Controls showInteractive={false} />
            <MiniMap pannable zoomable className="!bg-card" />
          </ReactFlow>
        </div>
        <aside
          className="flex w-96 shrink-0 flex-col overflow-y-auto border-l p-4"
          aria-label={t('flows.panel.flowTitle')}
        >
          {panel}
        </aside>
      </div>
    </div>
  );
}
