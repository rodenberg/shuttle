import { afterNextRender, Component, ElementRef, input, output, viewChild } from '@angular/core';

/** The inline field that renames a row; Enter saves, Escape cancels. */
@Component({
  selector: 'app-rename-field',
  template: `
    <input
      #field
      spellcheck="false"
      [value]="name()"
      (keydown)="$event.stopPropagation()"
      (keydown.enter)="done.emit(field.value)"
      (keydown.escape)="done.emit(name())"
      (blur)="done.emit(field.value)"
      (click)="$event.stopPropagation()"
      (dblclick)="$event.stopPropagation()"
    />
  `,
  styles: `
    input {
      width: 100%;
      height: 22px;
      padding: 0 var(--space-3);
      border: 1px solid var(--color-accent);
      border-radius: var(--radius-sm);
      background: var(--color-field);
      color: var(--color-text-strong);
      font: inherit;
      outline: none;
    }
  `,
})
export class RenameField {
  readonly name = input.required<string>();
  readonly done = output<string>();
  private readonly field = viewChild.required<ElementRef<HTMLInputElement>>('field');

  constructor() {
    afterNextRender(() => {
      const element = this.field().nativeElement;
      element.focus();
      const dot = this.name().lastIndexOf('.');
      element.setSelectionRange(0, dot > 0 ? dot : this.name().length);
    });
  }
}
