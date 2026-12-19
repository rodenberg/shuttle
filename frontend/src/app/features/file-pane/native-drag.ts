import { Injectable, signal } from '@angular/core';
import type { DragOutEvent } from '@backend/domain';
import { Service as DragOutService } from '@backend/features/dragout';
import { inDesktopHost, onMacOS } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { DragRelay } from './drag-relay';
import type { DraggedEntries } from './pane-drag';

/** An entry as the native drag names it. */
export interface NativeDragItem {
  path: string;
  name: string;
  isFolder: boolean;
}

/**
 * Drags entries as native macOS drags, so they can leave the window for
 * Finder. Over the window a relay turns the drag back into page events.
 */
@Injectable({ providedIn: 'root' })
export class NativeDrag {
  private readonly supported = signal(false);
  private active: { id: string; relay: DragRelay } | undefined;

  constructor() {
    if (inDesktopHost() && onMacOS()) {
      void DragOutService.Supported().then((supported) => this.supported.set(supported));
    }
    onRuntimeEvent<DragOutEvent>('dragout:moved', (event) => this.moved(event));
    onRuntimeEvent<DragOutEvent>('dragout:ended', (event) => this.ended(event));
  }

  /**
   * Starts a native drag when the platform has them. It returns false when the
   * page drag should go on instead.
   */
  start(
    dragged: DraggedEntries,
    items: NativeDragItem[],
    backendSessionId: string,
    remote: boolean,
  ): boolean {
    if (!this.supported() || items.length === 0) {
      return false;
    }
    const id = crypto.randomUUID();
    this.active?.relay.cancel();
    this.active = {
      id,
      relay: new DragRelay(dragged, (x, y) => document.elementFromPoint(x, y)),
    };
    void DragOutService.Start({ dragId: id, sessionId: backendSessionId, remote, items }).then(
      (started) => {
        if (!started && this.active?.id === id) {
          this.active = undefined;
        }
      },
      () => {
        if (this.active?.id === id) {
          this.active = undefined;
        }
      },
    );
    return true;
  }

  private moved(event: DragOutEvent): void {
    if (this.active?.id === event.dragId) {
      this.active.relay.over(event.x, event.y, event.inside);
    }
  }

  private ended(event: DragOutEvent): void {
    if (this.active?.id !== event.dragId) {
      return;
    }
    const relay = this.active.relay;
    this.active = undefined;
    if (event.dropped) {
      relay.drop(event.x, event.y, event.copy);
    } else {
      relay.cancel();
    }
  }
}
