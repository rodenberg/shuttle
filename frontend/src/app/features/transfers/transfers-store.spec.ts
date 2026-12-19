import { TestBed } from '@angular/core/testing';
import type { Transfer } from '@backend/domain';
import { secondsLeft, TransfersStore } from '@core/transfers/transfers-store';
import { beforeEach, describe, expect, it } from 'vitest';

const transfer = (id: string, transferredBytes: number): Transfer =>
  ({ id, sizeBytes: 1000, transferredBytes, status: 'active' }) as Transfer;

describe('TransfersStore', () => {
  beforeEach(() => TestBed.resetTestingModule());

  it('merges a progress event into the live progress of each transfer', () => {
    const store = TestBed.inject(TransfersStore);

    store['mergeProgress']({
      transfers: [
        { id: 'a', transferredBytes: 400, bytesPerSecond: 100 },
        { id: 'b', transferredBytes: 50, bytesPerSecond: 10 },
      ],
    });

    expect(store.progressOf(transfer('a', 0))).toEqual({
      transferredBytes: 400,
      bytesPerSecond: 100,
    });
    expect(store.progressOf(transfer('b', 0))).toEqual({
      transferredBytes: 50,
      bytesPerSecond: 10,
    });
  });

  it('drops the progress of transfers that are no longer active', () => {
    const store = TestBed.inject(TransfersStore);
    store['mergeProgress']({
      transfers: [{ id: 'a', transferredBytes: 400, bytesPerSecond: 100 }],
    });

    store['mergeProgress']({ transfers: null });

    expect(store.progress()).toEqual({});
  });

  it('keeps the stored progress of a transfer without live progress', () => {
    const store = TestBed.inject(TransfersStore);

    expect(store.progressOf(transfer('c', 700))).toEqual({
      transferredBytes: 700,
      bytesPerSecond: 0,
    });
  });
});

describe('secondsLeft', () => {
  it('divides the remaining bytes by the speed', () => {
    expect(secondsLeft(1000, 400, 100)).toBe(6);
  });

  it('is zero once everything is sent', () => {
    expect(secondsLeft(1000, 1200, 100)).toBe(0);
  });

  it('is infinite at zero speed', () => {
    expect(secondsLeft(1000, 0, 0)).toBe(Number.POSITIVE_INFINITY);
  });
});
