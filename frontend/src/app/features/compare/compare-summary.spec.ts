import type { Row } from '@backend/features/compare';
import { describe, expect, it } from 'vitest';
import {
  actionLabel,
  applyLabel,
  compareNote,
  compareTotals,
  countActions,
} from './compare-summary';

const side = (size: number, present = true) => ({ size, modifiedAt: '', present });
const row = (relativePath: string, action: string, localSize = 0, remoteSize = 0): Row => ({
  relativePath,
  action,
  local: side(localSize, action !== 'onlyDestination'),
  remote: side(remoteSize, action !== 'new'),
});

const ROWS: Row[] = [
  row('app.js', 'new', 48_000_000),
  row('app.js.map', 'new', 21_700_000),
  row('index.html', 'changed', 4_200, 4_100),
  row('styles.css', 'new', 312_000),
  row('assets/logo.svg', 'changed', 9_800, 9_600),
  row('old.js', 'onlyDestination', 0, 47_600_000),
  row('old.css', 'onlyDestination', 0, 309_000),
  row('.htaccess', 'onlyDestination', 0, 1_200),
  row('robots.txt', 'same', 96, 96),
];

const everything = new Set(ROWS.map((candidate) => candidate.relativePath));

describe('compareTotals', () => {
  it('counts the selected transfers with the bytes of their source', () => {
    expect(compareTotals(ROWS, everything, 'upload', false)).toEqual({
      transfers: 5,
      bytes: 48_000_000 + 21_700_000 + 4_200 + 312_000 + 9_800,
      deletions: 0,
    });
  });

  it('counts the remote bytes for a download', () => {
    const selected = new Set(['index.html']);

    expect(compareTotals(ROWS, selected, 'download', false).bytes).toBe(4_100);
  });

  it('counts deletions only when deleting is on', () => {
    expect(compareTotals(ROWS, everything, 'upload', true).deletions).toBe(3);
    expect(compareTotals(ROWS, new Set(['old.js']), 'upload', true)).toEqual({
      transfers: 0,
      bytes: 0,
      deletions: 1,
    });
  });

  it('ignores the rows that are not selected', () => {
    expect(compareTotals(ROWS, new Set(), 'upload', true)).toEqual({
      transfers: 0,
      bytes: 0,
      deletions: 0,
    });
  });
});

describe('applyLabel', () => {
  it('names the action and the counts', () => {
    expect(applyLabel({ transfers: 5, bytes: 0, deletions: 3 }, 'upload')).toBe(
      'Upload 5 files and delete 3',
    );
    expect(applyLabel({ transfers: 5, bytes: 0, deletions: 0 }, 'upload')).toBe('Upload 5 files');
    expect(applyLabel({ transfers: 1, bytes: 0, deletions: 0 }, 'download')).toBe(
      'Download 1 file',
    );
    expect(applyLabel({ transfers: 0, bytes: 0, deletions: 2 }, 'upload')).toBe('Delete 2 files');
    expect(applyLabel({ transfers: 0, bytes: 0, deletions: 0 }, 'upload')).toBe('Nothing to do');
  });
});

describe('compareNote', () => {
  it('says the files only on the destination stay when deleting is off', () => {
    expect(compareNote(ROWS, 'upload', false, false)).toBe(
      'Nothing changes until you press Upload. The 3 files only on the server stay there, because deleting is off. 1 identical file is hidden.',
    );
  });

  it('warns that deleting cannot be undone', () => {
    expect(compareNote(ROWS, 'download', true, true)).toBe(
      'Nothing changes until you press Download. The selected files only on this computer are deleted, which cannot be undone.',
    );
  });

  it('says nothing of identical files when there are none', () => {
    expect(compareNote([row('a', 'new', 1)], 'upload', false, false)).toBe(
      'Nothing changes until you press Upload.',
    );
  });
});

describe('action labels', () => {
  it('names only-destination rows by direction', () => {
    expect(actionLabel('onlyDestination', 'upload')).toBe('Only remote');
    expect(actionLabel('onlyDestination', 'download')).toBe('Only local');
    expect(actionLabel('new', 'upload')).toBe('New');
    expect(actionLabel('changed', 'upload')).toBe('Changed');
    expect(actionLabel('same', 'upload')).toBe('Same');
  });

  it('counts the rows of each action', () => {
    expect(countActions(ROWS)).toEqual({ new: 3, changed: 2, onlyDestination: 3, same: 1 });
  });
});
