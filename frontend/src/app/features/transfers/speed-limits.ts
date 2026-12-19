/** A choice of the speed limit menu, in bytes per second; 0 is no limit. */
export interface SpeedLimitOption {
  label: string;
  bytesPerSecond: number;
}

const KILOBYTE = 1000;
const MEGABYTE = 1000 * KILOBYTE;

/** The limits offered: No limit, 500 KB/s, 1, 2, 5, 10 MB/s. */
export const SPEED_LIMIT_OPTIONS: SpeedLimitOption[] = [
  { label: 'No limit', bytesPerSecond: 0 },
  { label: '500 KB/s', bytesPerSecond: 500 * KILOBYTE },
  { label: '1 MB/s', bytesPerSecond: MEGABYTE },
  { label: '2 MB/s', bytesPerSecond: 2 * MEGABYTE },
  { label: '5 MB/s', bytesPerSecond: 5 * MEGABYTE },
  { label: '10 MB/s', bytesPerSecond: 10 * MEGABYTE },
];

/** Bytes per second from a custom limit typed in MB/s; 0 for nothing valid. */
export function parseMegabytesPerSecond(text: string): number {
  const value = Number.parseFloat(text.replace(',', '.'));
  return Number.isFinite(value) && value > 0 ? Math.round(value * MEGABYTE) : 0;
}

/** The label of the menu button for the current limits. */
export function speedLimitLabel(upload: number, download: number): string {
  if (upload === 0 && download === 0) {
    return 'No speed limit';
  }
  const label = (value: number) =>
    SPEED_LIMIT_OPTIONS.find((option) => option.bytesPerSecond === value)?.label ??
    `${(value / MEGABYTE).toFixed(1)} MB/s`;
  if (upload === download) {
    return label(upload);
  }
  const parts = [];
  if (upload > 0) {
    parts.push(`↑ ${label(upload)}`);
  }
  if (download > 0) {
    parts.push(`↓ ${label(download)}`);
  }
  return parts.join(' ');
}
