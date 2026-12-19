import { Component, computed, effect, input, output, signal, untracked } from '@angular/core';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import {
  hasBit,
  modeFromOctal,
  modeFromText,
  octalOf,
  PERMISSION_WHAT,
  PERMISSION_WHO,
  withBit,
} from './permissions';

/** What the editor applies. */
export interface PermissionsChange {
  mode: number;
  recursive: boolean;
}

/** Nine checkboxes and the octal value; folders offer to apply to their content. */
@Component({
  selector: 'app-permissions-editor',
  imports: [TranslatePipe],
  template: `
    <table>
      <thead>
        <tr>
          <th></th>
          @for (what of whats; track what) {
            <th>{{ what | t }}</th>
          }
        </tr>
      </thead>
      <tbody>
        @for (who of whos; track who; let whoIndex = $index) {
          <tr>
            <th>{{ who | t }}</th>
            @for (what of whats; track what; let whatIndex = $index) {
              <td>
                <input
                  type="checkbox"
                  [attr.aria-label]="who + ' ' + what"
                  [checked]="isSet(whoIndex, whatIndex)"
                  (change)="toggle(whoIndex, whatIndex, $any($event.target).checked)"
                />
              </td>
            }
          </tr>
        }
      </tbody>
    </table>
    <div class="row">
      <label>
        {{ 'Octal' | t }}
        <input
          class="octal"
          maxlength="3"
          [value]="octal()"
          (change)="typed($any($event.target).value)"
        />
      </label>
      @if (folder()) {
        <label class="recursive">
          <input
            type="checkbox"
            [checked]="recursive()"
            (change)="recursive.set($any($event.target).checked)"
          />
          {{ 'Also inside the folder' | t }}
        </label>
      }
      <button type="button" class="button small primary" [disabled]="!changed()" (click)="apply()">
        {{ 'Apply' | t }}
      </button>
    </div>
  `,
  styles: `
    table {
      border-collapse: collapse;
      font-size: var(--text-sm);
    }
    th {
      padding: var(--space-2) var(--space-4);
      color: var(--color-text-subtle);
      font-weight: 400;
      text-align: left;
    }
    td {
      padding: var(--space-2) var(--space-4);
      text-align: center;
    }
    .row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-5);
      margin-top: var(--space-5);
      font-size: var(--text-sm);
    }
    .octal {
      width: 52px;
      height: 26px;
      margin-left: var(--space-3);
      padding: 0 var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      color: var(--color-text);
      font-family: var(--font-mono);
    }
    .recursive {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
    }
  `,
})
export class PermissionsEditor {
  readonly permissions = input.required<string>();
  readonly folder = input(false);
  readonly applied = output<PermissionsChange>();
  protected readonly whos = PERMISSION_WHO;
  protected readonly whats = PERMISSION_WHAT;
  protected readonly mode = signal(0);
  protected readonly recursive = signal(false);
  private readonly original = computed(() => modeFromText(this.permissions()));
  protected readonly octal = computed(() => octalOf(this.mode()));
  protected readonly changed = computed(() => this.mode() !== this.original() || this.recursive());

  constructor() {
    effect(() => {
      const original = this.original();
      untracked(() => {
        this.mode.set(original);
        this.recursive.set(false);
      });
    });
  }

  protected isSet(who: number, what: number): boolean {
    return hasBit(this.mode(), who, what);
  }

  protected toggle(who: number, what: number, on: boolean): void {
    this.mode.set(withBit(this.mode(), who, what, on));
  }

  protected typed(value: string): void {
    const mode = modeFromOctal(value);
    if (mode !== undefined) {
      this.mode.set(mode);
    }
  }

  protected apply(): void {
    this.applied.emit({ mode: this.mode(), recursive: this.recursive() });
  }
}
