import { describe, expect, it } from 'vitest';
import {
  clickSelection,
  EMPTY_SELECTION,
  moveSelection,
  pruneSelection,
  rangeBetween,
  selectAll,
  typeAheadMatch,
  type Selection,
} from './pane-selection';
import { testEntry } from './spec-entries';

const ENTRIES = ['alpha', 'beta', 'bravo', 'charlie', 'delta'].map((name) => testEntry(name));
const path = (name: string) => `/folder/${name}`;
const selected = (selection: Selection) => [...selection.paths].sort();

describe('clickSelection', () => {
  it('a plain click selects only the row', () => {
    const first = clickSelection(EMPTY_SELECTION, ENTRIES, path('beta'), {
      shift: false,
      toggle: false,
    });
    const second = clickSelection(first, ENTRIES, path('delta'), { shift: false, toggle: false });
    expect(selected(second)).toEqual([path('delta')]);
    expect(second.anchor).toBe(path('delta'));
  });

  it('a toggle click adds or removes the row', () => {
    let selection = clickSelection(EMPTY_SELECTION, ENTRIES, path('alpha'), {
      shift: false,
      toggle: false,
    });
    selection = clickSelection(selection, ENTRIES, path('charlie'), { shift: false, toggle: true });
    expect(selected(selection)).toEqual([path('alpha'), path('charlie')]);
    selection = clickSelection(selection, ENTRIES, path('alpha'), { shift: false, toggle: true });
    expect(selected(selection)).toEqual([path('charlie')]);
  });

  it('a shift click selects the range from the anchor, in either direction', () => {
    const anchored = clickSelection(EMPTY_SELECTION, ENTRIES, path('charlie'), {
      shift: false,
      toggle: false,
    });
    expect(
      selected(clickSelection(anchored, ENTRIES, path('alpha'), { shift: true, toggle: false })),
    ).toEqual([path('alpha'), path('beta'), path('bravo'), path('charlie')]);
    expect(
      selected(clickSelection(anchored, ENTRIES, path('delta'), { shift: true, toggle: false })),
    ).toEqual([path('charlie'), path('delta')]);
  });

  it('shift with toggle adds the range to what was selected', () => {
    let selection = clickSelection(EMPTY_SELECTION, ENTRIES, path('alpha'), {
      shift: false,
      toggle: false,
    });
    selection = clickSelection(selection, ENTRIES, path('charlie'), { shift: false, toggle: true });
    selection = clickSelection(selection, ENTRIES, path('delta'), { shift: true, toggle: true });
    expect(selected(selection)).toEqual([path('alpha'), path('charlie'), path('delta')]);
  });

  it('a shift click without an anchor selects the row', () => {
    expect(
      selected(
        clickSelection(EMPTY_SELECTION, ENTRIES, path('beta'), { shift: true, toggle: false }),
      ),
    ).toEqual([path('beta')]);
  });
});

describe('rangeBetween', () => {
  it('returns the paths in list order and only the target when the anchor is gone', () => {
    expect(rangeBetween(ENTRIES, path('delta'), path('bravo'))).toEqual([
      path('bravo'),
      path('charlie'),
      path('delta'),
    ]);
    expect(rangeBetween(ENTRIES, '/gone', path('beta'))).toEqual([path('beta')]);
  });
});

describe('moveSelection', () => {
  it('starts at the first or last row without a cursor', () => {
    expect(moveSelection(EMPTY_SELECTION, ENTRIES, 1, false).cursor).toBe(path('alpha'));
    expect(moveSelection(EMPTY_SELECTION, ENTRIES, -1, false).cursor).toBe(path('delta'));
  });

  it('moves the cursor and stops at the ends', () => {
    let selection = moveSelection(EMPTY_SELECTION, ENTRIES, 1, false);
    selection = moveSelection(selection, ENTRIES, 1, false);
    expect(selected(selection)).toEqual([path('beta')]);
    expect(moveSelection(selection, ENTRIES, -10, false).cursor).toBe(path('alpha'));
    expect(moveSelection(selection, ENTRIES, 10, false).cursor).toBe(path('delta'));
  });

  it('extends the range with shift from the anchor', () => {
    let selection = moveSelection(EMPTY_SELECTION, ENTRIES, 1, false);
    selection = moveSelection(selection, ENTRIES, 1, true);
    selection = moveSelection(selection, ENTRIES, 1, true);
    expect(selected(selection)).toEqual([path('alpha'), path('beta'), path('bravo')]);
    expect(selection.anchor).toBe(path('alpha'));
  });

  it('leaves an empty list alone', () => {
    expect(moveSelection(EMPTY_SELECTION, [], 1, false)).toBe(EMPTY_SELECTION);
  });
});

describe('selectAll and pruneSelection', () => {
  it('selects every entry', () => {
    expect(selectAll(ENTRIES).paths.size).toBe(ENTRIES.length);
  });

  it('keeps only the paths still listed', () => {
    const selection = selectAll(ENTRIES);
    const pruned = pruneSelection(selection, ENTRIES.slice(1, 3));
    expect(selected(pruned)).toEqual([path('beta'), path('bravo')]);
    expect(pruned.anchor).toBeUndefined();
    expect(pruneSelection(pruned, ENTRIES)).toBe(pruned);
  });
});

describe('typeAheadMatch', () => {
  it('finds the first name starting with the typed text, case ignored', () => {
    expect(typeAheadMatch(ENTRIES, 'BR', undefined)?.name).toBe('bravo');
    expect(typeAheadMatch(ENTRIES, 'c', undefined)?.name).toBe('charlie');
    expect(typeAheadMatch(ENTRIES, 'x', undefined)).toBeUndefined();
    expect(typeAheadMatch(ENTRIES, '', undefined)).toBeUndefined();
  });

  it('typing the same letter again moves to the next match, then wraps', () => {
    expect(typeAheadMatch(ENTRIES, 'bb', path('beta'))?.name).toBe('bravo');
    expect(typeAheadMatch(ENTRIES, 'bbb', path('bravo'))?.name).toBe('beta');
  });
});
