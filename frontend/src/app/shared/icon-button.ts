import { Component, input, output } from '@angular/core';
import { Icon, type IconName } from './icon';
import { TranslatePipe } from './i18n/translate-pipe';

/** A square button showing only an icon, labelled for assistive technology. */
@Component({
  selector: 'app-icon-button',
  imports: [TranslatePipe, Icon],
  template: `
    <button
      type="button"
      [class.active]="active()"
      [class.filled]="filled()"
      [class.danger]="tone() === 'danger'"
      [disabled]="disabled()"
      [attr.title]="label() | t"
      [attr.aria-label]="label() | t"
      (click)="pressed.emit($event)"
    >
      <app-icon [name]="icon()" [size]="size()" [filled]="filled()" />
    </button>
  `,
  styles: `
    button {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 26px;
      height: 26px;
      padding: 0;
      border: none;
      border-radius: var(--radius-sm);
      background: transparent;
      color: var(--color-text-muted);
      cursor: pointer;
    }
    button:hover:not(:disabled) {
      background: var(--color-hover);
      color: var(--color-text-strong);
    }
    button.active {
      background: var(--color-active);
      color: var(--color-text-strong);
    }
    button.filled,
    button.filled:hover:not(:disabled) {
      color: var(--color-accent);
    }
    button.danger:hover:not(:disabled) {
      color: var(--color-danger);
    }
    button:disabled {
      opacity: 0.4;
      cursor: default;
    }
  `,
})
export class IconButton {
  readonly icon = input.required<IconName>();
  readonly label = input.required<string>();
  readonly size = input(16);
  readonly active = input(false);
  /** Draws the icon solid and in the accent color, for a mark that is on. */
  readonly filled = input(false);
  readonly disabled = input(false);
  readonly tone = input<'neutral' | 'danger'>('neutral');
  readonly pressed = output<MouseEvent>();
}
