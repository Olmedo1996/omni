import type { Appearance } from '../domain/appearance';

/** The company's look (spec 0057 §7). */
export interface AppearanceApiPort {
  get(): Promise<Appearance>;
  /** Saves the whole look if nobody changed it since `version`. */
  update(a: Omit<Appearance, 'version'>, version: number): Promise<Appearance>;
}
