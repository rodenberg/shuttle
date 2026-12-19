import { Component, computed, inject } from '@angular/core';
import { PanelsStore } from '@core/workspace/panels-store';
import { EmptyState } from '@shared/empty-state';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { FileInfo } from './file-info';
import { InspectorStore, type InspectorTab } from './inspector-store';
import { MetadataEditor } from './metadata-editor';
import { ObjectChange } from './object-change';
import { ObjectInfo } from './object-info';
import { SelectionSummary } from './selection-summary';
import { ShareLink } from './share-link';

/** The right panel with the details of the selection, S3 mostly. */
@Component({
  selector: 'app-inspector-panel',
  imports: [
    IconButton,
    TranslatePipe,
    EmptyState,
    ObjectInfo,
    ShareLink,
    ObjectChange,
    MetadataEditor,
    FileInfo,
    SelectionSummary,
  ],
  template: `
    <header>
      <div class="tabs" role="tablist">
        @for (tab of tabs(); track tab.id) {
          <button
            type="button"
            role="tab"
            [class.active]="inspector.tab() === tab.id"
            [disabled]="tab.disabled"
            [attr.title]="tab.hint | t"
            (click)="inspector.tab.set(tab.id)"
          >
            {{ tab.label | t }}
          </button>
        }
      </div>
      <app-icon-button
        icon="close"
        label="Close the inspector"
        (pressed)="panels.toggleInspector(false)"
      />
    </header>
    <div class="body">
      @if (inspector.entries().length === 0) {
        <app-empty-state
          title="Nothing selected"
          description="Select a file or a folder to see its details."
          icon="info"
        />
      } @else if (inspector.entries().length > 1) {
        <app-selection-summary />
        @if (inspector.session()?.protocol === 's3' && inspector.pane()?.isRemote()) {
          <app-object-change />
        }
      } @else if (inspector.isObject()) {
        @if (inspector.tab() === 'metadata') {
          <app-metadata-editor />
        } @else {
          <app-object-info />
          @if (inspector.session()?.capabilities?.shareLinks) {
            <app-share-link />
          }
          <app-object-change />
        }
      } @else {
        <app-object-info />
        <app-file-info />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-height: 0;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-lg);
      background: var(--color-surface);
      overflow: hidden;
    }
    header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 0 var(--space-4) 0 var(--space-5);
      border-bottom: 1px solid var(--color-border);
    }
    .tabs {
      display: flex;
      gap: var(--space-5);
    }
    .tabs button {
      height: 44px;
      padding: 0 var(--space-2);
      border: 0;
      border-bottom: 2px solid transparent;
      background: none;
      color: var(--color-text-muted);
      cursor: pointer;
    }
    .tabs button.active {
      border-bottom-color: var(--color-accent);
      color: var(--color-text-strong);
    }
    .tabs button:disabled {
      opacity: 0.5;
      cursor: default;
    }
    .body {
      flex: 1;
      min-height: 0;
      overflow: auto;
    }
  `,
})
export class InspectorPanel {
  protected readonly inspector = inject(InspectorStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly tabs = computed<
    { id: InspectorTab; label: string; disabled: boolean; hint: string }[]
  >(() => {
    const tabs: { id: InspectorTab; label: string; disabled: boolean; hint: string }[] = [
      { id: 'info', label: 'Info', disabled: false, hint: '' },
    ];
    if (this.inspector.session()?.protocol === 's3') {
      tabs.push({
        id: 'metadata',
        label: 'Metadata',
        disabled: !this.inspector.isObject(),
        hint: 'Select one object',
      });
    }
    return tabs;
  });
}
