import { formatDate, formatSize, type SizeUnits } from '@shared/format';

/** Last element of a path, with either separator. */
export function lastElement(path: string): string {
  const trimmed = (path ?? '').replace(/[/\\]+$/, '');
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  return index >= 0 ? trimmed.slice(index + 1) : trimmed;
}

/** The two sides of a conflict, named from the direction. */
export function conflictSides(direction: string): { source: string; destination: string } {
  switch (direction) {
    case 'download':
      return { source: 'On the server', destination: 'Yours (local)' };
    case 'copy':
      return { source: 'The copy', destination: 'Already there' };
  }
  return { source: 'Yours (local)', destination: 'On the server' };
}

/** The title of the conflict prompt: "index.html is already on prod-web-01". */
export function conflictTitle(name: string, connectionName: string, direction: string): string {
  const file = lastElement(name);
  if (direction === 'download') {
    return `${file} is already on this computer`;
  }
  return connectionName ? `${file} is already on ${connectionName}` : `${file} already exists`;
}

const HOUR = 3600;
const DAY = 24 * HOUR;
const MINUTE = 60;

/** How much newer one date is than the other, such as "15 h" or "3 days". */
export function gap(first: string, second: string): string {
  const seconds = Math.abs(new Date(first).getTime() - new Date(second).getTime()) / 1000;
  if (!Number.isFinite(seconds)) {
    return '';
  }
  if (seconds >= 2 * DAY) {
    return `${Math.round(seconds / DAY)} days`;
  }
  if (seconds >= HOUR) {
    return `${Math.round(seconds / HOUR)} h`;
  }
  return `${Math.max(1, Math.round(seconds / MINUTE))} min`;
}

/**
 * The chip of each side of a conflict: "Newer by 15 h" on the newer one,
 * "Older" on the other, "Same date" on both.
 */
export function newerChips(
  newer: string,
  sourceModified: string,
  destinationModified: string,
): { source: string; destination: string } {
  const by = gap(sourceModified, destinationModified);
  switch (newer) {
    case 'source':
      return { source: `Newer by ${by}`, destination: 'Older' };
    case 'destination':
      return { source: 'Older', destination: `Newer by ${by}` };
  }
  return { source: 'Same date', destination: 'Same date' };
}

/** "4.2 KB · Today 09:12" from the size and date of a prompt. */
export function sizeAndDate(size: string, modified: string, units: SizeUnits): string {
  const bytes = Number(size);
  return `${formatSize(Number.isFinite(bytes) ? bytes : 0, units)} · ${formatDate(modified)}`;
}

/** The name a kept copy gets: "index (2).html". */
export function keepBothName(name: string): string {
  const file = lastElement(name);
  const dot = file.lastIndexOf('.');
  if (dot <= 0) {
    return `${file} (2)`;
  }
  return `${file.slice(0, dot)} (2)${file.slice(dot)}`;
}

/** A conflict choice with its explanation. */
export interface ConflictChoice {
  value: string;
  label: string;
  hint: string;
}

/** The choices of a conflict prompt, in the order the backend offers them. */
export function conflictChoices(
  choices: string[],
  name: string,
  direction: string,
): ConflictChoice[] {
  const where = direction === 'download' ? 'on this computer' : 'on the server';
  const descriptions: Record<string, ConflictChoice> = {
    overwrite: { value: 'overwrite', label: 'Overwrite', hint: `Replace the file ${where}` },
    resume: {
      value: 'resume',
      label: 'Resume',
      hint: 'Continue the partial file from where it stopped',
    },
    keepBoth: { value: 'keepBoth', label: 'Keep both', hint: `Save as ${keepBothName(name)}` },
    skip: { value: 'skip', label: 'Skip', hint: `Leave the file ${where} alone` },
  };
  return choices.filter((choice) => choice in descriptions).map((choice) => descriptions[choice]);
}
