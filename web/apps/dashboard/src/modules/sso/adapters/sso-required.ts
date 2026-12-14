import { setSsoRequiredHandler } from '@omni/api-client/custom-fetch';

import { isOwnSignInUrl } from '../domain/sso';

/**
 * When a company requires its own provider and this session was not opened by it, every
 * request on the company answers 403 sso_required with the company's sign-in page
 * (spec 0022 §5.5). This sends the browser there, from whichever screen asked; a URL that is
 * not one of our sign-in pages is ignored.
 */
export function installSsoRequiredRedirect(go: (url: string) => void = (url) => window.location.assign(url)): void {
  let sent = false;
  setSsoRequiredHandler((url) => {
    // Several queries fail at once: one navigation is enough.
    if (sent || !isOwnSignInUrl(url)) return;
    sent = true;
    go(url);
  });
}
