import { Skeleton } from '@omni/ui/components/skeleton';

/** Three rows while a list loads. */
export function Loading() {
  return (
    <div className="flex flex-col gap-2" aria-busy="true">
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className="h-10 w-full" />
      ))}
    </div>
  );
}
