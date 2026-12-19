import { Component, computed, inject, output, signal } from '@angular/core';
import { Protocol } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import { quickPort, quickProtocolOf, type QuickProtocol } from './quick-address';

const PARSE_DELAY_MILLISECONDS = 200;

/**
 * One row to connect without saving: protocol, address, secret, port (for
 * S3: bucket address, access key ID and secret access key). The
 * address accepts user@host, host:port, sftp:// ftp:// ftps:// s3:// URLs and
 * ssh aliases; the protocol and port follow what was typed.
 */
@Component({
  selector: 'app-quick-connect-bar',
  imports: [Icon, TranslatePipe, SelectMenu],
  template: `
    <form class="bar" (submit)="$event.preventDefault(); connect()">
      <app-select-menu
        class="protocol"
        label="Protocol"
        [options]="protocols"
        [value]="protocol()"
        (valueChange)="setProtocol($event)"
      />
      <input
        class="text-input address"
        spellcheck="false"
        autocomplete="off"
        autofocus
        [placeholder]="placeholder() | t"
        [value]="address()"
        (input)="setAddress($any($event.target).value)"
      />
      @if (protocol() === 's3') {
        <input
          class="text-input access-key"
          spellcheck="false"
          autocomplete="off"
          [placeholder]="'Access key ID' | t"
          [value]="accessKeyId()"
          (input)="accessKeyId.set($any($event.target).value)"
        />
      }
      <input
        class="text-input secret"
        type="password"
        autocomplete="off"
        [placeholder]="(protocol() === 's3' ? 'Secret access key' : 'Password or key') | t"
        [value]="secret()"
        (input)="secret.set($any($event.target).value)"
      />
      @if (protocol() !== 's3') {
        <input
          class="text-input port"
          inputmode="numeric"
          [placeholder]="defaultPort()"
          [value]="port() || ''"
          (input)="setPort($any($event.target).value)"
        />
      }
      <button type="submit" class="button primary" [disabled]="!address().trim() || busy()">
        <app-icon name="lightning" [size]="14" />
        {{ 'Connect' | t }}
      </button>
    </form>
  `,
  styles: `
    .bar {
      display: flex;
      gap: var(--space-4);
      align-items: center;
    }
    .protocol {
      flex: 0 0 110px;
    }
    .address {
      flex: 2 1 220px;
    }
    .access-key,
    .secret {
      flex: 1 1 140px;
    }
    .port {
      flex: 0 0 72px;
    }
    .button {
      height: 32px;
    }
  `,
})
export class QuickConnectBar {
  private readonly sessions = inject(SessionsStore);
  private readonly toasts = inject(ToastStore);
  readonly connected = output<void>();

  protected readonly protocols: SelectMenuOption<QuickProtocol>[] = [
    { value: 'sftp', label: 'SFTP' },
    { value: 'ftp', label: 'FTP' },
    { value: 's3', label: 'S3' },
  ];
  protected readonly protocol = signal<QuickProtocol>('sftp');
  protected readonly address = signal('');
  protected readonly accessKeyId = signal('');
  protected readonly secret = signal('');
  protected readonly port = signal(0);
  protected readonly encryption = signal('');
  protected readonly busy = signal(false);
  protected readonly defaultPort = computed(() =>
    String(quickPort(this.protocol(), this.encryption())),
  );
  protected readonly placeholder = computed(() =>
    this.protocol() === 's3'
      ? 's3://bucket/prefix'
      : this.protocol() === 'ftp'
        ? 'user@ftp.example.com'
        : 'user@host or an ssh alias',
  );
  private parseTimer: ReturnType<typeof setTimeout> | undefined;

  protected setProtocol(protocol: QuickProtocol): void {
    this.protocol.set(protocol);
    this.encryption.set('');
  }

  protected setPort(text: string): void {
    const port = Number.parseInt(text, 10);
    this.port.set(Number.isNaN(port) ? 0 : port);
  }

  /** Follows the protocol and port the address names, as it is typed. */
  protected setAddress(text: string): void {
    this.address.set(text);
    const local = quickProtocolOf(text);
    if (local) {
      this.protocol.set(local);
    }
    clearTimeout(this.parseTimer);
    if (!inDesktopHost()) {
      return;
    }
    this.parseTimer = setTimeout(async () => {
      const target = await ConnectionsService.ParseQuickAddress(text, this.protocol() as Protocol);
      if (target.recognized) {
        this.protocol.set(target.protocol as QuickProtocol);
        this.encryption.set(target.encryption);
      }
      if (target.port) {
        this.port.set(target.port);
      }
    }, PARSE_DELAY_MILLISECONDS);
  }

  protected async connect(): Promise<void> {
    if (!this.address().trim()) {
      return;
    }
    this.busy.set(true);
    try {
      await this.sessions.openQuick({
        address: this.address().trim(),
        protocol: this.protocol() as Protocol,
        port: this.port(),
        accessKeyId: this.protocol() === 's3' ? this.accessKeyId().trim() : '',
        secret: this.secret(),
      });
      this.secret.set('');
      this.connected.emit();
    } catch (error) {
      this.toasts.showFailure(error);
    } finally {
      this.busy.set(false);
    }
  }
}
