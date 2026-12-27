import type { Appearance, ImageKind, Look } from '../domain/appearance';

/** The company's look (spec 0057 §7). */
export interface AppearanceApiPort {
  get(): Promise<Appearance>;
  /** Saves the whole look if nobody changed it since `version`. */
  update(a: Look, version: number): Promise<Appearance>;
  /** Puts one image (PNG, JPEG or WebP up to 512 KB), or removes it with null. */
  setImage(kind: ImageKind, file: File | null): Promise<Appearance>;
}
