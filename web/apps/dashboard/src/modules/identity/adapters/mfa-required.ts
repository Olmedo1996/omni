import { setMfaEnrollmentRequiredHandler } from '@omni/api-client/custom-fetch';

/** Where the person sets two-step sign-in up when a company requires it. */
export const MFA_SETUP_PATH = '/settings/profile';

/**
 * When the active company requires two-step sign-in and this person has none, every request on
 * the company answers 403 mfa_enrollment_required (spec 0036 §4). This sends the browser to the
 * profile, from whichever screen asked, once; on the profile itself it does nothing, so the page
 * can set it up while the company's requests keep failing.
 */
export function installMfaRequiredRedirect(
  go: (url: string) => void = (url) => window.location.assign(url),
  here: () => string = () => window.location.pathname,
): void {
  let sent = false;
  setMfaEnrollmentRequiredHandler(() => {
    if (sent || here() === MFA_SETUP_PATH) return;
    sent = true;
    go(`${MFA_SETUP_PATH}?mfa=required`);
  });
}
