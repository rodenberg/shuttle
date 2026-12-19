import { Component, input } from '@angular/core';
import { Icon, type IconName } from '@shared/icon';

/** A framed note under the facts of a prompt: how to check, or a warning. */
@Component({
  selector: 'app-prompt-note',
  imports: [Icon],
  host: { '[attr.data-tone]': 'tone()' },
  template: `<app-icon [name]="icon()" [size]="16" />
    <p><ng-content /></p>`,
  styles: `
    :host {
      display: flex;
      gap: var(--space-4);
      padding: var(--space-5);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      color: var(--color-text-muted);
      font-size: var(--text-sm);
      line-height: 1.5;
    }
    :host([data-tone='danger']) {
      border-color: color-mix(in srgb, var(--color-danger) 45%, transparent);
      background: color-mix(in srgb, var(--color-danger) 8%, transparent);
      color: var(--color-text);
    }
    :host([data-tone='danger']) app-icon {
      color: var(--color-danger);
    }
    p {
      margin: 0;
    }
  `,
})
export class PromptNote {
  readonly icon = input<IconName>('info');
  readonly tone = input<'neutral' | 'danger'>('neutral');
}
