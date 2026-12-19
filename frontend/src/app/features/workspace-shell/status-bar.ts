import { Component, computed, inject, signal } from '@angular/core';
import { EditsStore } from '@core/editing/edits-store';
import { NotificationHistoryStore } from '@core/notifications/notification-history-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { formatElapsed, formatSpeed } from '@shared/format';
import { Icon } from '@shared/icon';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { EditingPopover } from '@features/editing/editing-popover';
import { NotificationPanel } from './notification-panel';

const CLOCK_INTERVAL_MILLISECONDS = 30000;

/**
 * The bottom bar: the selected session, files open for editing, running
 * operations, live speeds, the queue and the notification bell.
 */
@Component({
  selector: 'app-status-bar',
  imports: [Icon, IconButton, TranslatePipe, EditingPopover, NotificationPanel],
  template: `
    @if (session(); as current) {
      @if (current.color) {
        <span
          class="color-bar"
          [style.background]="'var(--color-label-' + current.color + ')'"
        ></span>
      }
      <span class="session">
        <span class="dot" [attr.data-state]="current.state"></span>
        <span>{{ current.name }} · {{ protocolLabel() }}</span>
        @if (current.state === 'connected') {
          <span class="muted">· {{ 'connected' | t }} {{ elapsed() }}</span>
        } @else {
          <span class="muted">· {{ current.state | t }}</span>
        }
      </span>
    }
    @if (edits.count() > 0) {
      <button type="button" class="pill" (click)="editingOpen.set(!editingOpen())">
        <app-icon name="edit" [size]="12" />
        {{ edits.count() }}
        {{ (edits.count() === 1 ? 'file open for editing' : 'files open for editing') | t }}
      </button>
      @if (editingOpen()) {
        <app-editing-popover (closed)="editingOpen.set(false)" />
      }
    }
    @for (operation of operations.running(); track operation.operationId) {
      <span class="pill">
        {{ operation.title }}
        @if (operation.total > 0) {
          ({{ operation.done }}/{{ operation.total }})
        }
        <button type="button" class="link" (click)="operations.cancel(operation.operationId)">
          {{ 'Stop' | t }}
        </button>
      </span>
    }
    <span class="spacer"></span>
    <span class="speed"><app-icon name="up" [size]="12" /> {{ upload() }}</span>
    <span class="speed"><app-icon name="down" [size]="12" /> {{ download() }}</span>
    <button type="button" class="queue" [class.failed]="summary().failed > 0" (click)="openQueue()">
      {{ queueText() }}
    </button>
    <span class="bell">
      <app-icon-button
        icon="bell"
        label="Notifications"
        [size]="14"
        (pressed)="toggleNotifications()"
      />
      @if (notifications.unread() > 0) {
        <span class="unread">{{ notifications.unread() }}</span>
      }
      @if (notificationsOpen()) {
        <app-notification-panel (closed)="notificationsOpen.set(false)" />
      }
    </span>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      align-items: center;
      gap: var(--space-5);
      height: var(--status-bar-height);
      padding: 0 var(--space-5) 0 var(--space-6);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      white-space: nowrap;
    }
    .color-bar {
      position: absolute;
      left: 0;
      top: 6px;
      bottom: 6px;
      width: 3px;
      border-radius: 0 2px 2px 0;
    }
    .session {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
    }
    .dot {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--color-status-idle);
    }
    .dot[data-state='connected'] {
      background: var(--color-success);
    }
    .dot[data-state='connecting'] {
      background: var(--color-info);
    }
    .dot[data-state='reconnecting'] {
      background: var(--color-warning);
    }
    .dot[data-state='failed'] {
      background: var(--color-danger);
    }
    .pill {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      padding: 2px var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: 999px;
      background: transparent;
      color: inherit;
      font-size: var(--text-xs);
    }
    button.pill,
    .queue {
      cursor: pointer;
    }
    .link {
      border: 0;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
      font-size: var(--text-xs);
    }
    .spacer {
      flex: 1;
    }
    .speed {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      font-variant-numeric: tabular-nums;
    }
    .queue {
      border: 0;
      background: none;
      color: inherit;
      font-size: var(--text-sm);
    }
    .queue.failed {
      color: var(--color-danger);
    }
    .bell {
      position: relative;
      display: inline-flex;
    }
    .unread {
      position: absolute;
      top: -2px;
      right: -4px;
      min-width: 13px;
      height: 13px;
      padding: 0 3px;
      border-radius: 999px;
      background: var(--color-accent);
      color: var(--color-on-accent);
      font-size: 9px;
      line-height: 13px;
      text-align: center;
      pointer-events: none;
    }
    .muted {
      color: var(--color-text-subtle);
    }
  `,
})
export class StatusBar {
  private readonly sessions = inject(SessionsStore);
  private readonly transfers = inject(TransfersStore);
  private readonly panels = inject(PanelsStore);
  private readonly preferences = inject(SessionPreferencesStore);
  protected readonly edits = inject(EditsStore);
  protected readonly operations = inject(OperationsStore);
  protected readonly notifications = inject(NotificationHistoryStore);
  protected readonly editingOpen = signal(false);
  protected readonly notificationsOpen = signal(false);
  private readonly now = signal(new Date());

  protected readonly session = computed(() => this.sessions.selected());
  protected readonly summary = computed(() => this.transfers.summary());
  protected readonly protocolLabel = computed(() => {
    const session = this.session();
    if (!session) {
      return '';
    }
    if (session.protocol === 's3') {
      return 'S3';
    }
    return session.protocol === 'ftp' ? (session.insecure ? 'FTP' : 'FTPS') : 'SFTP';
  });
  protected readonly elapsed = computed(() =>
    formatElapsed(this.session()?.connectedAt, this.now()),
  );
  protected readonly upload = computed(() =>
    formatSpeed(this.summary().uploadBytesPerSecond, this.preferences.sizeUnits()),
  );
  protected readonly download = computed(() =>
    formatSpeed(this.summary().downloadBytesPerSecond, this.preferences.sizeUnits()),
  );
  protected readonly queueText = computed(() => {
    const summary = this.summary();
    if (summary.failed > 0) {
      return `${summary.failed} failed`;
    }
    if (summary.active === 0 && summary.queued === 0) {
      return summary.paused > 0 ? `${summary.paused} paused` : 'Queue empty';
    }
    return `${summary.active} active · ${summary.queued} queued`;
  });

  constructor() {
    setInterval(() => this.now.set(new Date()), CLOCK_INTERVAL_MILLISECONDS);
  }

  protected openQueue(): void {
    const summary = this.summary();
    this.panels.showTransfers(
      summary.failed > 0 ? 'failed' : summary.active > 0 ? 'active' : 'queued',
    );
  }

  protected toggleNotifications(): void {
    const opening = !this.notificationsOpen();
    this.notificationsOpen.set(opening);
    if (opening) {
      void this.notifications.markAllRead();
    }
  }
}
