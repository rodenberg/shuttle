import { Component, computed, inject, input, signal } from '@angular/core';
import type { Transfer } from '@backend/domain';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { EmptyState } from '@shared/empty-state';
import { folderOf } from './transfer-labels';
import { TransferFailureDetail } from './transfer-failure-detail';
import { TransferRow } from './transfer-row';

/** Height of a row, its border included: the list is virtual. */
const ROW_HEIGHT = 39;
/** Rows drawn above and under the visible ones. */
const OVERSCAN = 8;
/** Lists shorter than this are drawn whole. */
const VIRTUAL_FROM = 200;

/**
 * The transfers of one tab. Long lists draw only the visible rows; a list
 * with an expanded failure is drawn whole.
 */
@Component({
  selector: 'app-transfer-list',
  imports: [TransferRow, TransferFailureDetail, EmptyState],
  host: { '(scroll)': 'scrollTop.set($any($event.target).scrollTop)' },
  template: `
    @if (transfers().length === 0) {
      <app-empty-state icon="swap" [title]="emptyText()" />
    } @else {
      <div class="spacer" [style.height.px]="before()"></div>
      @for (transfer of visible(); track transfer.id; let position = $index) {
        <app-transfer-row
          [transfer]="transfer"
          [expanded]="expanded() === transfer.id"
          [attr.draggable]="transfer.status === 'queued' || transfer.status === 'paused'"
          (dragstart)="dragged = transfer.id"
          (dragover)="allowDrop($event, position)"
          (drop)="drop($event, position)"
          (toggled)="toggle(transfer.id)"
          (showInPane)="showInPane(transfer)"
        />
        @if (expanded() === transfer.id) {
          <app-transfer-failure-detail [transfer]="transfer" (showInPane)="showInPane(transfer)" />
        }
      }
      <div class="spacer" [style.height.px]="after()"></div>
    }
  `,
  styles: `
    :host {
      display: block;
      overflow: auto;
    }
    .spacer {
      flex: none;
    }
  `,
})
export class TransferList {
  readonly transfers = input.required<Transfer[]>();
  readonly emptyText = input('Nothing is transferring. Drag files between the panes to start.');

  private readonly store = inject(TransfersStore);
  private readonly sessions = inject(SessionsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly scrollTop = signal(0);
  protected readonly expanded = signal<string | undefined>(undefined);
  protected dragged: string | undefined;

  private readonly virtual = computed(
    () => this.transfers().length >= VIRTUAL_FROM && !this.expanded(),
  );
  private readonly first = computed(() =>
    this.virtual() ? Math.max(0, Math.floor(this.scrollTop() / ROW_HEIGHT) - OVERSCAN) : 0,
  );
  private readonly last = computed(() => {
    if (!this.virtual()) {
      return this.transfers().length;
    }
    const visibleRows = Math.ceil(window.innerHeight / ROW_HEIGHT);
    return Math.min(this.transfers().length, this.first() + visibleRows + OVERSCAN * 2);
  });
  protected readonly visible = computed(() => this.transfers().slice(this.first(), this.last()));
  protected readonly before = computed(() => this.first() * ROW_HEIGHT);
  protected readonly after = computed(() => (this.transfers().length - this.last()) * ROW_HEIGHT);

  protected toggle(identifier: string): void {
    this.expanded.set(this.expanded() === identifier ? undefined : identifier);
  }

  protected allowDrop(event: DragEvent, position: number): void {
    if (this.dragged && this.first() + position === 0) {
      event.preventDefault();
    }
  }

  /** A queued transfer dropped on the first row moves to the top of the queue. */
  protected drop(event: DragEvent, position: number): void {
    event.preventDefault();
    if (this.dragged && this.first() + position === 0) {
      void this.store.moveToTop(this.dragged);
    }
    this.dragged = undefined;
  }

  /** Selects the session of the transfer and opens its two folders. */
  protected showInPane(transfer: Transfer): void {
    const session = this.sessions
      .sessions()
      .find((candidate) => candidate.id === transfer.sessionId);
    if (!session) {
      this.toasts.show('The tab of this transfer is closed', 'warning');
      return;
    }
    this.sessions.select(session.id);
    this.sessions.setPaths(session.id, folderOf(transfer.localPath), folderOf(transfer.remotePath));
  }
}
