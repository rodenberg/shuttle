import type { Entry } from '@backend/domain';

/** The selected paths of a pane, with the anchor of shift ranges. */
export interface Selection {
  paths: ReadonlySet<string>;
  anchor: string | undefined;
  cursor: string | undefined;
}

export const EMPTY_SELECTION: Selection = {
  paths: new Set(),
  anchor: undefined,
  cursor: undefined,
};

/** How a click changes the selection. */
export interface ClickModifiers {
  shift: boolean;
  toggle: boolean;
}

/** Applies a click on a row: plain selects it, toggle adds or removes, shift selects the range from the anchor. */
export function clickSelection(
  selection: Selection,
  entries: readonly Entry[],
  path: string,
  modifiers: ClickModifiers,
): Selection {
  if (modifiers.shift && selection.anchor) {
    const range = rangeBetween(entries, selection.anchor, path);
    const paths = modifiers.toggle ? new Set([...selection.paths, ...range]) : new Set(range);
    return { paths, anchor: selection.anchor, cursor: path };
  }
  if (modifiers.toggle) {
    const paths = new Set(selection.paths);
    if (paths.has(path)) {
      paths.delete(path);
    } else {
      paths.add(path);
    }
    return { paths, anchor: path, cursor: path };
  }
  return { paths: new Set([path]), anchor: path, cursor: path };
}

/** The paths from one entry to another, both included, in list order. */
export function rangeBetween(entries: readonly Entry[], from: string, to: string): string[] {
  const start = entries.findIndex((entry) => entry.path === from);
  const end = entries.findIndex((entry) => entry.path === to);
  if (start < 0 || end < 0) {
    return end >= 0 ? [to] : [];
  }
  const [low, high] = start <= end ? [start, end] : [end, start];
  return entries.slice(low, high + 1).map((entry) => entry.path);
}

/** Moves the cursor up or down; with shift it extends the selection. */
export function moveSelection(
  selection: Selection,
  entries: readonly Entry[],
  step: number,
  extend: boolean,
): Selection {
  if (entries.length === 0) {
    return selection;
  }
  const current = entries.findIndex((entry) => entry.path === selection.cursor);
  const index =
    current < 0
      ? step > 0
        ? 0
        : entries.length - 1
      : Math.max(0, Math.min(entries.length - 1, current + step));
  const path = entries[index].path;
  if (extend && selection.anchor) {
    return {
      paths: new Set(rangeBetween(entries, selection.anchor, path)),
      anchor: selection.anchor,
      cursor: path,
    };
  }
  return { paths: new Set([path]), anchor: path, cursor: path };
}

/** Selects every entry. */
export function selectAll(entries: readonly Entry[]): Selection {
  return {
    paths: new Set(entries.map((entry) => entry.path)),
    anchor: entries[0]?.path,
    cursor: entries[entries.length - 1]?.path,
  };
}

/** Keeps only the selected paths still listed. */
export function pruneSelection(selection: Selection, entries: readonly Entry[]): Selection {
  const listed = new Set(entries.map((entry) => entry.path));
  const paths = new Set([...selection.paths].filter((path) => listed.has(path)));
  if (paths.size === selection.paths.size) {
    return selection;
  }
  return {
    paths,
    anchor: selection.anchor && listed.has(selection.anchor) ? selection.anchor : undefined,
    cursor: selection.cursor && listed.has(selection.cursor) ? selection.cursor : undefined,
  };
}

/**
 * Finds the first entry whose name starts with what was typed, starting
 * after the cursor so typing the same letter again moves on.
 */
export function typeAheadMatch(
  entries: readonly Entry[],
  typed: string,
  cursor: string | undefined,
): Entry | undefined {
  const needle = typed.toLowerCase();
  if (needle === '') {
    return undefined;
  }
  const repeated = needle.length > 1 && [...needle].every((character) => character === needle[0]);
  const prefix = repeated ? needle[0] : needle;
  const start = repeated ? entries.findIndex((entry) => entry.path === cursor) + 1 : 0;
  const ordered = [...entries.slice(start), ...entries.slice(0, start)];
  return ordered.find((entry) => entry.name.toLowerCase().startsWith(prefix));
}
