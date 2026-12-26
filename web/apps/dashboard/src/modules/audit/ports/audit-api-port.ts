import type { AuditAction, AuditFilter, AuditPage } from '../domain/audit';

/** The audit log of the company (spec 0050): admins only. */
export interface AuditApiPort {
  list(filter: AuditFilter, cursor?: string): Promise<AuditPage>;
  actions(): Promise<AuditAction[]>;
  /** The filtered log as CSV text. */
  exportCsv(filter: AuditFilter): Promise<string>;
}
