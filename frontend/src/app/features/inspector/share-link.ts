import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import type { ShareLink as Link } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { readFailure } from '@core/runtime/failure';
import { TransfersStore } from '@core/transfers/transfers-store';
import { copyText } from '@shared/clipboard';
import { IconButton } from '@shared/icon-button';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { InspectorStore } from './inspector-store';

type Expiry = '3600' | '86400' | '604800' | 'custom';

const SECONDS_PER_HOUR = 3600;
const MAXIMUM_HOURS = 168;
const DEFAULT_SECONDS = 86400;

/** A presigned link to the object, with an expiry of up to 7 days. */
@Component({
  selector: 'app-share-link',
  imports: [SegmentedControl, IconButton, TranslatePipe],
  template: `
    <h4>{{ 'Share link' | t }}</h4>
    <p class="label">{{ 'Expires in' | t }}</p>
    <app-segmented-control [options]="options" [value]="expiry()" (valueChange)="choose($event)" />
    @if (expiry() === 'custom') {
      <label class="hours">
        <input
          type="number"
          min="1"
          [max]="maximumHours"
          [value]="hours()"
          (change)="setHours($any($event.target).value)"
        />
        {{ 'hours (7 days at most)' | t }}
      </label>
    }
    @if (link(); as current) {
      <div class="link">
        <span [attr.title]="current.address">{{ current.address }}</span>
        <app-icon-button
          icon="copy"
          label="Copy the link"
          [size]="14"
          (pressed)="copy(current.address)"
        />
      </div>
      <p class="note">
        {{ 'Signed with the credentials of this connection. Valid until' | t }}
        {{ until(current.expires) }}.
        {{ 'Anyone with the link can download the object.' | t }}
      </p>
      @if (current.temporary || inspector.session()?.temporaryCredentials) {
        <p class="note warning">
          {{
            'This connection uses temporary credentials: the link stops working when they expire, whatever the expiry says.'
              | t
          }}
        </p>
      }
    } @else if (failure()) {
      <p class="note warning">{{ failure() }}</p>
    }
  `,
  styleUrl: './inspector.css',
  styles: `
    .label {
      margin: 0 0 var(--space-3);
      font-size: var(--text-sm);
    }
    .hours {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin-top: var(--space-4);
      font-size: var(--text-sm);
    }
    .hours input {
      width: 64px;
      height: 26px;
      padding: 0 var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      color: var(--color-text);
    }
    .link {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin-top: var(--space-5);
      padding: var(--space-3) var(--space-3) var(--space-3) var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
    }
    .link span {
      flex: 1;
      overflow: hidden;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  `,
})
export class ShareLink {
  protected readonly inspector = inject(InspectorStore);
  private readonly transfers = inject(TransfersStore);
  private readonly toasts = inject(ToastStore);
  protected readonly maximumHours = MAXIMUM_HOURS;
  protected readonly options: SegmentOption<Expiry>[] = [
    { value: '3600', label: '1 hour' },
    { value: '86400', label: '1 day' },
    { value: '604800', label: '7 days' },
    { value: 'custom', label: 'Custom' },
  ];
  protected readonly hours = signal(24);
  protected readonly expiry = signal<Expiry>(this.defaultExpiry());
  protected readonly link = signal<Link | undefined>(undefined);
  protected readonly failure = signal('');
  private readonly seconds = computed(() =>
    this.expiry() === 'custom' ? this.hours() * SECONDS_PER_HOUR : Number(this.expiry()),
  );

  constructor() {
    effect(() => {
      const entry = this.inspector.entry();
      const sessionId = this.inspector.session()?.id;
      const seconds = this.seconds();
      untracked(() => {
        if (entry && sessionId) {
          void this.generate(sessionId, entry.path, seconds);
        }
      });
    });
  }

  protected choose(value: Expiry): void {
    this.expiry.set(value);
  }

  protected setHours(value: string): void {
    const hours = Math.round(Number(value));
    this.hours.set(Math.max(1, Math.min(MAXIMUM_HOURS, Number.isFinite(hours) ? hours : 1)));
  }

  protected async copy(address: string): Promise<void> {
    await copyText(address);
    this.toasts.show('Link copied', 'success');
  }

  protected until(expires: string): string {
    return new Date(expires).toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  private async generate(sessionId: string, path: string, seconds: number): Promise<void> {
    this.link.set(undefined);
    this.failure.set('');
    if (!inDesktopHost()) {
      return;
    }
    try {
      this.link.set(await SessionsService.ShareLink(sessionId, path, seconds));
    } catch (error) {
      this.failure.set(readFailure(error).message);
    }
  }

  private defaultExpiry(): Expiry {
    const seconds = this.transfers.preferences()?.shareLinkSeconds ?? DEFAULT_SECONDS;
    const match = this.options.find((option) => option.value === String(seconds));
    if (!match) {
      this.hours.set(Math.round(seconds / SECONDS_PER_HOUR));
    }
    return match ? match.value : 'custom';
  }
}
