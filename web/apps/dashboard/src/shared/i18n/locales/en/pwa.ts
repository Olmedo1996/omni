import type { Translation } from '../../translation';
import type { pwa as es } from '../es/pwa';

export const pwa = {
  install: 'Install Omni',
  iosTitle: 'Install Omni on this device',
  iosSteps: 'Tap Share, then "Add to Home Screen".',
  update: 'A new version of Omni is available.',
  reload: 'Reload',
} satisfies Translation<typeof es>;
