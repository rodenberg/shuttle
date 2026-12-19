import { Component, input, output, signal } from '@angular/core';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

/** A list of name patterns as chips, with a field to add one. */
@Component({
  selector: 'app-skip-patterns-editor',
  imports: [TranslatePipe, IconButton],
  template: `
    @for (pattern of patterns(); track pattern) {
      <span class="chip">
        {{ pattern }}
        <button type="button" [attr.aria-label]="'Remove' | t" (click)="remove(pattern)">×</button>
      </span>
    }
    @if (adding()) {
      <input
        #field
        class="text-input"
        spellcheck="false"
        [placeholder]="'*.tmp' | t"
        [attr.aria-label]="'New pattern' | t"
        (keydown.enter)="add(field.value)"
        (keydown.escape)="$event.stopPropagation(); adding.set(false)"
        (blur)="add(field.value)"
        autofocus
      />
    } @else {
      <app-icon-button icon="plus" label="Add a pattern" [size]="14" (pressed)="adding.set(true)" />
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: flex-end;
      gap: var(--space-3);
    }
    .chip {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      padding: 2px var(--space-4);
      border-radius: 999px;
      background: var(--color-hover);
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
    .chip button {
      border: 0;
      background: none;
      color: var(--color-text-subtle);
      cursor: pointer;
    }
    input {
      width: 120px;
      font-family: var(--font-mono);
    }
  `,
})
export class SkipPatternsEditor {
  readonly patterns = input.required<string[]>();
  readonly changed = output<string[]>();
  protected readonly adding = signal(false);

  protected add(text: string): void {
    const pattern = text.trim();
    this.adding.set(false);
    if (pattern && !this.patterns().includes(pattern)) {
      this.changed.emit([...this.patterns(), pattern]);
    }
  }

  protected remove(pattern: string): void {
    this.changed.emit(this.patterns().filter((candidate) => candidate !== pattern));
  }
}
