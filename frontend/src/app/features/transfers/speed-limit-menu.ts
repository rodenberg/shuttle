import { Component, computed, inject, signal } from '@angular/core';
import { TransfersStore } from '@core/transfers/transfers-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { parseMegabytesPerSecond, SPEED_LIMIT_OPTIONS, speedLimitLabel } from './speed-limits';

type Direction = 'both' | 'upload' | 'download';

/** The speed limit menu of the transfers panel: one limit for both ways, or one each. */
@Component({
  selector: 'app-speed-limit-menu',
  imports: [Icon, TranslatePipe],
  host: { '(document:keydown.escape)': 'open.set(false)' },
  template: `
    <button type="button" class="trigger" (click)="open.set(!open())">
      <app-icon name="cloud" [size]="13" />
      {{ label() | t }}
      <app-icon name="chevronDown" [size]="11" />
    </button>
    @if (open()) {
      <div class="backdrop" (click)="open.set(false)"></div>
      <div class="menu" role="menu">
        <div class="directions">
          @for (choice of directions; track choice.value) {
            <button
              type="button"
              [class.chosen]="direction() === choice.value"
              (click)="direction.set(choice.value)"
            >
              {{ choice.label | t }}
            </button>
          }
        </div>
        @for (option of options; track option.bytesPerSecond) {
          <button
            type="button"
            role="menuitem"
            class="item"
            [class.chosen]="isCurrent(option.bytesPerSecond)"
            (click)="apply(option.bytesPerSecond)"
          >
            {{ option.label | t }}
          </button>
        }
        <form class="custom" (submit)="applyCustom($event)">
          <input
            class="text-input"
            type="text"
            inputmode="decimal"
            [placeholder]="'Custom, MB/s' | t"
            [value]="custom()"
            (input)="custom.set($any($event.target).value)"
          />
          <button type="submit" class="button small">{{ 'Set' | t }}</button>
        </form>
      </div>
    }
  `,
  styles: `
    :host {
      position: relative;
      display: inline-flex;
    }
    .trigger {
      display: inline-flex;
      align-items: center;
      gap: var(--space-3);
      height: 26px;
      padding: 0 var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: 999px;
      background: var(--color-background);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      cursor: pointer;
    }
    .backdrop {
      position: fixed;
      inset: 0;
      z-index: 40;
    }
    .menu {
      position: absolute;
      right: 0;
      bottom: calc(100% + 6px);
      z-index: 41;
      display: flex;
      flex-direction: column;
      width: 220px;
      padding: var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface-raised);
      box-shadow: var(--shadow-overlay);
    }
    .directions {
      display: flex;
      gap: var(--space-2);
      margin-bottom: var(--space-3);
    }
    .directions button,
    .item {
      flex: 1;
      padding: var(--space-3) var(--space-4);
      border: 0;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text);
      font-size: var(--text-sm);
      text-align: left;
      cursor: pointer;
    }
    .directions button {
      text-align: center;
      color: var(--color-text-muted);
    }
    .directions button:hover,
    .item:hover {
      background: var(--color-hover);
    }
    .chosen {
      background: var(--color-accent-soft) !important;
      color: var(--color-text-strong) !important;
    }
    .custom {
      display: flex;
      gap: var(--space-3);
      margin-top: var(--space-3);
    }
    .custom input {
      flex: 1;
      min-width: 0;
    }
  `,
})
export class SpeedLimitMenu {
  private readonly store = inject(TransfersStore);
  protected readonly open = signal(false);
  protected readonly direction = signal<Direction>('both');
  protected readonly custom = signal('');
  protected readonly options = SPEED_LIMIT_OPTIONS;
  protected readonly directions: { value: Direction; label: string }[] = [
    { value: 'both', label: 'Both' },
    { value: 'upload', label: 'Up' },
    { value: 'download', label: 'Down' },
  ];
  private readonly upload = computed(() => this.store.preferences()?.uploadLimit ?? 0);
  private readonly download = computed(() => this.store.preferences()?.downloadLimit ?? 0);
  protected readonly label = computed(() => speedLimitLabel(this.upload(), this.download()));

  protected isCurrent(bytesPerSecond: number): boolean {
    switch (this.direction()) {
      case 'upload':
        return this.upload() === bytesPerSecond;
      case 'download':
        return this.download() === bytesPerSecond;
    }
    return this.upload() === bytesPerSecond && this.download() === bytesPerSecond;
  }

  protected apply(bytesPerSecond: number): void {
    const upload = this.direction() === 'download' ? this.upload() : bytesPerSecond;
    const download = this.direction() === 'upload' ? this.download() : bytesPerSecond;
    void this.store.setSpeedLimits(upload, download);
    this.open.set(false);
  }

  protected applyCustom(event: Event): void {
    event.preventDefault();
    const bytesPerSecond = parseMegabytesPerSecond(this.custom());
    if (bytesPerSecond > 0) {
      this.apply(bytesPerSecond);
      this.custom.set('');
    }
  }
}
