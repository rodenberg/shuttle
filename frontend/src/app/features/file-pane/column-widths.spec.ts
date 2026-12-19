import { describe, expect, it } from 'vitest';
import {
  columnTemplate,
  DEFAULT_COLUMN_WIDTHS,
  MINIMUM_COLUMN_WIDTHS,
  resetDivider,
  resizeColumns,
  sanitizeWidths,
} from './column-widths';
import type { SortColumn } from './pane-sorting';

const remote: SortColumn[] = ['name', 'size', 'modified', 'permissions'];
const start = DEFAULT_COLUMN_WIDTHS;

describe('resizeColumns', () => {
  it('widens Size when the divider after Name moves left, as far as Name allows', () => {
    expect(resizeColumns(start, remote, 0, -40, 500).size).toBe(start.size + 40);
    expect(resizeColumns(start, remote, 0, -400, 30).size).toBe(start.size + 30);
  });

  it('narrows Size down to its minimum when that divider moves right', () => {
    expect(resizeColumns(start, remote, 0, 20, 500).size).toBe(start.size - 20);
    expect(resizeColumns(start, remote, 0, 500, 500).size).toBe(MINIMUM_COLUMN_WIDTHS.size);
  });

  it('trades width between two sized neighbours and keeps their total', () => {
    const moved = resizeColumns(start, remote, 1, 30, 500);
    expect(moved.size).toBe(start.size + 30);
    expect(moved.modified).toBe(start.modified - 30);
    const squeezed = resizeColumns(start, remote, 2, 1000, 500);
    expect(squeezed.permissions).toBe(MINIMUM_COLUMN_WIDTHS.permissions);
    expect(squeezed.modified + squeezed.permissions).toBe(start.modified + start.permissions);
  });

  it('ignores a divider with no column on its right', () => {
    expect(resizeColumns(start, remote, 3, 50, 500)).toBe(start);
  });
});

describe('resetDivider', () => {
  it('puts back the defaults on both sides of a divider', () => {
    const changed = { ...start, size: 200, modified: 90, permissions: 150 };
    expect(resetDivider(changed, remote, 1)).toEqual({
      ...changed,
      size: start.size,
      modified: start.modified,
    });
    expect(resetDivider(changed, remote, 0).size).toBe(start.size);
  });
});

describe('columnTemplate', () => {
  it('gives Name the rest of the row and the others their widths', () => {
    expect(columnTemplate(start, ['name', 'size', 'modified', 'storageClass'])).toBe(
      'minmax(120px, 1fr) 80px 130px 110px',
    );
  });
});

describe('sanitizeWidths', () => {
  it('keeps usable stored widths and defaults the rest', () => {
    expect(sanitizeWidths({ size: 96.4, modified: 'wide', permissions: 2, other: 5 })).toEqual({
      ...DEFAULT_COLUMN_WIDTHS,
      size: 96,
      permissions: MINIMUM_COLUMN_WIDTHS.permissions,
    });
  });
});
