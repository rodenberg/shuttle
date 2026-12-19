import { Component, inject, input } from '@angular/core';
import type { Session } from '@backend/domain';
import { FilePane } from '@features/file-pane/file-pane';
import { PaneCommands } from '@features/file-pane/pane-commands';
import { PaneGutter } from '@features/file-pane/pane-gutter';

/** One session: the local pane (unless hidden), the gutter and the remote pane. */
@Component({
  selector: 'app-session-view',
  imports: [FilePane, PaneGutter],
  host: { '[class.single]': 'session().localHidden' },
  template: `
    @if (!session().localHidden) {
      <app-file-pane [session]="session()" side="local" />
      <app-pane-gutter [session]="session()" />
    }
    <app-file-pane [session]="session()" side="remote" />
  `,
  styles: `
    :host {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 28px minmax(0, 1fr);
      gap: var(--space-3);
      min-height: 0;
    }
    :host(.single) {
      grid-template-columns: minmax(0, 1fr);
    }
    :host([hidden]) {
      display: none;
    }
  `,
})
export class SessionView {
  readonly session = input.required<Session>();

  constructor() {
    // Registered once, with the first session on screen.
    inject(PaneCommands);
  }
}
