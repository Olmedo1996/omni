/** Whether this browser can use passkeys at all (WebAuthn, spec 0046). */
export const passkeysSupported = () =>
  typeof window !== 'undefined' && typeof window.PublicKeyCredential === 'function' && !!navigator.credentials;
