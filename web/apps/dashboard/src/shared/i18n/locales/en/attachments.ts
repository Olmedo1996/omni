// Attachment and location texts (spec 0029): they load with the inbox, see ../../lazy-texts.ts.
import type { Translation } from '../../translation';
import type { attachments as es } from '../es/attachments';

export const attachments = {
  files: {
    uploading: 'Uploading {{name}}…',
    uploaded: '{{name}} is ready to send.',
    remove: 'Remove {{name}}',
    unsupported: 'This channel cannot send this file. Remove it to send.',
    tooLarge: '{{names}} was not attached: it is over the {{max}} limit.',
    tooMany: 'A message carries up to 10 files; {{count}} were left out.',
    downloading: 'Downloading file…',
    download: 'Download {{name}}',
    open: 'View {{name}} larger',
    retry: 'Retry',
    loadFailed: 'Could not load {{name}}.',
    failed: {
      too_large: 'The file is larger than Omni accepts and was not downloaded.',
      type_not_allowed: 'This kind of file is not allowed and was not downloaded.',
      unavailable: 'The file could not be downloaded. Ask the customer to send it again.',
    },
    notAccepted: {
      image: 'The customer sent an image and this inbox does not accept them.',
      audio: 'The customer sent an audio and this inbox does not accept them.',
      video: 'The customer sent a video and this inbox does not accept them.',
      document: 'The customer sent a document and this inbox does not accept them.',
      archive: 'The customer sent a compressed file and this inbox does not accept them.',
    },
    changeKinds: 'Change the files it accepts',
    viewer: 'Image {{index}} of {{total}}',
    previous: 'Previous image',
    next: 'Next image',
    close: 'Close',
  },
  inboxKinds: {
    legend: 'Files it accepts from customers',
    hint: 'Others are not downloaded: the conversation notes that one arrived. Your team can send any kind.',
    kinds: {
      image: 'Images',
      audio: 'Audio',
      video: 'Video',
      document: 'Documents (PDF, Word, Excel, text)',
      archive: 'Archives (ZIP)',
    },
  },
  location: {
    map: 'Map of {{place}}',
    coordinates: '{{latitude}}, {{longitude}}',
    openOsm: 'Open in OpenStreetMap',
    openGoogle: 'Open in Google Maps',
    attribution: '© OpenStreetMap',
  },
} satisfies Translation<typeof es>;
