import { Component, inject } from '@angular/core';
import { ConnectionsStore } from '@core/connections/connections-store';
import { PanelsStore } from '@core/workspace/panels-store';
import { EmptyState } from '@shared/empty-state';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { ConnectionFolder } from './connection-folder';

/** The Connections view of the sidebar: the filter and the folder cards. */
@Component({
  selector: 'app-connections-view',
  imports: [EmptyState, Icon, TranslatePipe, ConnectionFolder],
  template: `
    @if (store.connections().length > 0) {
      <label class="filter">
        <app-icon name="search" [size]="14" />
        <input
          type="search"
          spellcheck="false"
          [placeholder]="'Filter the connections' | t"
          [value]="store.filter()"
          (input)="store.filter.set($any($event.target).value)"
          (keydown.escape)="store.filter.set('')"
        />
      </label>
    }
    <div class="list">
      @for (group of store.groups(); track group.folder?.id ?? 'loose') {
        <app-connection-folder [group]="group" />
      }
      @if (store.loaded() && store.connections().length === 0) {
        <app-empty-state
          icon="plugs"
          title="No connections yet."
          description="Saved servers and buckets show here, in folders you choose."
        >
          <button type="button" class="button small" (click)="panels.openEditor()">
            {{ 'New connection' | t }}
          </button>
        </app-empty-state>
      } @else if (store.groups().length === 0 && store.filter()) {
        <app-empty-state icon="filter" title="Nothing matches the filter">
          <button type="button" class="button small" (click)="store.filter.set('')">
            {{ 'Clear the filter' | t }}
          </button>
        </app-empty-state>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
    }
    .filter {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      margin: 0 var(--space-4) var(--space-4);
      padding: 0 var(--space-4);
      height: 30px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-field);
      color: var(--color-text-subtle);
    }
    .filter:focus-within {
      border-color: var(--color-accent);
    }
    .filter input {
      flex: 1;
      min-width: 0;
      border: 0;
      outline: none;
      background: none;
      color: var(--color-text-strong);
      font-size: var(--text-sm);
    }
    .list {
      flex: 1;
      overflow-y: auto;
      padding-bottom: var(--space-4);
    }
  `,
})
export class ConnectionsView {
  protected readonly store = inject(ConnectionsStore);
  protected readonly panels = inject(PanelsStore);
}
