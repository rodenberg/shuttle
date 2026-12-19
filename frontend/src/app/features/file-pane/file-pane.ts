import {
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import type { Entry, Session } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { ContextMenuStore } from '@core/dialogs/context-menu-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { ActivePaneStore } from '@core/workspace/active-pane-store';
import { EmptyState } from '@shared/empty-state';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { onMacOS } from '@core/runtime/desktop-host';
import { FileTable, type RowEvent } from './file-table';
import { PaneFooter } from './pane-footer';
import { PaneHeader } from './pane-header';
import { PaneActions } from './pane-actions';
import { PaneFileActions } from './pane-file-actions';
import { PaneKeyboard } from './pane-keyboard';
import { PaneMenu } from './pane-menu';
import { carriesEntries, readDragged, writeDragged } from './pane-drag';
import { clickSelection } from './pane-selection';
import { isFolder } from './pane-sorting';
import { PaneStore } from './pane-store';
import { notConnectedText, remotePaneAction } from './pane-connection';
import { PanelsStore } from '@core/workspace/panels-store';
import { NativeDrag } from './native-drag';
import type { PaneSide } from './pane-paths';

/** Fewer visible rows than this with a prefix filter loads more pages (S3). */
const FILTER_FILL_ROWS = 50;

/** One file list: the local disk or the remote side of a session. */
@Component({
  selector: 'app-file-pane',
  imports: [PaneHeader, FileTable, PaneFooter, EmptyState, TranslatePipe],
  providers: [PaneStore, PaneKeyboard],
  host: {
    '[class.loading]': 'store.loading()',
    '[class.dimmed]': 'dimmed()',
    '[class.drag-over]': 'dragHover()',
    'data-file-drop-target': '',
    '[attr.data-drop-session]': 'store.backendSessionId()',
    '[attr.data-drop-target]': 'side()',
    '[attr.data-drop-folder]': 'store.path()',
    '(focusin)': 'focused()',
    '(keydown)': 'keyboard.handle($event)',
    '(dragover)': 'dragOver($event)',
    '(dragleave)': 'dragLeave($event)',
    '(drop)': 'drop($event, undefined)',
  },
  template: `
    <app-pane-header [pane]="store" />
    <div class="progress-line"></div>
    <app-file-table
      [pane]="store"
      (rowClick)="click($event)"
      (rowOpen)="open($event)"
      (rowMenu)="menu($event)"
      (rowDrag)="dragStart($event.entry, $event.event)"
      (rowDragOver)="dragOverRow($event.entry, $event.event)"
      (rowDrop)="drop($event.event, $event.entry)"
      (background)="backgroundMenu($event)"
      (renamed)="files.rename(store, $event.entry, $event.name)"
    >
      @if (emptyTitle(); as title) {
        <app-empty-state
          class="empty"
          [title]="title"
          [description]="emptyDescription()"
          [icon]="emptyIcon()"
        >
          @switch (remoteAction()) {
            @case ('connect') {
              <button type="button" class="button primary" (click)="openEditor()">
                {{ 'Connect…' | t }}
              </button>
            }
            @case ('reconnect') {
              <button type="button" class="button primary" (click)="reconnect()">
                {{ 'Reconnect' | t }}
              </button>
            }
            @case ('retry') {
              <button type="button" class="button primary" (click)="reconnect()">
                {{ 'Retry' | t }}
              </button>
            }
          }
        </app-empty-state>
      }
    </app-file-table>
    <app-pane-footer [pane]="store" />
  `,
  styleUrl: './file-pane.css',
})
export class FilePane {
  readonly session = input.required<Session>();
  readonly side = input.required<PaneSide>();
  protected readonly store = inject(PaneStore);
  protected readonly keyboard = inject(PaneKeyboard);
  protected readonly files = inject(PaneFileActions);
  private readonly actions = inject(PaneActions);
  private readonly paneMenu = inject(PaneMenu);
  private readonly menus = inject(ContextMenuStore);
  private readonly sessions = inject(SessionsStore);
  private readonly panes = inject(ActivePaneStore);
  private readonly panels = inject(PanelsStore);
  private readonly nativeDrag = inject(NativeDrag);

  private readonly connected = computed(
    () => this.side() === 'local' || this.session().state === 'connected',
  );
  protected readonly dimmed = computed(
    () => this.side() === 'remote' && !this.connected() && this.store.loaded(),
  );
  protected readonly remoteAction = computed(() =>
    this.side() === 'remote' ? remotePaneAction(this.session(), !!this.store.error()) : '',
  );
  protected readonly emptyTitle = computed(() => {
    const state = this.session().state;
    if (this.side() === 'remote' && !this.store.loaded()) {
      if (state === 'connecting' || state === 'reconnecting') {
        return 'Connecting…';
      }
      if (state === 'failed') {
        return 'Could not connect';
      }
      if (state === 'disconnected') {
        return 'Disconnected';
      }
    }
    if (this.store.error()) {
      return 'This folder cannot be listed';
    }
    if (!this.store.loaded() || this.store.visible().length > 0) {
      return '';
    }
    return this.store.entries().length > 0 ? 'Nothing matches the filter' : 'This folder is empty';
  });
  protected readonly emptyDescription = computed(() => {
    const error = this.store.error();
    if (error) {
      return error.message;
    }
    if (this.store.loaded()) {
      return '';
    }
    const session = this.session();
    if (session.failureMessage) {
      return session.failureMessage;
    }
    return this.side() === 'remote' && session.state === 'disconnected'
      ? notConnectedText(session)
      : '';
  });
  protected readonly emptyIcon = computed(() =>
    this.store.error() || this.session().state === 'failed'
      ? 'warning'
      : this.store.loaded()
        ? 'folderOpen'
        : 'plug',
  );

  constructor() {
    const destroy = inject(DestroyRef);
    effect(() => {
      const session = this.session();
      const side = this.side();
      untracked(() => this.attach(session, side));
    });
    destroy.onDestroy(() => this.unregister?.());
    // Loads the remote side once the session connects, and again after a reconnection.
    effect(() => {
      const connected = this.connected();
      untracked(() => {
        if (connected && this.side() === 'remote') {
          void this.store.load(this.store.path() || this.startPath());
        }
      });
    });
    effect(() => {
      const path = this.store.path();
      untracked(() => this.rememberPath(path));
    });
    effect(() => {
      if (
        this.store.filter() &&
        this.store.nextToken() &&
        this.store.visible().length < FILTER_FILL_ROWS
      ) {
        untracked(() => void this.store.loadMore());
      }
    });
  }

  private unregister: (() => void) | undefined;

  private attach(session: Session, side: PaneSide): void {
    const first = !this.unregister;
    this.store.configure(session, side);
    if (first) {
      this.unregister = this.panes.register(this.store);
      void this.loadHome();
    }
  }

  private async loadHome(): Promise<void> {
    if (this.side() === 'remote') {
      return;
    }
    this.store.home.set(inDesktopHost() ? await SessionsService.LocalHome() : '/Users/you');
    await this.store.load(this.startPath());
  }

  private startPath(): string {
    const session = this.session();
    if (this.side() === 'local') {
      return session.localPath || this.store.home() || '/';
    }
    return session.remotePath || session.homePath || '/';
  }

  private rememberPath(path: string): void {
    if (!path) {
      return;
    }
    const session = this.session();
    const local = this.side() === 'local' ? path : session.localPath;
    const remote = this.side() === 'remote' ? path : session.remotePath;
    if (local !== session.localPath || remote !== session.remotePath) {
      this.sessions.setPaths(session.id, local, remote);
    }
  }

  protected focused(): void {
    this.sessions.setFocusedPane(this.session().id, this.side());
  }

  protected click({ entry, event }: RowEvent): void {
    const toggle = onMacOS() ? event.metaKey : event.ctrlKey;
    this.store.setSelection(
      clickSelection(this.store.selection(), this.store.visible(), entry.path, {
        shift: event.shiftKey,
        toggle,
      }),
    );
  }

  protected open({ entry }: RowEvent): void {
    if (entry.kind === 'file' && entry.name.endsWith('/')) {
      return;
    }
    void this.actions.open(this.store, entry);
  }

  protected menu({ entry, event }: RowEvent): void {
    if (!this.store.selection().paths.has(entry.path)) {
      this.store.selectOnly(entry.path);
    }
    this.menus.openAt(event, this.paneMenu.forSelection(this.store));
  }

  protected backgroundMenu(event: MouseEvent): void {
    this.store.setSelection({ paths: new Set(), anchor: undefined, cursor: undefined });
    this.menus.openAt(event, this.paneMenu.forFolder(this.store));
  }

  protected dragStart(entry: Entry, event: DragEvent): void {
    if (!this.store.selection().paths.has(entry.path)) {
      this.store.selectOnly(entry.path);
    }
    const selected = this.store.selectedEntries();
    const dragged = {
      sessionId: this.session().id,
      side: this.side(),
      folder: this.store.path(),
      targets: selected.map((item) => ({ path: item.path, isFolder: isFolder(item) })),
    };
    // On macOS the drag is a native one, which can also leave for Finder.
    const items = selected.map((item) => ({
      path: item.path,
      name: item.name,
      isFolder: isFolder(item),
    }));
    if (
      this.nativeDrag.start(dragged, items, this.store.backendSessionId(), this.side() === 'remote')
    ) {
      event.preventDefault();
      return;
    }
    writeDragged(event, dragged);
  }

  /** True while entries of a pane are dragged over this one. */
  protected readonly dragHover = signal(false);

  protected dragOver(event: DragEvent): void {
    if (carriesEntries(event) && this.connected()) {
      this.dragHover.set(true);
      event.preventDefault();
      if (event.dataTransfer) {
        event.dataTransfer.dropEffect = event.altKey ? 'copy' : 'move';
      }
    }
  }

  protected dragOverRow(entry: Entry, event: DragEvent): void {
    if (carriesEntries(event) && isFolder(entry) && this.connected()) {
      event.preventDefault();
      event.stopPropagation();
      (event.currentTarget as HTMLElement).classList.add('drop-target');
    }
  }

  protected dragLeave(event: DragEvent): void {
    const host = event.currentTarget as HTMLElement;
    if (!host.contains(event.relatedTarget as Node | null)) {
      this.dragHover.set(false);
    }
  }

  protected drop(event: DragEvent, entry: Entry | undefined): void {
    this.dragHover.set(false);
    const dragged = readDragged(event);
    (event.currentTarget as HTMLElement | null)?.classList.remove('drop-target');
    if (!dragged || !this.connected()) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const folder = entry && isFolder(entry) ? entry.path : this.store.path();
    void this.actions.drop(
      dragged,
      { sessionId: this.session().id, side: this.side(), folder },
      event.altKey,
    );
  }

  /** A quick tab has nothing saved: the editor opens filled from it. */
  protected openEditor(): void {
    const session = this.session();
    this.panels.openEditor({ protocol: session.protocol, fromSessionId: session.id });
  }

  protected reconnect(): void {
    if (this.connected()) {
      void this.store.refresh();
    } else {
      void this.sessions.reconnect(this.session().id);
    }
  }
}
