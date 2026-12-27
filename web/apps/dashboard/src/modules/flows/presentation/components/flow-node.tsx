import { cn } from '@omni/ui/lib/utils';
import { Handle, type Node, type NodeProps, Position, useUpdateNodeInternals } from '@xyflow/react';
import { CircleAlertIcon } from 'lucide-react';
import { useEffect } from 'react';

import type { FlowNode } from '../../domain/flow';
import { BlockIcon } from './block-icon';

export interface ExitView {
  handle: string;
  label: string;
  /** Without an arrow, a required exit keeps the flow from being published. */
  missing: boolean;
}

/** What the builder shows of a block on the canvas; the page fills it in, translated. */
export type BlockData = {
  node: FlowNode;
  title: string;
  summary: string;
  exits: ExitView[];
  hasEntry: boolean;
  entryLabel: string;
  exitLabel: string;
  problems: number;
  problemsLabel: string;
  /** Probar stands on this block. */
  current: boolean;
  currentLabel: string;
};

export type BlockNode = Node<BlockData, 'block'>;

/** One block of the flow: its name, a summary of its settings and one handle per exit. */
export function FlowNodeView({ id, data, selected }: NodeProps<BlockNode>) {
  const update = useUpdateNodeInternals();
  const handles = data.exits.map((e) => e.handle).join('|');
  // The exits of a question follow its options: the canvas measures the handles again.
  useEffect(() => {
    void handles;
    update(id);
  }, [id, handles, update]);
  return (
    <div
      className={cn(
        'w-64 rounded-lg border bg-card text-card-foreground shadow-sm transition-shadow',
        data.problems > 0 && 'border-destructive',
        selected && 'ring-2 ring-ring',
        data.current && 'ring-2 ring-primary ring-offset-2 ring-offset-background',
      )}
      data-testid={`flow-node-${id}`}
      data-current={data.current ? 'true' : undefined}
    >
      {data.hasEntry ? (
        <Handle
          type="target"
          position={Position.Left}
          aria-label={data.entryLabel}
          className="!size-3 !border-2 !border-background !bg-muted-foreground"
        />
      ) : null}
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-muted text-foreground">
          <BlockIcon type={data.node.type} className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{data.title}</span>
        {data.problems > 0 ? (
          <span className="flex items-center gap-1 text-xs text-destructive" title={data.problemsLabel}>
            <CircleAlertIcon aria-hidden="true" className="size-3.5" />
            <span className="sr-only">{data.problemsLabel}</span>
            <span aria-hidden="true">{data.problems}</span>
          </span>
        ) : null}
      </div>
      <p className="line-clamp-3 whitespace-pre-line break-words px-3 py-2 text-xs text-muted-foreground">
        {data.summary}
      </p>
      {data.current ? <p className="sr-only">{data.currentLabel}</p> : null}
      {data.exits.length > 0 ? (
        <ul className="flex flex-col border-t py-1">
          {data.exits.map((e) => (
            <li key={e.handle} className="relative flex items-center justify-end px-3 py-1 text-xs">
              <span className={cn('truncate', e.missing && 'text-destructive')}>{e.label}</span>
              <Handle
                type="source"
                id={e.handle}
                position={Position.Right}
                aria-label={`${data.exitLabel}: ${e.label}`}
                className={cn('!size-3 !border-2 !border-background', e.missing ? '!bg-destructive' : '!bg-primary')}
              />
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}
