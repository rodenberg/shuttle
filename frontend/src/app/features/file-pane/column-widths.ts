import type { SortColumn } from './pane-sorting';

/** The columns with a width of their own; Name takes the rest of the row. */
export type SizedColumn = Exclude<SortColumn, 'name'>;

/** Widths in CSS pixels of the sized columns. */
export type ColumnWidths = Record<SizedColumn, number>;

export const DEFAULT_COLUMN_WIDTHS: ColumnWidths = {
  size: 80,
  modified: 130,
  permissions: 110,
  storageClass: 110,
};

export const MINIMUM_COLUMN_WIDTHS: ColumnWidths = {
  size: 48,
  modified: 72,
  permissions: 72,
  storageClass: 72,
};

/** The narrowest the Name column gets. */
export const MINIMUM_NAME_WIDTH = 120;

/**
 * The widths after the divider after columns[divider] moved by delta pixels,
 * from the widths when the drag began. The divider follows the pointer: left
 * of it the column grows, right of it the column shrinks. Name has no width,
 * so moving the divider right of it only changes the next column, which may
 * grow by nameRoom at most before Name reaches its minimum.
 */
export function resizeColumns(
  start: ColumnWidths,
  columns: SortColumn[],
  divider: number,
  delta: number,
  nameRoom: number,
): ColumnWidths {
  const left = columns[divider];
  const right = columns[divider + 1];
  if (!left || !right || right === 'name') {
    return start;
  }
  if (left === 'name') {
    const width = clamp(
      start[right] - delta,
      MINIMUM_COLUMN_WIDTHS[right],
      start[right] + Math.max(0, nameRoom),
    );
    return { ...start, [right]: Math.round(width) };
  }
  const total = start[left] + start[right];
  const leftWidth = clamp(
    start[left] + delta,
    MINIMUM_COLUMN_WIDTHS[left],
    total - MINIMUM_COLUMN_WIDTHS[right],
  );
  return { ...start, [left]: Math.round(leftWidth), [right]: Math.round(total - leftWidth) };
}

/** Puts back the default width of the columns on both sides of a divider. */
export function resetDivider(
  widths: ColumnWidths,
  columns: SortColumn[],
  divider: number,
): ColumnWidths {
  const reset = { ...widths };
  for (const column of [columns[divider], columns[divider + 1]]) {
    if (column && column !== 'name') {
      reset[column] = DEFAULT_COLUMN_WIDTHS[column];
    }
  }
  return reset;
}

/** The grid template of the header and the rows. */
export function columnTemplate(widths: ColumnWidths, columns: SortColumn[]): string {
  return columns
    .map((column) =>
      column === 'name' ? `minmax(${MINIMUM_NAME_WIDTH}px, 1fr)` : `${widths[column]}px`,
    )
    .join(' ');
}

/** Stored widths, with anything missing or unusable back at its default. */
export function sanitizeWidths(stored: Partial<Record<string, unknown>>): ColumnWidths {
  const widths = { ...DEFAULT_COLUMN_WIDTHS };
  for (const column of Object.keys(widths) as SizedColumn[]) {
    const value = stored[column];
    if (typeof value === 'number' && Number.isFinite(value)) {
      widths[column] = Math.round(Math.max(MINIMUM_COLUMN_WIDTHS[column], Math.min(value, 600)));
    }
  }
  return widths;
}

function clamp(value: number, minimum: number, maximum: number): number {
  return Math.min(Math.max(value, minimum), Math.max(minimum, maximum));
}
