import { describe, expect, it } from 'vitest';

import { contrast, DEFAULT_APPEARANCE, logoFor, textOnPrimary, themeCss, themeVars, toOklch } from './appearance';

describe('company look (spec 0057 §5)', () => {
  it('leaves Omni its own theme', () => {
    expect(themeCss(DEFAULT_APPEARANCE)).toBe('');
  });

  it('reads a colour as OKLCH', () => {
    const { l, c, h } = toOklch('#6e62cd');
    expect(l).toBeCloseTo(0.56, 2);
    expect(c).toBeCloseTo(0.16, 2);
    expect(h).toBeCloseTo(285, 0);
  });

  it('puts white on a dark colour and ink on a light one', () => {
    expect(textOnPrimary('#6e62cd')).toBe('light');
    expect(textOnPrimary('#f6c453')).toBe('dark');
    expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 0);
  });

  it('makes every colour from the one chosen, for both themes', () => {
    const { light, dark } = themeVars({ primaryColor: '#0F8A7E', radius: 'round', fontSize: 'large' });
    expect(light['--primary']).toBe('#0f8a7e');
    expect(light['--radius']).toBe('1rem');
    expect(light['--accent']).toMatch(/^oklch\(0\.950 /);
    expect(dark['--primary']).toMatch(/^oklch\(0\.780 /);
    const css = themeCss({ primaryColor: '#0f8a7e', radius: 'round', fontSize: 'large' });
    expect(css.startsWith('html{font-size:106.25%;}:root{')).toBe(true);
    expect(css).toContain('.dark{--primary:oklch(0.780');
  });

  it('lightens a light colour on hover and leaves a dark one to the theme, so a hovered button keeps its contrast', () => {
    expect(themeVars({ ...DEFAULT_APPEARANCE, primaryColor: '#f6c453' }).light['--primary-hover']).toBe(
      'color-mix(in oklab, var(--primary) 88%, white)',
    );
    // Dark colours darken on hover, which the default of the theme already does.
    expect(themeVars({ ...DEFAULT_APPEARANCE, primaryColor: '#6e62cd' }).light['--primary-hover']).toBeUndefined();
  });

  it('shows the logo of the theme, or the other one when there is only that one', () => {
    const both = { logo_light: '/l', logo_dark: '/d', favicon: null };
    expect(logoFor(both, true)).toBe('/d');
    expect(logoFor({ ...both, logo_dark: null }, true)).toBe('/l');
    expect(logoFor({ ...both, logo_light: null }, false)).toBe('/d');
    expect(logoFor(undefined, false)).toBeNull();
  });
});
