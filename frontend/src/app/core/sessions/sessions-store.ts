import { computed, Injectable, signal } from '@angular/core';
import type { NotificationOpenedEvent, Session, SessionClosedEvent } from '@backend/domain';
import { SessionState } from '@backend/domain';
import { Service as SessionsService, type QuickRequest } from '@backend/features/sessions';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { FIXTURE_SESSION } from '@core/runtime/fixtures';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** Which pane of a session has the keyboard. */
export type PaneSide = 'local' | 'remote';

const SAVE_TABS_DELAY_MILLISECONDS = 1000;

/** Holds the open sessions, their tab order and the selected one. */
@Injectable({ providedIn: 'root' })
export class SessionsStore {
  readonly sessions = signal<Session[]>([]);
  readonly selectedId = signal<string | undefined>(undefined);
  /** The pane with the keyboard, per session. */
  readonly focusedPane = signal<Record<string, PaneSide>>({});
  readonly restored = signal(false);

  readonly selected = computed(() =>
    this.sessions().find((session) => session.id === this.selectedId()),
  );

  private saveTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    onRuntimeEvent<Session>('session:changed', (session) => this.upsert(session));
    onRuntimeEvent<SessionClosedEvent>('session:closed', (event) => this.remove(event.sessionId));
    onRuntimeEvent<NotificationOpenedEvent>('notification:opened', (event) => {
      if (event.sessionId && this.sessions().some((session) => session.id === event.sessionId)) {
        this.select(event.sessionId);
      }
    });
    void this.restore();
  }

  /**
   * Brings back the tabs of last time, disconnected. None connects on its own:
   * the remote pane offers Reconnect.
   */
  async restore(): Promise<void> {
    if (!inDesktopHost()) {
      this.sessions.set([FIXTURE_SESSION]);
      this.selectedId.set(FIXTURE_SESSION.id);
      this.restored.set(true);
      return;
    }
    const open = await SessionsService.Sessions();
    if (open && open.length > 0) {
      this.sessions.set(open);
      this.selectedId.set(open[0].id);
      this.restored.set(true);
      return;
    }
    const tabs = (await SessionsService.SavedTabs()) ?? [];
    let selected: string | undefined;
    for (const tab of tabs) {
      try {
        const session = await SessionsService.Restore(tab);
        this.upsert(session);
        if (tab.selected || !selected) {
          selected = session.id;
        }
      } catch {
        // A tab of a deleted connection is dropped.
      }
    }
    this.restored.set(true);
    if (selected) {
      this.select(selected);
    }
  }

  async open(connectionId: string, inNewTab = false): Promise<Session> {
    if (!inNewTab) {
      const existing = this.sessions().find((session) => session.connectionId === connectionId);
      if (existing) {
        this.select(existing.id);
        // Opening a connection asks for it: a tab left disconnected connects.
        if (
          existing.state === SessionState.SessionDisconnected ||
          existing.state === SessionState.SessionFailed
        ) {
          await this.connect(existing.id);
        }
        return existing;
      }
    }
    const session = await SessionsService.Open(connectionId);
    this.upsert(session);
    this.select(session.id);
    return session;
  }

  async openQuick(request: QuickRequest): Promise<Session> {
    const session = await SessionsService.OpenQuick(request);
    this.upsert(session);
    this.select(session.id);
    return session;
  }

  /** Shows a tab. It never connects: a disconnected tab waits for Reconnect. */
  select(sessionId: string): void {
    this.selectedId.set(sessionId);
    this.scheduleSave();
  }

  selectRelative(step: number): void {
    const sessions = this.sessions();
    if (sessions.length === 0) {
      return;
    }
    const index = sessions.findIndex((session) => session.id === this.selectedId());
    const next = sessions[(index + step + sessions.length) % sessions.length];
    this.select(next.id);
  }

  async close(sessionId: string): Promise<void> {
    if (inDesktopHost()) {
      await SessionsService.Close(sessionId);
    }
    this.remove(sessionId);
  }

  async connect(sessionId: string): Promise<void> {
    if (inDesktopHost()) {
      this.upsert(await SessionsService.Connect(sessionId));
    }
  }

  async reconnect(sessionId: string): Promise<void> {
    if (inDesktopHost()) {
      this.upsert(await SessionsService.Reconnect(sessionId));
    }
  }

  async disconnect(sessionId: string): Promise<void> {
    if (inDesktopHost()) {
      await SessionsService.Disconnect(sessionId);
    }
  }

  /** Remembers the folders of a tab, for the next launch. */
  setPaths(sessionId: string, localPath: string, remotePath: string): void {
    this.sessions.update((sessions) =>
      sessions.map((session) =>
        session.id === sessionId ? { ...session, localPath, remotePath } : session,
      ),
    );
    const session = this.sessions().find((candidate) => candidate.id === sessionId);
    if (inDesktopHost() && session) {
      void SessionsService.SetPaths(sessionId, localPath, remotePath, session.localHidden);
    }
    this.scheduleSave();
  }

  toggleLocalPane(sessionId: string): void {
    this.sessions.update((sessions) =>
      sessions.map((session) =>
        session.id === sessionId ? { ...session, localHidden: !session.localHidden } : session,
      ),
    );
    const session = this.sessions().find((candidate) => candidate.id === sessionId);
    if (inDesktopHost() && session) {
      void SessionsService.SetPaths(
        sessionId,
        session.localPath,
        session.remotePath,
        session.localHidden,
      );
    }
    this.scheduleSave();
  }

  reorder(sessionIds: string[]): void {
    const byId = new Map(this.sessions().map((session) => [session.id, session]));
    this.sessions.set(
      sessionIds
        .map((identifier) => byId.get(identifier))
        .filter((session): session is Session => !!session),
    );
    if (inDesktopHost()) {
      void SessionsService.Reorder(sessionIds);
    }
    this.scheduleSave();
  }

  setFocusedPane(sessionId: string, side: PaneSide): void {
    this.focusedPane.update((panes) => ({ ...panes, [sessionId]: side }));
  }

  focusedPaneOf(sessionId: string): PaneSide {
    return this.focusedPane()[sessionId] ?? 'remote';
  }

  private upsert(session: Session): void {
    this.sessions.update((sessions) => {
      const index = sessions.findIndex((candidate) => candidate.id === session.id);
      if (index < 0) {
        return [...sessions, session];
      }
      const current = sessions[index];
      // An event and a call result can cross: the older snapshot loses.
      if (session.revision < current.revision) {
        return sessions;
      }
      // The window keeps its own view of the paths and the local pane.
      const merged = {
        ...session,
        localPath: current.localPath || session.localPath,
        remotePath: current.remotePath || session.remotePath,
        localHidden: current.localHidden,
      };
      return sessions.map((candidate, position) => (position === index ? merged : candidate));
    });
  }

  private remove(sessionId: string): void {
    const sessions = this.sessions();
    const index = sessions.findIndex((session) => session.id === sessionId);
    if (index < 0) {
      return;
    }
    const remaining = sessions.filter((session) => session.id !== sessionId);
    this.sessions.set(remaining);
    if (this.selectedId() === sessionId) {
      const next = remaining[Math.min(index, remaining.length - 1)];
      this.selectedId.set(next?.id);
    }
    this.scheduleSave();
  }

  private scheduleSave(): void {
    if (!inDesktopHost() || !this.restored()) {
      return;
    }
    clearTimeout(this.saveTimer);
    this.saveTimer = setTimeout(
      () => void SessionsService.SaveTabs(this.selectedId() ?? ''),
      SAVE_TABS_DELAY_MILLISECONDS,
    );
  }
}

/** True when the session can be browsed. */
export function isConnected(session: Session | undefined): boolean {
  return session?.state === SessionState.SessionConnected;
}
