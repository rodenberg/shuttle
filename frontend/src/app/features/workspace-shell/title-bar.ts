import { Component, computed, inject } from '@angular/core';
import { Window } from '@wailsio/runtime';
import { PanelsStore } from '@core/workspace/panels-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { IconButton } from '@shared/icon-button';
import { Icon } from '@shared/icon';
import { KeyboardHint } from '@shared/keyboard-hint';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { inDesktopHost, onWindows } from '@core/runtime/desktop-host';
import { WindowControls } from './window-controls';

/** Whether a double click maximises the window: on a frameless window only. */
export function maximisesOnDoubleClick(frameless: boolean, draggable: string): boolean {
  return frameless && draggable.trim() === 'drag';
}

/** The draggable top bar: brand, palette entry, transfers, inspector, settings. */
@Component({
  selector: 'app-title-bar',
  imports: [TranslatePipe, IconButton, Icon, KeyboardHint, WindowControls],
  template: `
    <span class="brand" aria-label="Shuttle">
      <app-icon class="brand-mark" name="swap" [size]="16" />
      <span>shut<span class="accent">tle</span></span>
    </span>
    <button type="button" class="palette-entry" (click)="panels.openPalette()">
      <span>{{ 'Search connections, bookmarks and commands' | t }}</span>
      <app-keyboard-hint shortcut="Mod+K" />
    </button>
    <div class="actions">
      <span class="with-badge">
        <app-icon-button
          icon="swap"
          label="Transfers"
          [active]="panels.transfersOpen()"
          (pressed)="panels.toggleTransfers()"
        />
        @if (badge() > 0) {
          <span class="badge" [class.failed]="failed()" aria-hidden="true">{{ badge() }}</span>
        }
      </span>
      <app-icon-button
        class="inspector-toggle"
        icon="sidebar"
        label="Inspector"
        [active]="panels.inspectorOpen()"
        (pressed)="panels.toggleInspector()"
      />
      <app-icon-button icon="settings" label="Settings" (pressed)="panels.openSettings()" />
    </div>
    @if (withWindowControls) {
      <app-window-controls />
    }
  `,
  styleUrl: './title-bar.css',
  host: {
    '[class.with-window-controls]': 'withWindowControls',
    '(dblclick)': 'toggleMaximise($event)',
  },
})
export class TitleBar {
  protected readonly withWindowControls = inDesktopHost() && onWindows();
  protected readonly panels = inject(PanelsStore);
  private readonly transfers = inject(TransfersStore);
  protected readonly failed = computed(() => this.transfers.summary().failed > 0);
  protected readonly badge = computed(() => {
    const summary = this.transfers.summary();
    return summary.failed > 0 ? summary.failed : summary.active;
  });

  protected toggleMaximise(event: MouseEvent): void {
    const target = event.target instanceof Element ? event.target : undefined;
    const draggable = target ? getComputedStyle(target).getPropertyValue('--wails-draggable') : '';
    if (maximisesOnDoubleClick(this.withWindowControls, draggable)) {
      void Window.ToggleMaximise();
    }
  }
}
