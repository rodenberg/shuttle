import { Component, computed, input, model, output } from '@angular/core';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import {
  defaultPort,
  withConnection,
  type ConnectionDraft,
  type DraftField,
} from './connection-draft';

/** Host, port and user of an SFTP or FTP connection. */
@Component({
  selector: 'app-host-fields',
  imports: [TranslatePipe],
  template: `
    <div class="host-row wide">
      <label class="field host" data-field="host">
        <span class="field-label">{{ 'Host' | t }}</span>
        <input
          class="text-input"
          spellcheck="false"
          autocomplete="off"
          [class.invalid]="!!problems().host"
          [attr.list]="hostSuggestions().length > 0 ? 'ssh-hosts' : null"
          [value]="draft().connection.host"
          [placeholder]="hostPlaceholder() | t"
          (input)="set({ host: $any($event.target).value })"
          (blur)="blurred.emit('host')"
        />
        @if (problems().host; as problem) {
          <span class="field-error">{{ problem | t }}</span>
        } @else {
          <span class="field-hint">{{ hint() | t }}</span>
        }
      </label>
      <label class="field port" data-field="port">
        <span class="field-label">{{ 'Port' | t }}</span>
        <input
          class="text-input"
          inputmode="numeric"
          [class.invalid]="!!problems().port"
          [value]="draft().connection.port || ''"
          [placeholder]="portPlaceholder()"
          (input)="setPort($any($event.target).value)"
          (blur)="blurred.emit('port')"
        />
      </label>
    </div>
    @if (hostSuggestions().length > 0) {
      <datalist id="ssh-hosts">
        @for (host of hostSuggestions(); track host) {
          <option [value]="host"></option>
        }
      </datalist>
    }
    @if (showUser()) {
      <label class="field" data-field="user">
        <span class="field-label">{{ 'User' | t }}</span>
        <input
          class="text-input"
          spellcheck="false"
          autocomplete="off"
          [value]="draft().connection.user"
          [placeholder]="userPlaceholder()"
          (input)="set({ user: $any($event.target).value })"
        />
      </label>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .host-row {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 120px;
      gap: var(--space-5);
    }
  `,
})
export class HostFields {
  readonly draft = model.required<ConnectionDraft>();
  readonly problems = input<Partial<Record<DraftField, string>>>({});
  /** What ~/.ssh/config says of the host, for its hint and placeholders. */
  readonly configured = input<{ user: string; port: number; key: string } | undefined>(undefined);
  readonly hostSuggestions = input<string[]>([]);
  readonly showUser = input(true);
  readonly blurred = output<DraftField>();

  protected readonly hostPlaceholder = computed(() =>
    this.draft().connection.protocol === 'sftp'
      ? 'host.example.com or an ssh alias'
      : 'ftp.example.com',
  );
  protected readonly hint = computed(() => {
    const configured = this.configured();
    if (configured) {
      const parts = [
        configured.user && `user ${configured.user}`,
        configured.port && `port ${configured.port}`,
        configured.key && `key ${configured.key}`,
      ].filter(Boolean);
      return `Uses your ssh configuration${parts.length ? ': ' + parts.join(', ') : ''}`;
    }
    return this.draft().connection.protocol === 'sftp'
      ? 'A host name, an address, or a Host alias of your ~/.ssh/config'
      : 'A host name or an address';
  });
  protected readonly portPlaceholder = computed(() =>
    String(this.configured()?.port || defaultPort(this.draft())),
  );
  protected readonly userPlaceholder = computed(() => this.configured()?.user || '');

  protected set(partial: Partial<ConnectionDraft['connection']>): void {
    this.draft.set(withConnection(this.draft(), partial));
  }

  protected setPort(text: string): void {
    const port = Number.parseInt(text, 10);
    this.set({ port: Number.isNaN(port) ? 0 : port });
  }
}
