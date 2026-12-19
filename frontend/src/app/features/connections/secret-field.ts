import { Component, input, model, output, signal } from '@angular/core';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/**
 * A secret typed in the editor. The eye reveals only what was just typed;
 * a stored secret never comes back to the window, so an empty field keeps it.
 */
@Component({
  selector: 'app-secret-field',
  imports: [TranslatePipe, IconButton],
  template: `
    <label class="field">
      <span class="field-label">{{ label() | t }}</span>
      <span class="control">
        <input
          class="text-input"
          autocomplete="off"
          spellcheck="false"
          [type]="revealed() && value() ? 'text' : 'password'"
          [placeholder]="(stored() ? 'Stored in the Keychain' : placeholder()) | t"
          [value]="value()"
          (input)="value.set($any($event.target).value)"
          (blur)="blurred.emit()"
        />
        @if (value()) {
          <app-icon-button
            class="eye"
            [icon]="revealed() ? 'hide' : 'show'"
            [label]="revealed() ? 'Hide' : 'Show'"
            [size]="14"
            (pressed)="revealed.set(!revealed())"
          />
        }
      </span>
      <span class="field-hint">
        {{
          (stored() && !value()
            ? 'Kept in the Keychain. Leave empty to keep it.'
            : 'Kept in the Keychain'
          ) | t
        }}
      </span>
    </label>
  `,
  styles: `
    .control {
      position: relative;
      display: flex;
    }
    .control input {
      padding-right: 34px;
    }
    .eye {
      position: absolute;
      top: 50%;
      right: 4px;
      transform: translateY(-50%);
    }
  `,
})
export class SecretField {
  readonly label = input.required<string>();
  readonly placeholder = input('');
  readonly stored = input(false);
  readonly value = model.required<string>();
  readonly blurred = output<void>();
  protected readonly revealed = signal(false);
}
