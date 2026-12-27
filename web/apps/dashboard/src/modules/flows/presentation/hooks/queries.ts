import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Flow, FlowChanges, Graph, TestInput, TestRun } from '../../domain/flow';

/** Every query of flows hangs from here. */
export const FLOWS_KEY = ['flows'] as const;

export function useFlows(archived = false) {
  const c = useContainer();
  return useQuery({
    queryKey: [...FLOWS_KEY, 'list', archived],
    queryFn: () => c.flows.list(archived),
    staleTime: 15_000,
  });
}

/** The published flows a rule may start (spec 0063 §9). */
export function usePublishedFlows() {
  const flows = useFlows(false);
  return { ...flows, data: flows.data?.filter((f) => f.status === 'published') };
}

export function useFlow(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...FLOWS_KEY, 'detail', id],
    queryFn: () => c.flows.get(id),
    retry: false,
    // The builder owns the draft while it is open: no refetch on focus over unsaved edits.
    refetchOnWindowFocus: false,
  });
}

function useSetFlow() {
  const qc = useQueryClient();
  return (flow: Flow) => {
    qc.setQueryData([...FLOWS_KEY, 'detail', flow.id], flow);
    void qc.invalidateQueries({ queryKey: [...FLOWS_KEY, 'list'] });
  };
}

export function useCreateFlow() {
  const c = useContainer();
  const set = useSetFlow();
  return useMutation({
    mutationFn: ({ name, graph }: { name: string; graph: Graph }) => c.flows.create(name, graph),
    onSuccess: set,
  });
}

export function useSaveFlow(id: string) {
  const c = useContainer();
  const set = useSetFlow();
  return useMutation({
    mutationFn: ({ version, changes }: { version: number; changes: FlowChanges }) =>
      c.flows.update(id, version, changes),
    onSuccess: set,
  });
}

export function usePublishFlow(id: string) {
  const c = useContainer();
  const set = useSetFlow();
  return useMutation({
    mutationFn: (version: number) => c.flows.publish(id, version),
    onSuccess: (r) => set(r.flow),
  });
}

export function useArchiveFlow() {
  const c = useContainer();
  const set = useSetFlow();
  return useMutation({
    mutationFn: ({ id, archived }: { id: string; archived: boolean }) =>
      archived ? c.flows.archive(id) : c.flows.restore(id),
    onSuccess: set,
  });
}

export function useDeleteFlow() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.flows.remove(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: [...FLOWS_KEY, 'list'] }),
  });
}

export function useTestFlow() {
  const c = useContainer();
  return useMutation({
    mutationFn: ({ graph, run, input }: { graph: Graph; run: TestRun | null; input: TestInput }) =>
      c.flows.test(graph, run, input),
  });
}
