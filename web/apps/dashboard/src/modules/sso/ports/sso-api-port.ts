import type {
  Domain,
  MyLink,
  Provider,
  ProviderCheck,
  ProviderFields,
  ProviderList,
  ProviderStatus,
  Settings,
  SettingsFields,
  TenantLogin,
} from '../domain/sso';

/**
 * What the sign-in screens need from the backend, one method per endpoint (spec 0022 §5).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
export interface SsoApiPort {
  /** The company of an email's domain and its providers; an unknown domain has none. */
  discover(email: string): Promise<TenantLogin>;
  tenantLogin(tenantId: string): Promise<TenantLogin>;

  getSettings(): Promise<Settings>;
  updateSettings(fields: SettingsFields, version: number): Promise<Settings>;

  listProviders(): Promise<ProviderList>;
  createProvider(fields: ProviderFields): Promise<Provider>;
  updateProvider(id: string, fields: Partial<ProviderFields>, version: number): Promise<Provider>;
  setProviderStatus(id: string, status: ProviderStatus, version: number): Promise<Provider>;
  deleteProvider(id: string, version: number): Promise<void>;
  checkProvider(id: string): Promise<ProviderCheck>;
  /** Starts a test sign-in: the URL of the provider the browser opens. */
  startProviderTest(id: string): Promise<string>;

  listDomains(): Promise<Domain[]>;
  addDomain(domain: string): Promise<Domain>;
  verifyDomain(id: string): Promise<Domain>;
  deleteDomain(id: string): Promise<void>;

  listMyLinks(): Promise<MyLink[]>;
  /** Starts linking the person's account: the URL of the provider the browser opens. */
  startLink(providerId: string): Promise<string>;
}
