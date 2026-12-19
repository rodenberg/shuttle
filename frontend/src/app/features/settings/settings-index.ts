import type { SettingsSection } from './settings-sections';

/** A setting the search can find. */
export interface IndexedSetting {
  /** Its label, in English, as its page shows it. */
  label: string;
  hint?: string;
  /** The name of the tab it is on, for pages with tabs. */
  tab?: string;
}

/**
 * The settings of each page with the texts their page shows: a page not on
 * screen cannot be searched, so the labels are listed here.
 */
export const SETTINGS_INDEX: Partial<Record<SettingsSection, IndexedSetting[]>> = {
  general: [
    { label: 'Restore tabs at launch', hint: 'The tabs of last time come back, disconnected' },
    {
      label: 'Double click on a file',
      hint: 'Transfer it to the other pane, open it for editing, or nothing',
    },
    { label: 'Size units', hint: 'Decimal as Finder, 1 MB is 1,000,000 bytes, or binary' },
    { label: 'Show hidden files', hint: 'Names starting with a dot' },
    { label: 'Write the protocol log to a file', hint: 'Commands and answers, never secrets' },
    { label: 'Version' },
    { label: 'Data folder' },
  ],
  appearance: [
    { label: 'Appearance', hint: 'Light, dark or the system' },
    { label: 'Font size' },
    { label: 'Animations' },
    { label: 'Themes' },
    { label: 'Fonts' },
    { label: 'Row density', hint: 'Comfortable or compact rows in the file lists' },
    { label: 'Folders first', hint: 'Folders before files in the file lists' },
  ],
  notifications: [
    { label: 'Batch finished' },
    { label: 'Batch finished with failures' },
    { label: 'Connection lost' },
    { label: 'Question waiting' },
    { label: 'System permission' },
  ],
  transfers: [
    { label: 'Transfers at once', hint: 'Across every connection' },
    { label: 'Speed limit', hint: 'Shared by all transfers' },
    { label: 'Retry a failed transfer' },
    { label: 'Keep the queue between launches', hint: 'Unfinished transfers come back paused' },
    { label: 'Keep the computer awake', hint: 'No sleep while transfers run' },
    { label: 'Uploads', hint: 'When a file is already there' },
    { label: 'Downloads', hint: 'When a file is already there' },
    { label: 'Upload under a temporary name', hint: 'A half upload never replaces a good file' },
    {
      label: 'Check files after transfer',
      hint: 'Size always, checksum where the server gives one',
    },
    { label: 'Keep modification times' },
    { label: 'Skip these files', hint: 'One pattern per entry, matched on the name' },
    { label: 'Keep finished transfers for', hint: 'Days the finished list keeps them' },
  ],
  editing: [
    { label: 'Editor', hint: 'The application files open in' },
    { label: 'Upload on save' },
    { label: 'Temporary copies' },
  ],
  connections: [{ label: 'Import' }, { label: 'Export', hint: 'Without secrets' }],
  network: [
    { label: 'Timeout' },
    { label: 'Retries' },
    { label: 'Delay between retries' },
    { label: 'Keep-alive' },
    { label: 'Reconnect attempts' },
    { label: 'Proxy', hint: 'None, system, SOCKS5 or HTTP' },
    { label: 'Password', hint: 'Proxy password, kept in the Keychain' },
  ],
  s3: [
    { label: 'Multipart threshold', hint: 'Files this size or larger go up in parts' },
    { label: 'Part size' },
    { label: 'Parts at once' },
    {
      label: 'Clean up failed uploads',
      hint: 'Remove the parts of an upload that failed for good',
    },
    { label: 'Share link expiry' },
  ],
  security: [
    { label: 'Secrets', hint: 'Kept in the macOS Keychain' },
    { label: 'Trusted certificates' },
    { label: 'Known hosts' },
    { label: 'Forget all saved secrets' },
  ],
};
