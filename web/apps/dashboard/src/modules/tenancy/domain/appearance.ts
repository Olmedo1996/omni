// The look a company gives Omni (spec 0057 §5). Omni stores one colour and two steps; every other
// colour comes from that one here, in OKLCH, with the same hue. Pure: it is tested on its own.

export const RADII = ['square', 'soft', 'medium', 'round'] as const;
export const FONT_SIZES = ['small', 'normal', 'large'] as const;
export type Radius = (typeof RADII)[number];
export type FontSize = (typeof FONT_SIZES)[number];

export interface Appearance {
  /** `#rrggbb`; null is Omni's own violet. */
  primaryColor: string | null;
  radius: Radius;
  fontSize: FontSize;
  version: number;
  /** Where each image is served, or null without one (part 3). Not part of a save. */
  images?: Images;
}

export const IMAGE_KINDS = ['logo_light', 'logo_dark', 'favicon'] as const;
export type ImageKind = (typeof IMAGE_KINDS)[number];
export type Images = Record<ImageKind, string | null>;
export const NO_IMAGES: Images = { logo_light: null, logo_dark: null, favicon: null };

/** The largest image the server takes, and the types it takes (never SVG). */
export const MAX_IMAGE_BYTES = 512 * 1024;
export const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'] as const;

/** The logo for the theme in use: the other one when only that one exists. */
export function logoFor(images: Images | undefined, dark: boolean): string | null {
  if (!images) return null;
  return dark ? (images.logo_dark ?? images.logo_light) : (images.logo_light ?? images.logo_dark);
}

/** What a save of the look carries. */
export type Look = Pick<Appearance, 'primaryColor' | 'radius' | 'fontSize'>;

export const DEFAULT_APPEARANCE: Look = {
  primaryColor: null,
  radius: 'medium',
  fontSize: 'normal',
};

export const isRadius = (v: unknown): v is Radius => typeof v === 'string' && (RADII as readonly string[]).includes(v);
export const isFontSize = (v: unknown): v is FontSize =>
  typeof v === 'string' && (FONT_SIZES as readonly string[]).includes(v);
export const isHexColor = (v: string) => /^#[0-9a-f]{6}$/i.test(v);

const RADIUS_REM: Record<Radius, string> = { square: '0.25rem', soft: '0.5rem', medium: '0.75rem', round: '1rem' };
// The root size the rem of every text follow: 15, 16 and 17 px.
const ROOT_SIZE: Record<FontSize, string> = { small: '93.75%', normal: '100%', large: '106.25%' };

const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);

function channels(hex: string): [number, number, number] {
  const n = Number.parseInt(hex.slice(1), 16);
  return [toLinear(((n >> 16) & 255) / 255), toLinear(((n >> 8) & 255) / 255), toLinear((n & 255) / 255)];
}

/** WCAG contrast between two `#rrggbb` colours. */
export function contrast(a: string, b: string): number {
  const lum = (hex: string) => {
    const [r, g, bl] = channels(hex);
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [x, y] = [lum(a), lum(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** Lightness, chroma and hue (degrees) of a `#rrggbb` colour. */
export function toOklch(hex: string): { l: number; c: number; h: number } {
  const [r, g, b] = channels(hex);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  const h = (Math.atan2(B, A) * 180) / Math.PI;
  return { l: L, c: Math.hypot(A, B), h: h < 0 ? h + 360 : h };
}

const WHITE = '#fafafa';
const INK = 'oklch(0.145 0 0)';

/** The text on the primary colour: white when it reads well (4.5:1), else ink. */
export function textOnPrimary(hex: string): 'light' | 'dark' {
  return contrast(hex, WHITE) >= 4.5 ? 'light' : 'dark';
}

const ok = (l: number, c: number, h: number) => `oklch(${l.toFixed(3)} ${c.toFixed(3)} ${h.toFixed(1)})`;

export type Vars = Record<`--${string}`, string>;

/** The CSS variables of a look, for the light and the dark theme. Empty for Omni's own. */
export function themeVars(a: Look): { light: Vars; dark: Vars } {
  const light: Vars = {};
  const dark: Vars = {};
  if (a.radius !== 'medium') light['--radius'] = RADIUS_REM[a.radius];
  if (a.primaryColor && isHexColor(a.primaryColor)) {
    const hex = a.primaryColor.toLowerCase();
    const { l, c, h } = toOklch(hex);
    Object.assign(light, {
      '--primary': hex,
      '--primary-foreground': textOnPrimary(hex) === 'light' ? 'oklch(0.985 0 0)' : INK,
      // Dark text on a light brand colour: hover lightens it, so the contrast never drops.
      ...(textOnPrimary(hex) === 'light'
        ? {}
        : { '--primary-hover': 'color-mix(in oklab, var(--primary) 88%, white)' }),
      '--ring': ok(Math.min(l + 0.06, 0.8), Math.min(c, 0.18), h),
      '--accent': ok(0.95, Math.min(c, 0.03), h),
      '--accent-foreground': ok(0.45, Math.min(c, 0.16), h),
      '--secondary': ok(0.96, Math.min(c, 0.015), h),
      '--secondary-foreground': ok(0.38, Math.min(c, 0.12), h),
      '--canvas': ok(0.97, Math.min(c, 0.006), h),
    });
    Object.assign(dark, {
      '--primary': ok(0.78, Math.min(c, 0.12), h),
      '--primary-foreground': INK,
      '--ring': ok(0.78, Math.min(c, 0.12), h),
      '--accent': ok(0.3, Math.min(c, 0.06), h),
      '--accent-foreground': ok(0.9, Math.min(c, 0.05), h),
      '--secondary': ok(0.28, Math.min(c, 0.03), h),
      '--secondary-foreground': ok(0.9, Math.min(c, 0.05), h),
      '--canvas': ok(0.12, Math.min(c, 0.006), h),
    });
  }
  return { light, dark };
}

const block = (selector: string, vars: Vars) => {
  const lines = Object.entries(vars).map(([k, v]) => `${k}:${v};`);
  return lines.length ? `${selector}{${lines.join('')}}` : '';
};

/** The style sheet of a look: nothing for Omni's own, so its tokens stay as they are. */
export function themeCss(a: Look): string {
  const { light, dark } = themeVars(a);
  const root = a.fontSize === 'normal' ? '' : `html{font-size:${ROOT_SIZE[a.fontSize]};}`;
  return root + block(':root', light) + block('.dark', dark);
}
