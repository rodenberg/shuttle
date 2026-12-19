import type { PaletteTab } from '@core/workspace/panels-store';
import type { IconName } from '@shared/icon';

/** A line of the palette: a connection, a bookmark, a command or a folder. */
export interface PaletteEntry {
  identifier: string;
  title: string;
  detail: string;
  group: string;
  icon?: IconName;
  /** A protocol badge instead of an icon. */
  protocol?: { name: string; insecure: boolean };
  shortcut?: string;
  /** Why the entry cannot run now; it shows greyed with this reason. */
  unavailable?: string;
  run: () => void;
  /** What Mod+Enter does, such as opening a connection in a new tab. */
  runAlternative?: () => void;
}

/** Splits a query into lower case words. */
function wordsOf(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

/**
 * Keeps the entries whose title, detail or group holds every word of the
 * query, in any order; titles starting with the query come first, and
 * unavailable entries last.
 */
export function filterEntries(entries: PaletteEntry[], query: string): PaletteEntry[] {
  const words = wordsOf(query);
  const normalizedQuery = query.toLowerCase().trim();
  const matching =
    words.length === 0
      ? [...entries]
      : entries.filter((entry) => {
          const text = `${entry.title} ${entry.detail} ${entry.group}`.toLowerCase();
          return words.every((word) => text.includes(word));
        });
  const rank = (entry: PaletteEntry): number =>
    (entry.unavailable ? 2 : 0) +
    (normalizedQuery && !entry.title.toLowerCase().startsWith(normalizedQuery) ? 1 : 0);
  return matching
    .map((entry, index) => ({ entry, index }))
    .sort((first, second) => rank(first.entry) - rank(second.entry) || first.index - second.index)
    .map(({ entry }) => entry);
}

/** The tabs of the palette, in the order they show and Tab goes through them. */
export const PALETTE_TABS: readonly { tab: PaletteTab; label: string }[] = [
  { tab: 'all', label: 'All' },
  { tab: 'connections', label: 'Connections' },
  { tab: 'bookmarks', label: 'Bookmarks' },
  { tab: 'commands', label: 'Commands' },
  { tab: 'folders', label: 'Open folders' },
];

/** The tab `offset` places after `current`, going round at either end. */
export function neighbourTab(current: PaletteTab, offset: number): PaletteTab {
  const index = PALETTE_TABS.findIndex((entry) => entry.tab === current);
  const count = PALETTE_TABS.length;
  return PALETTE_TABS[(((index + offset) % count) + count) % count].tab;
}
