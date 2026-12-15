import { useTranslation } from 'react-i18next';

import { unresolvedVariables, VARIABLES, type Variable } from '../../domain/variables';

const isVariable = (name: string): name is Variable => (VARIABLES as readonly string[]).includes(name);

/** A variable as people read it: «Email del contacto» for contact.email. */
export function useVariableLabel(): (name: string) => string {
  const { t } = useTranslation();
  return (name) => (isVariable(name) ? t(`replies.variables.${name}`) : name);
}

/** For the composer: the variables still written in a text, as people read them. */
export function useUnresolvedLabels(): (text: string) => string[] {
  const label = useVariableLabel();
  return (text) => unresolvedVariables(text).map(label);
}
