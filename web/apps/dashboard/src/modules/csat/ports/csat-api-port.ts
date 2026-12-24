import type {
  DayRange,
  PublicSurvey,
  Rating,
  Report,
  ReportFilters,
  ResponsePage,
  Settings,
  Survey,
} from '../domain/csat';

/** What the survey screens need from the backend (spec 0042 §7). Every method may throw the module's errors. */
export interface CsatApiPort {
  settings(inboxId: string): Promise<Settings>;
  saveSettings(inboxId: string, s: Settings): Promise<Settings>;
  conversationSurveys(conversationId: string): Promise<Survey[]>;
  report(range: DayRange, filters: ReportFilters): Promise<Report>;
  myReport(range: DayRange): Promise<Report>;
  responses(
    range: DayRange,
    filters: ReportFilters & { rating?: Rating },
    cursor?: string,
    limit?: number,
  ): Promise<ResponsePage>;
  publicSurvey(token: string): Promise<PublicSurvey>;
  answer(token: string, rating: Rating, comment: string): Promise<PublicSurvey>;
}
