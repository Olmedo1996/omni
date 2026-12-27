import type { DragEvent } from 'react';

import { type NodeType, PALETTE } from '../../domain/flow';
import { BlockIcon } from './block-icon';

/** What the canvas reads from a block dragged out of the palette. */
export const DRAG_TYPE = 'application/x-omni-flow-block';

/** The blocks a person can add: drag one onto the canvas, or press it to add it in view. */
export function Palette({
  title,
  hint,
  names,
  hints,
  addLabel,
  disabled,
  onAdd,
}: {
  title: string;
  hint: string;
  names: Record<NodeType, string>;
  hints: Record<NodeType, string>;
  addLabel: (name: string) => string;
  disabled: boolean;
  onAdd: (type: NodeType) => void;
}) {
  const start = (e: DragEvent, type: NodeType) => {
    e.dataTransfer.setData(DRAG_TYPE, type);
    e.dataTransfer.effectAllowed = 'move';
  };
  return (
    <aside className="flex w-60 shrink-0 flex-col gap-2 overflow-y-auto border-r p-3" aria-label={title}>
      <h2 className="text-sm font-medium">{title}</h2>
      <p className="text-xs text-muted-foreground">{hint}</p>
      <ul className="flex flex-col gap-1.5">
        {PALETTE.map((type) => (
          <li key={type}>
            <button
              type="button"
              draggable={!disabled}
              disabled={disabled}
              onDragStart={(e) => start(e, type)}
              onClick={() => onAdd(type)}
              aria-label={addLabel(names[type])}
              data-testid={`palette-${type}`}
              className="flex w-full cursor-grab items-start gap-2 rounded-md border bg-card p-2 text-left hover:bg-accent focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <span className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-md bg-muted">
                <BlockIcon type={type} className="size-3.5" />
              </span>
              <span className="flex min-w-0 flex-col">
                <span className="text-sm font-medium">{names[type]}</span>
                <span className="text-xs text-muted-foreground">{hints[type]}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </aside>
  );
}
