import type { WebchatInstall, WebchatSettings } from '../domain/webchat';

/**
 * Settings and installation of a web widget inbox (spec 0028 §7). Failures reject with the errors
 * of domain/errors.ts, like the rest of the module.
 */
export interface WebchatApiPort {
  getSettings(inboxId: string): Promise<WebchatSettings>;
  /** Sends every setting with the version it was loaded with; a stale one rejects with VersionConflictError. */
  saveSettings(inboxId: string, settings: WebchatSettings): Promise<WebchatSettings>;
  getInstall(inboxId: string): Promise<WebchatInstall>;
  /** A new identity secret; the previous one keeps working for 24 hours. */
  rotateSecret(inboxId: string): Promise<WebchatInstall>;
}
