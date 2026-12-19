import { describe, expect, it } from 'vitest';
import { numberChoices, speedLabel, speedOptions, SPEED_LIMITS } from './transfer-options';

describe('transfer options', () => {
  it('writes speed limits in KB/s and MB/s, zero as no limit', () => {
    expect(speedLabel(0)).toBe('No limit');
    expect(speedLabel(500_000)).toBe('500 KB/s');
    expect(speedLabel(2_000_000)).toBe('2 MB/s');
    expect(speedLabel(1_500_000)).toBe('1.5 MB/s');
  });

  it('offers the presets, with a custom limit added in order', () => {
    expect(speedOptions(0).map((option) => option.value)).toEqual([...SPEED_LIMITS]);
    const values = speedOptions(3_000_000).map((option) => option.value);
    expect(values).toContain(3_000_000);
    expect(values).toEqual([...values].sort((first, second) => first - second));
  });

  it('adds the current number to the choices when it is not offered', () => {
    expect(numberChoices([1, 2, 4], 2).map((choice) => choice.value)).toEqual(['1', '2', '4']);
    expect(numberChoices([1, 2, 4], 3).map((choice) => choice.value)).toEqual(['1', '2', '3', '4']);
  });
});
