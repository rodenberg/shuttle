import { ENTRIES_DRAG_TYPE, type DraggedEntries } from './pane-drag';

/** Finds the element under a point of the page. */
export type Locate = (x: number, y: number) => Element | null;

/**
 * Plays a native drag over the window as page drag events. A drag that may
 * leave the window is an AppKit one, which the page never sees; the relay
 * sends dragover, dragleave and drop to the elements under the pointer, with
 * the entries the page drag would carry, so the panes and tabs handle it as
 * their own.
 */
export class DragRelay {
  private last: Element | null = null;

  constructor(
    private readonly dragged: DraggedEntries,
    private readonly locate: Locate,
  ) {}

  /** The pointer moved; outside the window nothing is under it. */
  over(x: number, y: number, inside: boolean): void {
    const target = inside ? this.locate(x, y) : null;
    if (target !== this.last) {
      if (this.last) {
        this.fire(this.last, 'dragleave', x, y, { relatedTarget: target });
      }
      if (target) {
        this.fire(target, 'dragenter', x, y);
      }
      this.last = target;
    }
    if (target) {
      this.fire(target, 'dragover', x, y);
    }
  }

  /** The drag was dropped on the window. */
  drop(x: number, y: number, copy: boolean): void {
    const target = this.locate(x, y);
    if (this.last && this.last !== target) {
      this.fire(this.last, 'dragleave', x, y, { relatedTarget: target });
    }
    this.last = null;
    if (target) {
      this.fire(target, 'drop', x, y, { altKey: copy });
    }
  }

  /** The drag ended elsewhere or was canceled. */
  cancel(): void {
    if (this.last) {
      this.fire(this.last, 'dragleave', 0, 0, { relatedTarget: null });
    }
    this.last = null;
  }

  private fire(
    target: Element,
    type: string,
    x: number,
    y: number,
    extra: { relatedTarget?: Element | null; altKey?: boolean } = {},
  ): void {
    const event = new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      clientX: x,
      clientY: y,
      altKey: extra.altKey ?? false,
      relatedTarget: extra.relatedTarget ?? null,
    });
    Object.defineProperty(event, 'dataTransfer', { value: relayedTransfer(this.dragged) });
    target.dispatchEvent(event);
  }
}

/** What the page handlers read of a drag: the entries and the effect. */
function relayedTransfer(dragged: DraggedEntries): Partial<DataTransfer> {
  const data: Record<string, string> = {
    [ENTRIES_DRAG_TYPE]: JSON.stringify(dragged),
    'text/plain': dragged.targets.map((target) => target.path).join('\n'),
  };
  return {
    types: Object.keys(data),
    getData: (format: string) => data[format] ?? '',
    setData: () => undefined,
    dropEffect: 'none',
    effectAllowed: 'copyMove',
  };
}
