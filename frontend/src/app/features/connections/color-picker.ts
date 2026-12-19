import { Component, model } from '@angular/core';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { COLOR_LABELS } from './connection-draft';

/** The label color of a connection: none or one of seven. Red marks production. */
@Component({
  selector: 'app-color-picker',
  imports: [TranslatePipe],
  template: `
    <div class="swatches" role="radiogroup" [attr.aria-label]="'Label color' | t">
      <button
        type="button"
        role="radio"
        class="swatch none"
        [attr.aria-checked]="value() === ''"
        [attr.aria-label]="'No color' | t"
        [title]="'No color' | t"
        (click)="value.set('')"
      ></button>
      @for (color of colors; track color) {
        <button
          type="button"
          role="radio"
          class="swatch"
          [style.background]="'var(--color-label-' + color + ')'"
          [attr.aria-checked]="value() === color"
          [attr.aria-label]="color | t"
          [title]="color | t"
          (click)="value.set(color)"
        ></button>
      }
    </div>
  `,
  styles: `
    .swatches {
      display: flex;
      gap: var(--space-3);
    }
    .swatch {
      width: 20px;
      height: 20px;
      padding: 0;
      border: 2px solid transparent;
      border-radius: 50%;
      cursor: pointer;
      outline-offset: 2px;
    }
    .swatch.none {
      border: 1px dashed var(--color-border-strong);
      background: transparent;
    }
    .swatch[aria-checked='true'] {
      box-shadow:
        0 0 0 2px var(--color-surface-raised),
        0 0 0 4px var(--color-text-strong);
    }
  `,
})
export class ColorPicker {
  readonly value = model.required<string>();
  protected readonly colors = COLOR_LABELS;
}
