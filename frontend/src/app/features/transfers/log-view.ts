import { Component, effect, ElementRef, input, signal, viewChild } from '@angular/core';
import type { LogLine, SessionLogEvent } from '@backend/domain';
import { Service as SessionsService } from '@backend/features/sessions';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { EmptyState } from '@shared/empty-state';

/** The protocol lines kept in the window, as the backend keeps 2,000. */
const KEPT_LINES = 2000;

/** The protocol log of a session: commands, answers and notes, never secrets. */
@Component({
  selector: 'app-log-view',
  imports: [EmptyState],
  template: `
    @if (lines().length === 0) {
      <app-empty-state icon="terminal" title="Nothing logged yet" />
    } @else {
      <pre
        #output
      >@for (line of lines(); track $index) {<span class="time">{{ time(line.time) }}</span> <span [attr.data-direction]="line.direction">{{ prefix(line.direction) }}{{ line.text }}</span>
}</pre>
    }
  `,
  styles: `
    :host {
      display: flex;
      min-height: 0;
    }
    pre {
      flex: 1;
      margin: 0;
      padding: var(--space-4) var(--space-6);
      overflow: auto;
      color: var(--color-text-muted);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      line-height: 1.7;
      white-space: pre-wrap;
    }
    .time {
      color: var(--color-text-subtle);
    }
    [data-direction='out'] {
      color: var(--color-text);
    }
    [data-direction='info'] {
      color: var(--color-info);
    }
  `,
})
export class LogView {
  readonly sessionId = input.required<string>();
  protected readonly lines = signal<LogLine[]>([]);
  private readonly output = viewChild<ElementRef<HTMLElement>>('output');

  constructor() {
    effect(() => void this.load(this.sessionId()));
    onRuntimeEvent<SessionLogEvent>('session:log', (event) => {
      if (event.sessionId === this.sessionId()) {
        this.lines.update((lines) => [...lines, ...(event.lines ?? [])].slice(-KEPT_LINES));
      }
    });
    effect(() => {
      this.lines();
      const element = this.output()?.nativeElement;
      if (element) {
        queueMicrotask(() => (element.scrollTop = element.scrollHeight));
      }
    });
  }

  private async load(sessionId: string): Promise<void> {
    if (!inDesktopHost() || !sessionId) {
      this.lines.set([]);
      return;
    }
    try {
      this.lines.set((await SessionsService.Log(sessionId)) ?? []);
    } catch {
      this.lines.set([]);
    }
  }

  protected time(value: string): string {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? '' : date.toTimeString().slice(0, 8);
  }

  protected prefix(direction: string): string {
    return direction === 'out' ? '> ' : direction === 'in' ? '< ' : '';
  }
}
