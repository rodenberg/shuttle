import { Component, computed, inject, output, signal } from '@angular/core';
import { Protocol } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionsStore } from '@core/sessions/sessions-store';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import {
  quickPort,
  quickProtocolOf,
  quickRequestOf,
  usesAccessKey,
  type QuickProtocol,
} from './quick-address';

const PARSE_DELAY_MILLISECONDS = 200;

/**
 * One row to connect without saving: protocol, address, secret, port (for
 * S3 and R2: bucket address, access key ID and secret access key). The
 * address accepts user@host, host:port, sftp:// ftp:// ftps:// s3:// r2://
 * URLs, the S3 API URL of an R2 bucket and ssh aliases; the protocol and port
 * follow what was typed.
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
      @if (accessKey()) {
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
        [placeholder]="(accessKey() ? 'Secret access key' : 'Password or key') | t"
        [value]="secret()"
        (input)="secret.set($any($event.target).value)"
      />
      @if (!accessKey()) {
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
    { value: 'r2', label: 'R2' },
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
  protected readonly accessKey = computed(() => usesAccessKey(this.protocol()));
  protected readonly placeholder = computed(() => {
    switch (this.protocol()) {
      case 's3':
        return 's3://bucket/prefix';
      case 'r2':
        return 'ACCOUNT_ID/bucket';
      case 'ftp':
        return 'user@ftp.example.com';
      default:
        return 'user@host or an ssh alias';
    }
  });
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
      const request = quickRequestOf(this.protocol(), text);
      const target = await ConnectionsService.ParseQuickAddress(
        request.address,
        request.protocol as Protocol,
      );
      if (target.recognized) {
        this.protocol.set(target.provider === 'r2' ? 'r2' : (target.protocol as QuickProtocol));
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
      const request = quickRequestOf(this.protocol(), this.address());
      await this.sessions.openQuick({
        address: request.address,
        protocol: request.protocol as Protocol,
        port: this.accessKey() ? 0 : this.port(),
        accessKeyId: this.accessKey() ? this.accessKeyId().trim() : '',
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
