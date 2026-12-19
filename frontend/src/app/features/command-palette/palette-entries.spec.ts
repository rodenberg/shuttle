import { describe, expect, it } from 'vitest';
import { filterEntries, neighbourTab, PALETTE_TABS, type PaletteEntry } from './palette-entries';

function entry(title: string, detail = '', partial: Partial<PaletteEntry> = {}): PaletteEntry {
  return { identifier: title, title, detail, group: 'Commands', run: () => undefined, ...partial };
}

const titles = (entries: PaletteEntry[]) => entries.map((candidate) => candidate.title);

describe('filterEntries', () => {
  const entries = [
    entry('staging-web', 'deploy@staging.internal · Work'),
    entry('prod-web-01', 'deploy@10.20.4.17 · Work'),
    entry('data-exports', 'us-east-1 · profile prod'),
  ];

  it('keeps every entry for an empty query, in order', () => {
    expect(titles(filterEntries(entries, '  '))).toEqual([
      'staging-web',
      'prod-web-01',
      'data-exports',
    ]);
  });

  it('keeps entries holding every word, in any order', () => {
    expect(titles(filterEntries(entries, 'work prod'))).toEqual(['prod-web-01']);
    expect(titles(filterEntries(entries, 'PROFILE east'))).toEqual(['data-exports']);
    expect(filterEntries(entries, 'prod missing')).toEqual([]);
  });

  it('puts titles starting with the query first, keeping the rest in order', () => {
    expect(titles(filterEntries(entries, 'prod'))).toEqual(['prod-web-01', 'data-exports']);
  });

  it('matches the group as well as the title and the detail', () => {
    const grouped = [
      entry('Settings', '', { group: 'General' }),
      entry('Refresh', '', { group: 'Pane' }),
    ];
    expect(titles(filterEntries(grouped, 'pane'))).toEqual(['Refresh']);
  });

  it('puts unavailable entries last, keeping their reason', () => {
    const commands = [
      entry('Share link', '', { unavailable: 'Needs a selected object' }),
      entry('Settings'),
    ];
    const filtered = filterEntries(commands, '');
    expect(titles(filtered)).toEqual(['Settings', 'Share link']);
    expect(filtered[1].unavailable).toBe('Needs a selected object');
  });
});

describe('neighbourTab', () => {
  it('goes to the next tab and round at the end', () => {
    expect(neighbourTab('all', 1)).toBe('connections');
    expect(neighbourTab(PALETTE_TABS[PALETTE_TABS.length - 1].tab, 1)).toBe('all');
  });

  it('goes back with a negative offset', () => {
    expect(neighbourTab('all', -1)).toBe('folders');
    expect(neighbourTab('commands', -2)).toBe('connections');
  });
});
