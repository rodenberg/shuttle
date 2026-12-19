import type { IconName } from '@shared/icon';

/** Names a page of the settings. */
export type SettingsSection =
  | 'general'
  | 'appearance'
  | 'notifications'
  | 'keyboardShortcuts'
  | 'transfers'
  | 'editing'
  | 'connections'
  | 'network'
  | 's3'
  | 'security'
  | 'plugins';

/** A page of the settings. */
export interface SectionDefinition {
  identifier: SettingsSection;
  label: string;
  icon: IconName;
  description: string;
  /** Sections with a table use the whole width. */
  wide?: boolean;
}

/** The pages of the settings, in the groups of the navigation. */
export const SETTINGS_GROUPS: { label: string; sections: SectionDefinition[] }[] = [
  {
    label: 'Transfer',
    sections: [
      {
        identifier: 'general',
        label: 'General',
        icon: 'settings',
        description: 'Tabs, browsing and what a double click does',
      },
      {
        identifier: 'appearance',
        label: 'Appearance',
        icon: 'sun',
        description: 'Light, dark, themes, fonts and the file lists',
      },
      {
        identifier: 'notifications',
        label: 'Notifications',
        icon: 'bell',
        description: 'When something needs you while the window is in the background',
      },
      {
        identifier: 'keyboardShortcuts',
        label: 'Keyboard shortcuts',
        icon: 'command',
        description: 'Change a shortcut, or turn it off',
      },
    ],
  },
  {
    label: 'Files',
    sections: [
      {
        identifier: 'transfers',
        label: 'Transfers',
        icon: 'swap',
        description: 'How many files move at once, and what happens when one is already there',
      },
      {
        identifier: 'editing',
        label: 'Editing',
        icon: 'edit',
        description: 'Remote files opened in a local editor and uploaded again on save',
      },
    ],
  },
  {
    label: 'Connections',
    sections: [
      {
        identifier: 'connections',
        label: 'Connections',
        icon: 'plug',
        description: 'Your saved servers and buckets, import and export',
        wide: true,
      },
      {
        identifier: 'network',
        label: 'Network',
        icon: 'globe',
        description: 'Timeouts, retries, keep-alive and proxy',
      },
      {
        identifier: 's3',
        label: 'S3',
        icon: 'cloud',
        description: 'Multipart uploads and share links',
      },
      {
        identifier: 'security',
        label: 'Security',
        icon: 'shield',
        description: 'Where secrets are kept, trusted certificates and known hosts',
      },
    ],
  },
  {
    label: 'Extend',
    sections: [
      {
        identifier: 'plugins',
        label: 'Plugins',
        icon: 'lightning',
        description: 'Themes, stylesheets and commands from folders',
      },
    ],
  },
];

export const SETTINGS_SECTIONS = SETTINGS_GROUPS.flatMap((group) => group.sections);
