import { computed, inject, Injectable, signal } from '@angular/core';
import { SessionsStore } from '@core/sessions/sessions-store';
import type { PaneStore } from '@features/file-pane/pane-store';
import type { PaneSide } from '@features/file-pane/pane-paths';

/**
 * Knows every file pane on screen and which one has the keyboard: the
 * commands, the gutter and the inspector act on it.
 */
@Injectable({ providedIn: 'root' })
export class ActivePaneStore {
  private readonly sessions = inject(SessionsStore);
  private readonly panes = signal<ReadonlyMap<string, PaneStore>>(new Map());

  /** The pane with the keyboard in the selected session. */
  readonly active = computed<PaneStore | undefined>(() => {
    const session = this.sessions.selected();
    if (!session) {
      return undefined;
    }
    const side = this.sessions.focusedPaneOf(session.id);
    return this.pane(session.id, side) ?? this.pane(session.id, 'remote');
  });

  /** The remote pane of the selected session, which the inspector follows. */
  readonly selectedRemote = computed(() => {
    const session = this.sessions.selected();
    return session ? this.pane(session.id, 'remote') : undefined;
  });

  register(pane: PaneStore): () => void {
    const key = keyOf(pane.sessionId(), pane.side());
    this.panes.update((panes) => new Map(panes).set(key, pane));
    return () =>
      this.panes.update((panes) => {
        if (panes.get(key) !== pane) {
          return panes;
        }
        const next = new Map(panes);
        next.delete(key);
        return next;
      });
  }

  pane(sessionId: string, side: PaneSide): PaneStore | undefined {
    return this.panes().get(keyOf(sessionId, side));
  }

  /** The other pane of the same session. */
  opposite(pane: PaneStore): PaneStore | undefined {
    return this.pane(pane.sessionId(), pane.side() === 'local' ? 'remote' : 'local');
  }
}

function keyOf(sessionId: string, side: PaneSide): string {
  return `${sessionId}:${side}`;
}
