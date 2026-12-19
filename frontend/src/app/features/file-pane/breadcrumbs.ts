import { Component, computed, ElementRef, input, output, signal, viewChild } from '@angular/core';
import { pathParts } from './pane-paths';

/**
 * The path of a pane in mono: click a part to go there, click the empty
 * area to type a path.
 */
@Component({
  selector: 'app-breadcrumbs',
  template: `
    @if (editing()) {
      <input
        #field
        class="field"
        spellcheck="false"
        [value]="path()"
        (keydown.enter)="submit(field.value)"
        (keydown.escape)="editing.set(false)"
        (blur)="editing.set(false)"
      />
    } @else {
      <div class="parts" (click)="startEditing()">
        @for (part of parts(); track part.path; let last = $last) {
          <button type="button" class="part" [class.current]="last" (click)="go($event, part.path)">
            {{ part.label }}
          </button>
          @if (!last && part.label !== '/') {
            <span class="separator">/</span>
          }
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex: 1;
      min-width: 0;
      font-family: var(--font-mono);
      font-size: var(--text-sm);
    }
    .parts {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-2);
      min-width: 0;
      overflow: hidden;
      cursor: text;
      white-space: nowrap;
    }
    .part {
      flex: none;
      padding: 1px var(--space-1);
      border: 0;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text-muted);
      font: inherit;
      cursor: pointer;
    }
    .part:hover {
      background: var(--color-hover);
      color: var(--color-text-strong);
    }
    .part.current {
      color: var(--color-text-strong);
    }
    .separator {
      color: var(--color-text-subtle);
    }
    .field {
      flex: 1;
      min-width: 0;
      padding: 2px var(--space-3);
      border: 1px solid var(--color-accent);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      color: var(--color-text-strong);
      font: inherit;
      outline: none;
    }
  `,
})
export class Breadcrumbs {
  readonly path = input.required<string>();
  readonly home = input('');
  readonly navigate = output<string>();
  readonly typed = output<string>();
  protected readonly editing = signal(false);
  private readonly field = viewChild<ElementRef<HTMLInputElement>>('field');
  protected readonly parts = computed(() => pathParts(this.path(), this.home()));

  protected go(event: MouseEvent, path: string): void {
    event.stopPropagation();
    this.navigate.emit(path);
  }

  protected startEditing(): void {
    this.editing.set(true);
    setTimeout(() => {
      const element = this.field()?.nativeElement;
      element?.focus();
      element?.select();
    });
  }

  protected submit(value: string): void {
    this.editing.set(false);
    this.typed.emit(value);
  }
}
