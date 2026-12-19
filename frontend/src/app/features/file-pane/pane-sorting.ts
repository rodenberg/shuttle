import type { Entry } from '@backend/domain';

/** Columns a pane sorts by. */
export type SortColumn = 'name' | 'size' | 'modified' | 'permissions' | 'storageClass';

/** How a pane is sorted. */
export interface SortOrder {
  column: SortColumn;
  descending: boolean;
}

const NAME_COLLATOR = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

/** True for what can be entered: folders, buckets, links to folders. */
export function isFolder(entry: Entry): boolean {
  return (
    entry.kind === 'folder' ||
    entry.kind === 'bucket' ||
    (entry.kind === 'link' && entry.linkToFolder)
  );
}

/** Sorts entries; folders stay first when asked, whatever the direction. */
export function sortEntries(
  entries: readonly Entry[],
  order: SortOrder,
  foldersFirst: boolean,
): Entry[] {
  const direction = order.descending ? -1 : 1;
  const compareColumn = (first: Entry, second: Entry): number => {
    switch (order.column) {
      case 'size':
        return first.size - second.size;
      case 'modified':
        return Date.parse(first.modifiedAt || '0') - Date.parse(second.modifiedAt || '0');
      case 'permissions':
        return (first.permissions || '').localeCompare(second.permissions || '');
      case 'storageClass':
        return (first.storageClass || '').localeCompare(second.storageClass || '');
      default:
        return 0;
    }
  };
  return [...entries].sort((first, second) => {
    if (foldersFirst) {
      const folderOrder = Number(isFolder(second)) - Number(isFolder(first));
      if (folderOrder !== 0) {
        return folderOrder;
      }
    }
    const byColumn = compareColumn(first, second) * direction;
    if (byColumn !== 0) {
      return byColumn;
    }
    const byName = NAME_COLLATOR.compare(first.name, second.name);
    return order.column === 'name' ? byName * direction : byName;
  });
}

/** Keeps the entries to show: hidden ones only when asked, and the filter. */
export function filterEntries(
  entries: readonly Entry[],
  showHidden: boolean,
  filter: string,
): Entry[] {
  const needle = filter.trim().toLowerCase();
  return entries.filter(
    (entry) =>
      (showHidden || !entry.hidden) && (needle === '' || entry.name.toLowerCase().includes(needle)),
  );
}

/** The next sort when a column header is clicked: same column reverses. */
export function nextSort(current: SortOrder, column: SortColumn): SortOrder {
  return current.column === column
    ? { column, descending: !current.descending }
    : { column, descending: false };
}
