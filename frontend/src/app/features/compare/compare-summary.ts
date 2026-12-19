import type { Row } from '@backend/features/compare';

/** What applying a selection would do. */
export interface CompareTotals {
  transfers: number;
  bytes: number;
  deletions: number;
}

/** Counts the transfers, their bytes and the deletions of a selection. */
export function compareTotals(
  rows: Row[],
  selected: ReadonlySet<string>,
  direction: string,
  deleteOnlyDestination: boolean,
): CompareTotals {
  const totals: CompareTotals = { transfers: 0, bytes: 0, deletions: 0 };
  for (const row of rows) {
    if (!selected.has(row.relativePath)) {
      continue;
    }
    if (row.action === 'new' || row.action === 'changed') {
      totals.transfers++;
      totals.bytes += direction === 'download' ? row.remote.size : row.local.size;
    } else if (row.action === 'onlyDestination' && deleteOnlyDestination) {
      totals.deletions++;
    }
  }
  return totals;
}

function files(count: number): string {
  return count === 1 ? '1 file' : `${count} files`;
}

/** The label of the primary button: "Upload 5 files and delete 3". */
export function applyLabel(totals: CompareTotals, direction: string): string {
  const verb = direction === 'download' ? 'Download' : 'Upload';
  if (totals.transfers > 0 && totals.deletions > 0) {
    return `${verb} ${files(totals.transfers)} and delete ${totals.deletions}`;
  }
  if (totals.transfers > 0) {
    return `${verb} ${files(totals.transfers)}`;
  }
  if (totals.deletions > 0) {
    return `Delete ${files(totals.deletions)}`;
  }
  return 'Nothing to do';
}

/** Counts the rows of each action. */
export function countActions(rows: Row[]): Record<string, number> {
  const counts: Record<string, number> = { new: 0, changed: 0, onlyDestination: 0, same: 0 };
  for (const row of rows) {
    counts[row.action] = (counts[row.action] ?? 0) + 1;
  }
  return counts;
}

/** The sentence that says what will and will not happen. */
export function compareNote(
  rows: Row[],
  direction: string,
  deleteOnlyDestination: boolean,
  showAll: boolean,
): string {
  const counts = countActions(rows);
  const verb = direction === 'download' ? 'Download' : 'Upload';
  const where = direction === 'download' ? 'on this computer' : 'on the server';
  const sentences = [`Nothing changes until you press ${verb}.`];
  if (counts['onlyDestination'] > 0) {
    sentences.push(
      deleteOnlyDestination
        ? `The selected files only ${where} are deleted, which cannot be undone.`
        : `The ${files(counts['onlyDestination'])} only ${where} stay there, because deleting is off.`,
    );
  }
  if (counts['same'] > 0 && !showAll) {
    sentences.push(
      `${counts['same'] === 1 ? '1 identical file is' : `${counts['same']} identical files are`} hidden.`,
    );
  }
  return sentences.join(' ');
}

/** The label of an action chip. */
export function actionLabel(action: string, direction: string): string {
  switch (action) {
    case 'new':
      return 'New';
    case 'changed':
      return 'Changed';
    case 'onlyDestination':
      return direction === 'download' ? 'Only local' : 'Only remote';
  }
  return 'Same';
}
