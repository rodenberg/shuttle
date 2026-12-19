import { Injectable, signal } from '@angular/core';

/** What the sidebar lists. */
export type SidebarView = 'connections' | 'bookmarks' | 'history';
/** Tabs of the transfers panel. */
export type TransfersTab = 'active' | 'queued' | 'finished' | 'failed';
/** Tabs of the command palette. */
export type PaletteTab = 'all' | 'connections' | 'bookmarks' | 'commands' | 'folders';
/** Tabs of the bottom panel: the transfers, or the log of a session. */
export type BottomTab = 'transfers' | 'log';

/** What the connection editor opens with; empty for a new connection. */
export interface EditorTarget {
  connectionId?: string;
  protocol?: string;
  profile?: string;
  fromSessionId?: string;
  /** Saves the new connection with a star. */
  starred?: boolean;
}

const STORAGE_KEYS = {
  sidebarView: 'shuttle.sidebar-view',
  compactSidebar: 'shuttle.compact-sidebar',
  widths: 'shuttle.panel-widths',
  transfers: 'shuttle.transfers-panel',
  density: 'shuttle.pane-density',
};

const DEFAULT_SIDEBAR_WIDTH = 264;
const DEFAULT_INSPECTOR_WIDTH = 372;
const DEFAULT_TRANSFERS_HEIGHT = 216;

interface Widths {
  sidebar: number;
  inspector: number;
}

interface TransfersPanelState {
  open: boolean;
  height: number;
  tab: TransfersTab;
}

/**
 * Holds what is open in the window: sidebar view and widths, inspector,
 * transfers panel, palette, settings and the dialogs. View preferences stay
 * on this computer, in localStorage.
 */
@Injectable({ providedIn: 'root' })
export class PanelsStore {
  readonly sidebarView = signal<SidebarView>(read(STORAGE_KEYS.sidebarView, 'connections'));
  readonly compactSidebar = signal<boolean>(read(STORAGE_KEYS.compactSidebar, false));
  readonly sidebarHidden = signal(false);
  readonly sidebarWidth = signal<number>(
    read<Widths>(STORAGE_KEYS.widths, defaultWidths()).sidebar,
  );
  readonly inspectorWidth = signal<number>(
    read<Widths>(STORAGE_KEYS.widths, defaultWidths()).inspector,
  );
  readonly inspectorOpen = signal(false);
  readonly transfersOpen = signal<boolean>(
    read<TransfersPanelState>(STORAGE_KEYS.transfers, defaultTransfers()).open,
  );
  readonly transfersHeight = signal<number>(
    read<TransfersPanelState>(STORAGE_KEYS.transfers, defaultTransfers()).height,
  );
  readonly transfersTab = signal<TransfersTab>(
    read<TransfersPanelState>(STORAGE_KEYS.transfers, defaultTransfers()).tab,
  );
  readonly bottomTab = signal<BottomTab>('transfers');
  readonly density = signal<'comfortable' | 'compact'>(read(STORAGE_KEYS.density, 'comfortable'));

  readonly paletteOpen = signal(false);
  readonly paletteTab = signal<PaletteTab>('all');
  readonly settingsOpen = signal(false);
  readonly settingsSection = signal<string>('general');
  /** What the connection editor was opened for, or undefined when closed. */
  readonly editorTarget = signal<EditorTarget | undefined>(undefined);
  readonly quickConnectOpen = signal(false);
  readonly importOpen = signal(false);
  readonly compareOpen = signal(false);
  readonly editingOpen = signal(false);

  setSidebarView(view: SidebarView): void {
    this.sidebarView.set(view);
    write(STORAGE_KEYS.sidebarView, view);
  }

  toggleCompactSidebar(): void {
    this.compactSidebar.update((compact) => !compact);
    write(STORAGE_KEYS.compactSidebar, this.compactSidebar());
  }

  toggleSidebar(): void {
    this.sidebarHidden.update((hidden) => !hidden);
  }

  setSidebarWidth(width: number): void {
    this.sidebarWidth.set(width);
    this.storeWidths();
  }

  setInspectorWidth(width: number): void {
    this.inspectorWidth.set(width);
    this.storeWidths();
  }

  toggleInspector(open?: boolean): void {
    this.inspectorOpen.set(open ?? !this.inspectorOpen());
  }

  toggleTransfers(open?: boolean): void {
    this.transfersOpen.set(open ?? !this.transfersOpen());
    if (this.transfersOpen()) {
      this.bottomTab.set('transfers');
    }
    this.storeTransfers();
  }

  showTransfers(tab: TransfersTab): void {
    this.transfersTab.set(tab);
    this.bottomTab.set('transfers');
    this.transfersOpen.set(true);
    this.storeTransfers();
  }

  showLog(): void {
    this.bottomTab.set('log');
    this.transfersOpen.set(true);
    this.storeTransfers();
  }

  setTransfersTab(tab: TransfersTab): void {
    this.transfersTab.set(tab);
    this.storeTransfers();
  }

  setTransfersHeight(height: number): void {
    this.transfersHeight.set(height);
    this.storeTransfers();
  }

  setDensity(density: 'comfortable' | 'compact'): void {
    this.density.set(density);
    write(STORAGE_KEYS.density, density);
  }

  openPalette(tab: PaletteTab = 'all'): void {
    this.paletteTab.set(tab);
    this.paletteOpen.set(true);
  }

  openSettings(section = 'general'): void {
    this.settingsSection.set(section);
    this.settingsOpen.set(true);
  }

  openEditor(target: EditorTarget = {}): void {
    this.editorTarget.set(target);
  }

  closeEditor(): void {
    this.editorTarget.set(undefined);
  }

  private storeWidths(): void {
    write(STORAGE_KEYS.widths, { sidebar: this.sidebarWidth(), inspector: this.inspectorWidth() });
  }

  private storeTransfers(): void {
    write(STORAGE_KEYS.transfers, {
      open: this.transfersOpen(),
      height: this.transfersHeight(),
      tab: this.transfersTab(),
    });
  }
}

function defaultWidths(): Widths {
  return { sidebar: DEFAULT_SIDEBAR_WIDTH, inspector: DEFAULT_INSPECTOR_WIDTH };
}

function defaultTransfers(): TransfersPanelState {
  return { open: true, height: DEFAULT_TRANSFERS_HEIGHT, tab: 'active' };
}

function read<Value>(key: string, fallback: Value): Value {
  try {
    const stored = localStorage.getItem(key);
    if (stored === null) {
      return fallback;
    }
    const parsed = JSON.parse(stored) as Value;
    if (typeof fallback === 'object' && fallback !== null) {
      return { ...fallback, ...(parsed as object) } as Value;
    }
    return parsed;
  } catch {
    return fallback;
  }
}

function write(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // The choice applies to this session only.
  }
}
