import { Component, computed, inject } from '@angular/core';
import { PanelsStore } from '@core/workspace/panels-store';
import { SessionsStore } from '@core/sessions/sessions-store';
import { ResizeHandle } from '@shared/resize-handle';
import { SessionTabs } from '@features/sessions/session-tabs';
import { SessionView } from '@features/sessions/session-view';
import { Welcome } from '@features/sessions/welcome';
import { BottomPanel } from '@features/transfers/bottom-panel';

const MINIMUM_PANEL_HEIGHT = 120;
const MAXIMUM_PANEL_SHARE = 0.7;
const DEFAULT_PANEL_HEIGHT = 216;

/** The session tabs, the selected session or the welcome screen, and the transfers panel. */
@Component({
  selector: 'app-main-area',
  imports: [SessionTabs, SessionView, Welcome, BottomPanel, ResizeHandle],
  template: `
    @if (sessions.sessions().length > 0) {
      <app-session-tabs />
    }
    <div class="content">
      @if (selected(); as session) {
        @for (open of sessions.sessions(); track open.id) {
          <app-session-view [session]="open" [hidden]="open.id !== session.id" />
        }
      } @else {
        <app-welcome />
      }
    </div>
    @if (panels.transfersOpen()) {
      <div class="bottom" [style.height.px]="panels.transfersHeight()">
        <app-resize-handle
          class="bottom-handle"
          axis="vertical"
          label="Resize the transfers panel"
          (moved)="resize($event)"
          (reset)="panels.setTransfersHeight(defaultHeight)"
        />
        <app-bottom-panel />
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      padding: 0 var(--space-5) var(--space-3) var(--space-3);
    }
    .content {
      position: relative;
      display: flex;
      flex: 1;
      min-height: 0;
    }
    .content > * {
      flex: 1;
      min-width: 0;
    }
    .bottom {
      position: relative;
      display: flex;
      flex: none;
      min-height: 0;
    }
    .bottom > app-bottom-panel {
      flex: 1;
      min-width: 0;
    }
    .bottom-handle {
      top: -7px;
    }
  `,
})
export class MainArea {
  protected readonly sessions = inject(SessionsStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly defaultHeight = DEFAULT_PANEL_HEIGHT;
  protected readonly selected = computed(() => this.sessions.selected());

  protected resize(delta: number): void {
    const maximum = window.innerHeight * MAXIMUM_PANEL_SHARE;
    const height = this.panels.transfersHeight() - delta;
    this.panels.setTransfersHeight(Math.max(MINIMUM_PANEL_HEIGHT, Math.min(height, maximum)));
  }
}
