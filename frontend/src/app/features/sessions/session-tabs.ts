import { Component, computed, inject } from '@angular/core';
import type { Session } from '@backend/domain';
import { ConnectionsStore } from '@core/connections/connections-store';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { IconButton } from '@shared/icon-button';
import { ConnectionActions } from '@features/connections/connection-actions';
import { PaneActions } from '@features/file-pane/pane-actions';
import { carriesEntries, readDragged } from '@features/file-pane/pane-drag';
import { SecurityChip } from './security-chip';
import { SessionClosing } from './session-closing';
import { SessionTab } from './session-tab';
import { isLive } from './session-state';

/** How long entries hover a tab before it opens. */
const DRAG_HOVER_MILLISECONDS = 600;
const TAB_DRAG_TYPE = 'application/x-shuttle-tab';

/** The tabs of the open sessions and the tools of the selected one. */
@Component({
  selector: 'app-session-tabs',
  imports: [SessionTab, IconButton, SecurityChip],
  template: `
    <div class="tabs" role="tablist">
      @for (session of sessions.sessions(); track session.id) {
        <app-session-tab
          [session]="session"
          [selected]="session.id === sessions.selectedId()"
          draggable="true"
          (click)="sessions.select(session.id)"
          [starred]="starred(session)"
          (closed)="closing.close(session)"
          (starToggled)="toggleStar(session)"
          (contextmenu)="menu($event, session)"
          (dragstart)="dragTab($event, session)"
          (dragover)="dragOver($event, session)"
          (dragleave)="dragLeave($event)"
          (drop)="drop($event, session)"
        />
      }
      <app-icon-button icon="plus" label="New tab" (pressed)="panels.openPalette('connections')" />
    </div>
    @if (selected(); as session) {
      <div class="tools">
        @if (session.security) {
          <app-security-chip [session]="session" />
        }
        <app-icon-button
          icon="compare"
          label="Compare the two folders"
          [disabled]="session.state !== 'connected'"
          (pressed)="panels.compareOpen.set(true)"
        />
        <app-icon-button
          icon="columns"
          label="Show the local pane"
          [active]="!session.localHidden"
          (pressed)="sessions.toggleLocalPane(session.id)"
        />
        @if (live(session)) {
          <app-icon-button
            icon="plug"
            label="Disconnect"
            (pressed)="sessions.disconnect(session.id)"
          />
        } @else {
          <app-icon-button
            icon="reconnect"
            label="Reconnect"
            (pressed)="sessions.reconnect(session.id)"
          />
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      min-height: var(--tab-bar-height);
    }
    .tabs {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-3);
      min-width: 0;
      overflow-x: auto;
      scrollbar-width: none;
    }
    .tools {
      display: flex;
      flex: none;
      align-items: center;
      gap: var(--space-2);
    }
  `,
})
export class SessionTabs {
  protected readonly sessions = inject(SessionsStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly closing = inject(SessionClosing);
  private readonly menus = inject(ContextMenuStore);
  private readonly panes = inject(ActivePaneStore);
  private readonly actions = inject(PaneActions);
  private readonly connections = inject(ConnectionsStore);
  private readonly connectionActions = inject(ConnectionActions);
  protected readonly selected = computed(() => this.sessions.selected());
  protected readonly live = isLive;
  private hoverTimer: ReturnType<typeof setTimeout> | undefined;

  protected starred(session: Session): boolean {
    return !!this.connections.byId(session.connectionId)?.starred;
  }

  /** Stars the saved connection of a tab; a quick one is saved first, with the star. */
  protected toggleStar(session: Session): void {
    const connection = this.connections.byId(session.connectionId);
    if (connection) {
      void this.connectionActions.toggleStar(connection);
      return;
    }
    this.panels.openEditor({
      protocol: session.protocol,
      fromSessionId: session.id,
      starred: true,
    });
  }

  protected menu(event: MouseEvent, session: Session): void {
    const live = isLive(session);
    this.menus.openAt(event, [
      ...(session.quick
        ? [
            {
              label: 'Save this connection…',
              icon: 'star' as const,
              run: () =>
                this.panels.openEditor({ protocol: session.protocol, fromSessionId: session.id }),
            },
            {},
          ]
        : [
            {
              label: this.starred(session) ? 'Remove the star' : 'Star this connection',
              icon: 'star' as const,
              run: () => this.toggleStar(session),
            },
            {},
          ]),
      {
        label: 'Show the log',
        icon: 'terminal',
        run: () => {
          this.sessions.select(session.id);
          this.panels.showLog();
        },
      },
      {
        label: 'Reconnect',
        icon: 'reconnect',
        run: () => void this.sessions.reconnect(session.id),
      },
      {
        label: 'Disconnect',
        icon: 'plug',
        disabled: !live,
        run: () => void this.sessions.disconnect(session.id),
      },
      {},
      { label: 'Close', icon: 'close', hint: '⌘W', run: () => void this.closing.close(session) },
    ]);
  }

  protected dragTab(event: DragEvent, session: Session): void {
    event.dataTransfer?.setData(TAB_DRAG_TYPE, session.id);
  }

  protected dragOver(event: DragEvent, session: Session): void {
    const types = event.dataTransfer?.types ?? [];
    if (types.includes(TAB_DRAG_TYPE)) {
      event.preventDefault();
      return;
    }
    if (!carriesEntries(event)) {
      return;
    }
    event.preventDefault();
    const element = event.currentTarget as HTMLElement;
    if (!element.classList.contains('drop-hover')) {
      element.classList.add('drop-hover');
      clearTimeout(this.hoverTimer);
      this.hoverTimer = setTimeout(() => this.sessions.select(session.id), DRAG_HOVER_MILLISECONDS);
    }
  }

  protected dragLeave(event: DragEvent): void {
    (event.currentTarget as HTMLElement).classList.remove('drop-hover');
    clearTimeout(this.hoverTimer);
  }

  protected drop(event: DragEvent, session: Session): void {
    this.dragLeave(event);
    const movedTab = event.dataTransfer?.getData(TAB_DRAG_TYPE);
    if (movedTab) {
      event.preventDefault();
      this.reorder(movedTab, session.id);
      return;
    }
    const dragged = readDragged(event);
    if (!dragged || dragged.sessionId === session.id || session.state !== 'connected') {
      return;
    }
    event.preventDefault();
    const folder =
      this.panes.pane(session.id, 'remote')?.path() ||
      session.remotePath ||
      session.homePath ||
      '/';
    void this.actions.drop(dragged, { sessionId: session.id, side: 'remote', folder }, false);
  }

  private reorder(movedId: string, beforeId: string): void {
    if (movedId === beforeId) {
      return;
    }
    const identifiers = this.sessions
      .sessions()
      .map((session) => session.id)
      .filter((identifier) => identifier !== movedId);
    identifiers.splice(identifiers.indexOf(beforeId), 0, movedId);
    this.sessions.reorder(identifiers);
  }
}
