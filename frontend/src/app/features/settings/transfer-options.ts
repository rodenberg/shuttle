import type { SelectMenuOption } from '@shared/select-menu';
import type { SegmentOption } from '@shared/segmented-control';

const KILOBYTE = 1000;
const MEGABYTE = 1000 * KILOBYTE;

/** Speed limits offered, in bytes per second; zero is no limit. */
export const SPEED_LIMITS: readonly number[] = [
  0,
  500 * KILOBYTE,
  MEGABYTE,
  2 * MEGABYTE,
  5 * MEGABYTE,
  10 * MEGABYTE,
];

/** Transfers at once offered, as in the mockup. */
export const CONCURRENCY_CHOICES: readonly number[] = [1, 2, 4, 6, 8, 10];

/** Retries offered for a failed transfer. */
export const RETRY_CHOICES: SegmentOption<string>[] = [
  { value: '0', label: 'Never' },
  { value: '2', label: '2 times' },
  { value: '5', label: '5 times' },
];

/** What to do with a file that already exists. */
export const CONFLICT_POLICIES: SelectMenuOption<string>[] = [
  { value: 'ask', label: 'Ask each time' },
  { value: 'overwrite', label: 'Overwrite' },
  { value: 'overwriteIfNewer', label: 'Overwrite if newer' },
  { value: 'overwriteIfSizeDiffers', label: 'Overwrite if the size differs' },
  { value: 'resume', label: 'Resume' },
  { value: 'keepBoth', label: 'Keep both' },
  { value: 'skip', label: 'Skip' },
];

/** Writes a speed limit for the menu. */
export function speedLabel(bytesPerSecond: number): string {
  if (bytesPerSecond <= 0) {
    return 'No limit';
  }
  if (bytesPerSecond < MEGABYTE) {
    return `${Math.round(bytesPerSecond / KILOBYTE)} KB/s`;
  }
  return `${Number((bytesPerSecond / MEGABYTE).toFixed(1))} MB/s`;
}

/** The limits of the menu, with the current one when it is not a preset. */
export function speedOptions(current: number): SelectMenuOption<number>[] {
  const values = SPEED_LIMITS.includes(current)
    ? [...SPEED_LIMITS]
    : [...SPEED_LIMITS, current].sort((first, second) => first - second);
  return values.map((value) => ({ value, label: speedLabel(value) }));
}

/** The choices of a segmented control, with the current one when it is not offered. */
export function numberChoices(
  choices: readonly number[],
  current: number,
): SegmentOption<string>[] {
  const values = choices.includes(current)
    ? [...choices]
    : [...choices, current].sort((first, second) => first - second);
  return values.map((value) => ({ value: String(value), label: String(value) }));
}
