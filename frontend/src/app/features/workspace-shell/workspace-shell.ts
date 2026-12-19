import { Component, computed, inject } from '@angular/core';
import { ThemeLoader } from '@core/theme/theme-loader';
import { ThemeStore } from '@core/theme/theme-store';
import { FontSizeStore } from '@core/theme/font-size-store';
import { MotionStore } from '@core/theme/motion-store';
import { WindowChrome } from '@core/runtime/window-chrome';
import { PanelsStore } from '@core/workspace/panels-store';
import { ResizeHandle } from '@shared/resize-handle';
import { CommandPalette } from '@features/command-palette/command-palette';
import { ConnectionEditor } from '@features/connections/connection-editor';
import { ImportReview } from '@features/connections/import-review';
import { CompareDialog } from '@features/compare/compare-dialog';
import { InspectorPanel } from '@features/inspector/inspector-panel';
import { PromptHost } from '@features/prompts/prompt-host';
import { SettingsDialog } from '@features/settings/settings-dialog';
import { Sidebar } from '@features/sidebar/sidebar';
import { WorkspaceCommands } from './workspace-commands';
import { ConfirmationDialog } from './confirmation-dialog';
import { ContextMenu } from './context-menu';
import { MainArea } from './main-area';
import { PromptDialog } from './prompt-dialog';
import { StatusBar } from './status-bar';
import { TitleBar } from './title-bar';
import { ToastStack } from './toast-stack';

const SIDEBAR_MINIMUM_WIDTH = 200;
const SIDEBAR_MAXIMUM_WIDTH = 480;
const COMPACT_SIDEBAR_WIDTH = 56;
const INSPECTOR_MINIMUM_WIDTH = 300;
const INSPECTOR_MAXIMUM_WIDTH = 640;
const DEFAULT_SIDEBAR_WIDTH = 264;
const DEFAULT_INSPECTOR_WIDTH = 372;

/**
 * The window: title bar, sidebar, main area with the session tabs, panes and
 * transfers panel, the inspector, and the status bar. Dialogs load on first
 * use.
 */
@Component({
  selector: 'app-workspace-shell',
  imports: [
    TitleBar,
    StatusBar,
    MainArea,
    Sidebar,
    InspectorPanel,
    ResizeHandle,
    ToastStack,
    ContextMenu,
    ConfirmationDialog,
    PromptDialog,
    PromptHost,
    CommandPalette,
    SettingsDialog,
    ConnectionEditor,
    ImportReview,
    CompareDialog,
  ],
  host: {
    '[class.with-inspector]': 'panels.inspectorOpen()',
    '[class.without-sidebar]': 'panels.sidebarHidden()',
    '[style.--sidebar-width.px]': 'sidebarWidth()',
    '[style.--inspector-width.px]': 'panels.inspectorWidth()',
  },
  template: `
    <app-title-bar class="title-bar" />
    @if (!panels.sidebarHidden()) {
      <aside class="sidebar">
        <app-sidebar />
        @if (!panels.compactSidebar()) {
          <app-resize-handle
            class="sidebar-handle"
            label="Resize the sidebar"
            (moved)="resizeSidebar($event)"
            (reset)="panels.setSidebarWidth(defaultSidebarWidth)"
          />
        }
      </aside>
    }
    <app-main-area class="main" />
    @if (panels.inspectorOpen()) {
      <aside class="inspector">
        <app-resize-handle
          class="inspector-handle"
          label="Resize the inspector"
          (moved)="resizeInspector($event)"
          (reset)="panels.setInspectorWidth(defaultInspectorWidth)"
        />
        <app-inspector-panel />
      </aside>
    }
    <app-status-bar class="status" />

    <app-toast-stack />
    <app-context-menu />
    <app-confirmation-dialog />
    <app-prompt-dialog />
    <app-prompt-host />
    @defer (when panels.paletteOpen()) {
      @if (panels.paletteOpen()) {
        <app-command-palette />
      }
    }
    @defer (when panels.settingsOpen()) {
      @if (panels.settingsOpen()) {
        <app-settings-dialog />
      }
    }
    @defer (when panels.editorTarget()) {
      @if (panels.editorTarget()) {
        <app-connection-editor />
      }
    }
    @defer (when panels.importOpen()) {
      @if (panels.importOpen()) {
        <app-import-review />
      }
    }
    @defer (when panels.compareOpen()) {
      @if (panels.compareOpen()) {
        <app-compare-dialog />
      }
    }
  `,
  styleUrl: './workspace-shell.css',
})
export class WorkspaceShell {
  protected readonly panels = inject(PanelsStore);
  protected readonly defaultSidebarWidth = DEFAULT_SIDEBAR_WIDTH;
  protected readonly defaultInspectorWidth = DEFAULT_INSPECTOR_WIDTH;
  protected readonly sidebarWidth = computed(() =>
    this.panels.compactSidebar() ? COMPACT_SIDEBAR_WIDTH : this.panels.sidebarWidth(),
  );

  protected resizeSidebar(delta: number): void {
    const width = this.panels.sidebarWidth() + delta;
    this.panels.setSidebarWidth(
      Math.max(SIDEBAR_MINIMUM_WIDTH, Math.min(width, SIDEBAR_MAXIMUM_WIDTH)),
    );
  }

  protected resizeInspector(delta: number): void {
    const width = this.panels.inspectorWidth() - delta;
    this.panels.setInspectorWidth(
      Math.max(INSPECTOR_MINIMUM_WIDTH, Math.min(width, INSPECTOR_MAXIMUM_WIDTH)),
    );
  }

  constructor() {
    // Created here so the appearance, fonts and commands apply at launch.
    inject(ThemeStore);
    inject(ThemeLoader);
    inject(FontSizeStore);
    inject(MotionStore);
    inject(WindowChrome);
    inject(WorkspaceCommands);
  }
}
