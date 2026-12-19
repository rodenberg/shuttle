import type { PaneSide } from './pane-paths';

/** The data type of entries dragged out of a pane. */
export const ENTRIES_DRAG_TYPE = 'application/x-shuttle-entries';

/** What a drag carries between panes and tabs. */
export interface DraggedEntries {
  sessionId: string;
  side: PaneSide;
  folder: string;
  targets: { path: string; isFolder: boolean }[];
}

/** Puts dragged entries on a drag event. */
export function writeDragged(event: DragEvent, dragged: DraggedEntries): void {
  event.dataTransfer?.setData(ENTRIES_DRAG_TYPE, JSON.stringify(dragged));
  event.dataTransfer?.setData(
    'text/plain',
    dragged.targets.map((target) => target.path).join('\n'),
  );
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'copyMove';
  }
}

/** True when a drag carries entries of a pane. */
export function carriesEntries(event: DragEvent): boolean {
  return event.dataTransfer?.types.includes(ENTRIES_DRAG_TYPE) ?? false;
}

/** Reads the entries a drop carries. */
export function readDragged(event: DragEvent): DraggedEntries | undefined {
  const data = event.dataTransfer?.getData(ENTRIES_DRAG_TYPE);
  if (!data) {
    return undefined;
  }
  try {
    return JSON.parse(data) as DraggedEntries;
  } catch {
    return undefined;
  }
}
