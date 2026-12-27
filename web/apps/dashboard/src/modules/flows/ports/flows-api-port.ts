import type { Flow, FlowChanges, FlowSummary, Graph, TestInput, TestResult, TestRun } from '../domain/flow';

/** The flows of the company and Probar (spec 0063 §7). Admins only. */
export interface FlowsApiPort {
  list(archived: boolean): Promise<FlowSummary[]>;
  get(id: string): Promise<Flow>;
  create(name: string, graph: Graph): Promise<Flow>;
  /** Saves the draft; version is the one the person read. */
  update(id: string, version: number, changes: FlowChanges): Promise<Flow>;
  /** Publishes the draft as a new version; returns the flow and the number published. */
  publish(id: string, version: number): Promise<{ flow: Flow; number: number }>;
  archive(id: string): Promise<Flow>;
  restore(id: string): Promise<Flow>;
  remove(id: string): Promise<void>;
  /** One step of Probar on the graph as it stands; run is what the previous step returned. */
  test(graph: Graph, run: TestRun | null, input: TestInput): Promise<TestResult>;
}
