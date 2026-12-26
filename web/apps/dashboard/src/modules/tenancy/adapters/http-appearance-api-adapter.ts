import { customFetch } from '@omni/api-client/custom-fetch';

import { type Appearance, DEFAULT_APPEARANCE, isFontSize, isHexColor, isRadius } from '../domain/appearance';
import type { AppearanceApiPort } from '../ports/appearance-api-port';
import { toError } from './http-tenancy-api-adapter';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

function toAppearance(res: Res): Appearance {
  const d = res.data;
  if (typeof d !== 'object' || d === null) throw toError({ ...res, status: 502 });
  const r = d as Record<string, unknown>;
  return {
    primaryColor: typeof r.primary_color === 'string' && isHexColor(r.primary_color) ? r.primary_color : null,
    radius: isRadius(r.radius) ? r.radius : DEFAULT_APPEARANCE.radius,
    fontSize: isFontSize(r.font_size) ? r.font_size : DEFAULT_APPEARANCE.fontSize,
    version: typeof r.version === 'number' ? r.version : 1,
  };
}

// Loaded after the shell, so the look costs nothing of the initial load (ADR-0023).
export class HttpAppearanceApiAdapter implements AppearanceApiPort {
  async get(): Promise<Appearance> {
    const res = await customFetch<Res>('/api/v1/tenant/appearance', { method: 'GET' });
    if (res.status !== 200) throw toError(res);
    return toAppearance(res);
  }

  async update(a: Omit<Appearance, 'version'>, version: number): Promise<Appearance> {
    const res = await customFetch<Res>('/api/v1/tenant/appearance', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ primary_color: a.primaryColor, radius: a.radius, font_size: a.fontSize, version }),
    });
    if (res.status !== 200) throw toError(res);
    return toAppearance(res);
  }
}
