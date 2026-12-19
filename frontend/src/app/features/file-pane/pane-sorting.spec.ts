import { describe, expect, it } from 'vitest';
import { filterEntries, isFolder, nextSort, sortEntries } from './pane-sorting';
import { testEntry } from './spec-entries';

const ENTRIES = [
  testEntry('b.txt', {
    size: 30,
    modifiedAt: '2026-12-03T00:00:00Z',
    permissions: '-rw-r--r--',
    storageClass: 'STANDARD_IA',
  }),
  testEntry('assets', { kind: 'folder', modifiedAt: '2026-12-01T00:00:00Z' }),
  testEntry('a10.txt', {
    size: 10,
    modifiedAt: '2026-12-02T00:00:00Z',
    permissions: '-rwxr-xr-x',
    storageClass: 'GLACIER',
  }),
  testEntry('a2.txt', {
    size: 20,
    modifiedAt: '2026-12-04T00:00:00Z',
    permissions: '-rw-------',
    storageClass: 'STANDARD',
  }),
  testEntry('zeta', { kind: 'folder', modifiedAt: '2026-12-05T00:00:00Z' }),
];

const names = (entries: { name: string }[]) => entries.map((entry) => entry.name);

describe('sortEntries', () => {
  it('keeps folders first and orders names with numbers naturally', () => {
    const sorted = sortEntries(ENTRIES, { column: 'name', descending: false }, true);
    expect(names(sorted)).toEqual(['assets', 'zeta', 'a2.txt', 'a10.txt', 'b.txt']);
  });

  it('keeps folders first when the order is reversed', () => {
    const sorted = sortEntries(ENTRIES, { column: 'name', descending: true }, true);
    expect(names(sorted)).toEqual(['zeta', 'assets', 'b.txt', 'a10.txt', 'a2.txt']);
  });

  it('mixes folders and files when folders are not first', () => {
    const sorted = sortEntries(ENTRIES, { column: 'name', descending: false }, false);
    expect(names(sorted)).toEqual(['a2.txt', 'a10.txt', 'assets', 'b.txt', 'zeta']);
  });

  it('sorts by size, then by name', () => {
    const sorted = sortEntries(ENTRIES, { column: 'size', descending: false }, true);
    expect(names(sorted)).toEqual(['assets', 'zeta', 'a10.txt', 'a2.txt', 'b.txt']);
    expect(names(sortEntries(ENTRIES, { column: 'size', descending: true }, true))).toEqual([
      'assets',
      'zeta',
      'b.txt',
      'a2.txt',
      'a10.txt',
    ]);
  });

  it('sorts by modification date', () => {
    const sorted = sortEntries(ENTRIES, { column: 'modified', descending: false }, false);
    expect(names(sorted)).toEqual(['assets', 'a10.txt', 'b.txt', 'a2.txt', 'zeta']);
  });

  it('sorts by permissions and by storage class', () => {
    const files = ENTRIES.filter((entry) => !isFolder(entry));
    expect(names(sortEntries(files, { column: 'permissions', descending: false }, true))).toEqual([
      'a2.txt',
      'b.txt',
      'a10.txt',
    ]);
    expect(names(sortEntries(files, { column: 'storageClass', descending: false }, true))).toEqual([
      'a10.txt',
      'a2.txt',
      'b.txt',
    ]);
  });

  it('does not change the list it was given', () => {
    const copy = [...ENTRIES];
    sortEntries(ENTRIES, { column: 'size', descending: true }, true);
    expect(ENTRIES).toEqual(copy);
  });
});

describe('nextSort', () => {
  it('reverses the same column and starts another column ascending', () => {
    expect(nextSort({ column: 'name', descending: false }, 'name')).toEqual({
      column: 'name',
      descending: true,
    });
    expect(nextSort({ column: 'name', descending: true }, 'size')).toEqual({
      column: 'size',
      descending: false,
    });
  });
});

describe('filterEntries', () => {
  const entries = [testEntry('.htaccess'), testEntry('Index.html'), testEntry('robots.txt')];

  it('hides dot files unless hidden files show', () => {
    expect(names(filterEntries(entries, false, ''))).toEqual(['Index.html', 'robots.txt']);
    expect(names(filterEntries(entries, true, ''))).toEqual([
      '.htaccess',
      'Index.html',
      'robots.txt',
    ]);
  });

  it('matches the filter anywhere in the name, case ignored', () => {
    expect(names(filterEntries(entries, true, 'HT'))).toEqual(['.htaccess', 'Index.html']);
    expect(names(filterEntries(entries, false, '  txt '))).toEqual(['robots.txt']);
  });
});

describe('isFolder', () => {
  it('enters folders, buckets and links to folders only', () => {
    expect(isFolder(testEntry('f', { kind: 'folder' }))).toBe(true);
    expect(isFolder(testEntry('b', { kind: 'bucket' }))).toBe(true);
    expect(isFolder(testEntry('l', { kind: 'link', linkToFolder: true }))).toBe(true);
    expect(isFolder(testEntry('l', { kind: 'link' }))).toBe(false);
    expect(isFolder(testEntry('x'))).toBe(false);
  });
});
