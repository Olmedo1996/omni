import type {
  AssistantReport,
  DayRange,
  Dimension,
  Filters,
  Group,
  Live,
  LiveAgent,
  LiveTeam,
  MetricName,
  Series,
  Summary,
  Table,
  ToneReport,
} from '../domain/reports';

/**
 * What the reports screen needs from the backend, one method per endpoint (spec 0033 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface ReportsApiPort {
  live(teamId?: string, inboxId?: string): Promise<Live>;
  liveAgents(teamId?: string, inboxId?: string): Promise<LiveAgent[]>;
  liveTeams(inboxId?: string): Promise<LiveTeam[]>;
  summary(range: DayRange, filters: Filters): Promise<Summary>;
  series(range: DayRange, filters: Filters, metric: MetricName, group: Group): Promise<Series>;
  table(dimension: Dimension, range: DayRange, business: boolean): Promise<Table>;
  me(range: DayRange, business: boolean): Promise<Summary>;
  /** The customer tone of the conversations of a range (spec 0076), narrowed to a team or an inbox. */
  tone(range: DayRange, teamId?: string, inboxId?: string): Promise<ToneReport>;
  /** The AI assistant's attentions of a range (spec 0048), narrowed to a team or an inbox. */
  assistant(range: DayRange, teamId?: string, inboxId?: string): Promise<AssistantReport>;
}
