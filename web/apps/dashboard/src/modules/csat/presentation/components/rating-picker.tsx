import { cn } from '@omni/ui/lib/utils';
import { AngryIcon, FrownIcon, LaughIcon, MehIcon, SmileIcon } from 'lucide-react';

import type { Rating } from '../../domain/csat';
import { RATINGS } from '../../domain/csat';

const FACES = { 1: AngryIcon, 2: FrownIcon, 3: MehIcon, 4: SmileIcon, 5: LaughIcon } as const;

interface Props {
  legend: string;
  labels: Record<Rating, string>;
  value: Rating | null;
  onChange: (r: Rating) => void;
  disabled?: boolean;
}

/** Five faces from 1 (very bad) to 5 (excellent), as a radio group: arrows move, Space picks. */
export function RatingPicker({ legend, labels, value, onChange, disabled }: Props) {
  return (
    <fieldset className="flex flex-col gap-2" disabled={disabled}>
      <legend className="mb-2 font-medium text-sm">{legend}</legend>
      <div className="flex justify-between gap-1">
        {RATINGS.map((r) => {
          const Face = FACES[r];
          const checked = value === r;
          return (
            <label
              key={r}
              className={cn(
                'flex w-16 cursor-pointer flex-col items-center gap-1 rounded-lg border p-2 text-xs',
                'has-focus-visible:ring-2 has-focus-visible:ring-ring',
                checked ? 'border-primary bg-primary/10 text-primary' : 'text-muted-foreground hover:bg-muted',
              )}
            >
              <input
                type="radio"
                name="rating"
                value={r}
                checked={checked}
                onChange={() => onChange(r)}
                className="sr-only"
              />
              <Face aria-hidden className="size-7" />
              <span>{labels[r]}</span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}
