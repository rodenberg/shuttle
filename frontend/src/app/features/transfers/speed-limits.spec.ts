import { describe, expect, it } from 'vitest';
import { parseMegabytesPerSecond, SPEED_LIMIT_OPTIONS, speedLimitLabel } from './speed-limits';

describe('speed limits', () => {
  it('offers no limit, 500 KB/s, 1, 2, 5 and 10 MB/s', () => {
    expect(SPEED_LIMIT_OPTIONS.map((option) => option.label)).toEqual([
      'No limit',
      '500 KB/s',
      '1 MB/s',
      '2 MB/s',
      '5 MB/s',
      '10 MB/s',
    ]);
    expect(SPEED_LIMIT_OPTIONS.map((option) => option.bytesPerSecond)).toEqual([
      0, 500_000, 1_000_000, 2_000_000, 5_000_000, 10_000_000,
    ]);
  });

  it('parses a custom limit in MB/s', () => {
    expect(parseMegabytesPerSecond('3')).toBe(3_000_000);
    expect(parseMegabytesPerSecond('1.5')).toBe(1_500_000);
    expect(parseMegabytesPerSecond('0,25')).toBe(250_000);
  });

  it('refuses a custom limit that is not a positive number', () => {
    expect(parseMegabytesPerSecond('')).toBe(0);
    expect(parseMegabytesPerSecond('fast')).toBe(0);
    expect(parseMegabytesPerSecond('-2')).toBe(0);
  });

  it('labels equal and separate upload and download limits', () => {
    expect(speedLimitLabel(0, 0)).toBe('No speed limit');
    expect(speedLimitLabel(2_000_000, 2_000_000)).toBe('2 MB/s');
    expect(speedLimitLabel(500_000, 0)).toBe('↑ 500 KB/s');
    expect(speedLimitLabel(0, 10_000_000)).toBe('↓ 10 MB/s');
    expect(speedLimitLabel(1_000_000, 3_500_000)).toBe('↑ 1 MB/s ↓ 3.5 MB/s');
  });
});
