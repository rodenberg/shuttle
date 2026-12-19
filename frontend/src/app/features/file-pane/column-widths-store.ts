import { Injectable, signal } from '@angular/core';
import { sanitizeWidths, type ColumnWidths } from './column-widths';

const STORAGE_KEY = 'shuttle.file-columns';

/**
 * The widths of the file list columns, shared by every pane and kept on this
 * computer like the other layout choices.
 */
@Injectable({ providedIn: 'root' })
export class ColumnWidthsStore {
  readonly widths = signal<ColumnWidths>(sanitizeWidths(readStored()));

  /** Shows widths while a divider is dragged, without storing them. */
  preview(widths: ColumnWidths): void {
    this.widths.set(widths);
  }

  /** Keeps the widths, at the end of a drag or a reset. */
  commit(widths: ColumnWidths): void {
    this.widths.set(widths);
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(widths));
    } catch {
      // The widths apply to this session only.
    }
  }
}

function readStored(): Partial<Record<string, unknown>> {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}');
    return typeof parsed === 'object' && parsed !== null ? (parsed as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}
