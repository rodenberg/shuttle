import { Component, inject } from '@angular/core';
import type { HistoryEntry } from '@backend/domain';
import { HistoryStore } from '@core/connections/history-store';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { EmptyState } from '@shared/empty-state';
import { formatDate, formatSize, isSetTime } from '@shared/format';
import { addressBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const MILLISECONDS_PER_MINUTE = 60000;

/** The History view: last sessions with date, duration and bytes, and the last quick connections. */
@Component({
  selector: 'app-history-list',
  imports: [EmptyState, ProtocolBadge, TranslatePipe],
  template: `
    @if (history.quick().length > 0) {
      <section class="card">
        <header>
          <span>{{ 'Quick connections' | t }}</span>
        </header>
        @for (entry of history.quick(); track entry.id) {
          <button type="button" class="row" (click)="open(entry)">
            <app-protocol-badge
              [protocol]="badge(entry.protocol, entry.address)"
              [compact]="true"
            />
            <span class="text"
              ><span class="path">{{ entry.address }}</span></span
            >
          </button>
        }
      </section>
    }
    @if (history.sessions().length > 0) {
      <section class="card">
        <header>
          <span>{{ 'Sessions' | t }}</span>
          <button type="button" class="clear" (click)="clear()">
            {{ 'Clear' | t }}
          </button>
        </header>
        @for (entry of history.sessions(); track entry.id) {
          <button type="button" class="row" (click)="open(entry)">
            <app-protocol-badge
              [protocol]="badge(entry.protocol, entry.address)"
              [compact]="true"
            />
            <span class="text">
              <span class="name">{{ entry.name }}</span>
              <span class="path">{{ summary(entry) }}</span>
            </span>
          </button>
        }
      </section>
    } @else if (history.quick().length === 0) {
      <app-empty-state
        icon="history"
        title="No history yet."
        description="Past sessions show here with how long they lasted and what they moved."
      />
    }
  `,
  styleUrl: './sidebar-lists.css',
})
export class HistoryList {
  protected readonly badge = addressBadge;
  protected readonly history = inject(HistoryStore);
  private readonly sessions = inject(SessionsStore);
  private readonly preferences = inject(SessionPreferencesStore);
  private readonly confirmations = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);

  protected summary(entry: HistoryEntry): string {
    const parts = [formatDate(entry.connectedAt)];
    if (isSetTime(entry.disconnectedAt)) {
      const minutes = Math.max(
        1,
        Math.round(
          (new Date(entry.disconnectedAt).getTime() - new Date(entry.connectedAt).getTime()) /
            MILLISECONDS_PER_MINUTE,
        ),
      );
      parts.push(`${minutes} min`);
    }
    const moved = entry.bytesUploaded + entry.bytesDownloaded;
    if (moved > 0) {
      parts.push(formatSize(moved, this.preferences.sizeUnits()));
    }
    return parts.join(' · ');
  }

  protected async open(entry: HistoryEntry): Promise<void> {
    try {
      if (entry.connectionId) {
        await this.sessions.open(entry.connectionId);
      } else {
        await this.sessions.openQuick({
          address: entry.address,
          protocol: entry.protocol,
          port: 0,
          accessKeyId: '',
          secret: '',
        });
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async clear(): Promise<void> {
    const confirmed = await this.confirmations.ask({
      title: 'Clear the history?',
      message:
        'The list of past sessions and quick connections is emptied. Saved connections stay.',
      confirmLabel: 'Clear',
      tone: 'danger',
    });
    if (confirmed) {
      await this.history.clear();
    }
  }
}
