import { beforeEach, describe, expect, it } from 'vitest';
import { PanelsStore } from './panels-store';

describe('PanelsStore', () => {
  beforeEach(() => localStorage.clear());

  it('starts with the defaults on a first launch', () => {
    const panels = new PanelsStore();
    expect(panels.sidebarView()).toBe('connections');
    expect(panels.sidebarWidth()).toBe(264);
    expect(panels.inspectorWidth()).toBe(372);
    expect(panels.transfersOpen()).toBe(true);
    expect(panels.transfersHeight()).toBe(216);
    expect(panels.density()).toBe('comfortable');
  });

  it('keeps the view preferences from one launch to the next', () => {
    const panels = new PanelsStore();
    panels.setSidebarView('history');
    panels.toggleCompactSidebar();
    panels.setSidebarWidth(320);
    panels.setTransfersHeight(300);
    panels.setTransfersTab('failed');
    panels.setDensity('compact');

    const next = new PanelsStore();
    expect(next.sidebarView()).toBe('history');
    expect(next.compactSidebar()).toBe(true);
    expect(next.sidebarWidth()).toBe(320);
    expect(next.inspectorWidth()).toBe(372);
    expect(next.transfersHeight()).toBe(300);
    expect(next.transfersTab()).toBe('failed');
    expect(next.density()).toBe('compact');
  });

  it('reads a partial or broken stored value with the defaults', () => {
    localStorage.setItem('shuttle.panel-widths', '{"sidebar":300}');
    localStorage.setItem('shuttle.transfers-panel', 'not json');
    const panels = new PanelsStore();
    expect(panels.sidebarWidth()).toBe(300);
    expect(panels.inspectorWidth()).toBe(372);
    expect(panels.transfersOpen()).toBe(true);
  });

  it('shows the transfers on a tab, over the log', () => {
    const panels = new PanelsStore();
    panels.toggleTransfers(false);
    panels.showLog();
    expect(panels.bottomTab()).toBe('log');
    panels.showTransfers('queued');
    expect(panels.transfersOpen()).toBe(true);
    expect(panels.bottomTab()).toBe('transfers');
    expect(panels.transfersTab()).toBe('queued');
  });

  it('opens and closes the connection editor on a connection or a new one', () => {
    const panels = new PanelsStore();
    expect(panels.editorTarget()).toBeUndefined();
    panels.openEditor();
    expect(panels.editorTarget()).toEqual({});
    panels.openEditor({ connectionId: 'prod' });
    expect(panels.editorTarget()).toEqual({ connectionId: 'prod' });
    panels.closeEditor();
    expect(panels.editorTarget()).toBeUndefined();
  });

  it('opens the palette and the settings on the page asked', () => {
    const panels = new PanelsStore();
    panels.openPalette('commands');
    expect(panels.paletteOpen()).toBe(true);
    expect(panels.paletteTab()).toBe('commands');
    panels.openSettings('security');
    expect(panels.settingsOpen()).toBe(true);
    expect(panels.settingsSection()).toBe('security');
  });
});
