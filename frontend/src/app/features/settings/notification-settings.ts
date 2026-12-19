import { Component, inject, signal } from '@angular/core';
import { Service as NotificationsService } from '@backend/features/notifications';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SystemNotifications } from './system-notifications';

/** The kinds of notifications, each with its switch. */
const KINDS: { kind: string; label: string; hint: string }[] = [
  { kind: 'batchFinished', label: 'Batch finished', hint: '"42 files uploaded to prod-web-01"' },
  {
    kind: 'batchFailed',
    label: 'Batch finished with failures',
    hint: '"39 of 42 files uploaded, 3 failed"',
  },
  { kind: 'sessionLost', label: 'Connection lost', hint: 'A session could not reconnect' },
  {
    kind: 'promptWaiting',
    label: 'Question waiting',
    hint: 'A host key, a password or an existing file needs an answer',
  },
];

/**
 * A switch per kind of system notification. Notifications only reach the
 * system while the window is in the background; in front, toasts show.
 */
@Component({
  selector: 'app-notification-settings',
  imports: [TranslatePipe, SystemNotifications],
  template: `
    <section>
      <h3 class="card-title">{{ 'Notify me when' | t }}</h3>
      <div class="card">
        @for (entry of kinds; track entry.kind) {
          <label class="row">
            <span class="row-text">
              <span class="row-label">{{ entry.label | t }}</span>
              <span class="row-hint">{{ entry.hint | t }}</span>
            </span>
            <input
              type="checkbox"
              class="switch"
              [checked]="enabled()[entry.kind] ?? true"
              (change)="toggle(entry.kind, $any($event.target).checked)"
            />
          </label>
        }
      </div>
    </section>
    <app-system-notifications />
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class NotificationSettings {
  private readonly toasts = inject(ToastStore);
  protected readonly kinds = KINDS;
  protected readonly enabled = signal<Record<string, boolean>>({});

  constructor() {
    if (inDesktopHost()) {
      void NotificationsService.Kinds().then((kinds) => this.enabled.set(definedFlags(kinds)));
    }
  }

  protected async toggle(kind: string, enabled: boolean): Promise<void> {
    this.enabled.update((current) => ({ ...current, [kind]: enabled }));
    if (!inDesktopHost()) {
      return;
    }
    try {
      await NotificationsService.SetKindEnabled(kind, enabled);
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }
}

function definedFlags(
  kinds: Record<string, boolean | undefined> | null | undefined,
): Record<string, boolean> {
  const flags: Record<string, boolean> = {};
  for (const [kind, enabled] of Object.entries(kinds ?? {})) {
    flags[kind] = enabled ?? true;
  }
  return flags;
}
