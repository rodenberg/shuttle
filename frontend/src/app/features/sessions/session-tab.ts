import { Component, computed, input, output } from '@angular/core';
import type { Session } from '@backend/domain';
import { IconButton } from '@shared/icon-button';
import { addressBadge, ProtocolBadge } from '@shared/protocol-badge';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const MIDDLE_BUTTON = 1;

/**
 * One tab: protocol badge, name, state dot and color line. The selected tab
 * also has its star and close buttons; on the others the close button takes
 * the place of the dot on hover.
 */
@Component({
  selector: 'app-session-tab',
  imports: [ProtocolBadge, IconButton, TranslatePipe],
  host: {
    role: 'tab',
    '[attr.aria-selected]': 'selected()',
    '[class.selected]': 'selected()',
    '(mousedown)': 'preventScrolling($event)',
    '(auxclick)': 'auxiliary($event)',
  },
  template: `
    <app-protocol-badge [protocol]="badge()" [insecure]="session().insecure" [compact]="true" />
    <span class="name" [attr.title]="session().address">{{ session().name }}</span>
    <span class="actions">
      <span
        class="dot"
        [attr.data-state]="session().state"
        [attr.title]="session().state | t"
      ></span>
      @if (selected()) {
        <app-icon-button
          icon="star"
          [label]="starLabel()"
          [size]="14"
          [filled]="starred()"
          (pressed)="toggleStar($event)"
        />
      }
      <app-icon-button
        class="close"
        icon="close"
        label="Close the tab"
        [size]="12"
        (pressed)="close($event)"
      />
    </span>
    @if (session().color) {
      <span class="color" [style.background]="color()"></span>
    }
  `,
  styles: `
    :host {
      position: relative;
      display: inline-flex;
      flex: none;
      align-items: center;
      gap: var(--space-4);
      height: 34px;
      padding: 0 var(--space-3) 0 var(--space-4);
      border: 1px solid transparent;
      border-radius: var(--radius-md);
      color: var(--color-text-muted);
      cursor: pointer;
      user-select: none;
    }
    :host(:hover) {
      background: var(--color-hover);
    }
    :host(.selected) {
      border-color: var(--color-border);
      background: var(--color-surface);
      color: var(--color-text-strong);
    }
    :host(.drop-hover) {
      border-color: var(--color-accent);
    }
    .name {
      max-width: 180px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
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
    .actions {
      position: relative;
      display: inline-flex;
      align-items: center;
    }
    :host(.selected) .dot {
      margin-right: var(--space-2);
    }
    :host(:not(.selected)) .actions {
      justify-content: center;
      width: 12px;
    }
    :host(:not(.selected)) .close {
      position: absolute;
      opacity: 0;
    }
    :host(:not(.selected):hover) .close {
      opacity: 1;
    }
    :host(:not(.selected):hover) .dot {
      opacity: 0;
    }
    .color {
      position: absolute;
      left: var(--space-4);
      right: var(--space-4);
      bottom: -1px;
      height: 2px;
      border-radius: 1px;
    }
  `,
})
export class SessionTab {
  protected readonly badge = computed(() =>
    addressBadge(this.session().protocol, this.session().address),
  );
  readonly session = input.required<Session>();
  readonly selected = input(false);
  readonly starred = input(false);
  readonly closed = output<void>();
  readonly starToggled = output<void>();
  protected readonly color = computed(() => `var(--color-label-${this.session().color})`);

  protected readonly starLabel = computed(() =>
    this.session().quick
      ? 'Save and star this connection…'
      : this.starred()
        ? 'Remove the star'
        : 'Star this connection',
  );

  protected toggleStar(event: MouseEvent): void {
    event.stopPropagation();
    this.starToggled.emit();
  }

  protected preventScrolling(event: MouseEvent): void {
    if (event.button === MIDDLE_BUTTON) {
      event.preventDefault();
    }
  }

  /** A click of the mouse wheel closes the tab, as in a browser. */
  protected auxiliary(event: MouseEvent): void {
    if (event.button === MIDDLE_BUTTON) {
      event.preventDefault();
      this.closed.emit();
    }
  }

  protected close(event: MouseEvent): void {
    event.stopPropagation();
    this.closed.emit();
  }
}
