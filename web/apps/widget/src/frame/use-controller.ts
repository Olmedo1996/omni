import { createContext } from 'preact';
import { useContext, useEffect, useState } from 'preact/hooks';

import type { Controller, State } from './controller';
import { type MessageKey, translate } from './i18n';

export const ControllerContext = createContext<Controller | null>(null);

/** The controller and its state; the component renders again on every change. */
export function useController(): [Controller, State] {
  const c = useContext(ControllerContext);
  if (!c) throw new Error('useController outside ControllerContext');
  const [, setVersion] = useState(0);
  useEffect(() => c.subscribe(() => setVersion((n) => n + 1)), [c]);
  return [c, c.state];
}

export function useT(): (key: MessageKey, vars?: Record<string, string>) => string {
  const [, s] = useController();
  return (key, vars) => translate(s.locale, key, vars);
}
