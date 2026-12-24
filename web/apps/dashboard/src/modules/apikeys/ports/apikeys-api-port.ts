import type { ApiKey, NewKey } from '../domain/apikeys';

/** What the API keys screen needs from the backend (spec 0043 §7). */
export interface ApiKeysApiPort {
  list(): Promise<ApiKey[]>;
  create(k: NewKey): Promise<{ key: ApiKey; secret: string }>;
  revoke(id: string): Promise<void>;
}
