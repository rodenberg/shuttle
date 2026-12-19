import { Component, computed, inject, signal } from '@angular/core';
import { Service as SessionsService, type Proxy } from '@backend/features/sessions';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { SessionPreferencesStore } from '@core/settings/session-preferences-store';
import { TransfersStore } from '@core/transfers/transfers-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { NumberField } from './number-field';

const PROXY_KINDS: SegmentOption<string>[] = [
  { value: 'none', label: 'None' },
  { value: 'system', label: 'System' },
  { value: 'socks5', label: 'SOCKS5' },
  { value: 'http', label: 'HTTP' },
];

const MAXIMUM_TIMEOUT_SECONDS = 600;
const MAXIMUM_KEEP_ALIVE_SECONDS = 3600;
const MAXIMUM_RETRIES = 10;
const MAXIMUM_RETRY_DELAY_SECONDS = 600;
const MAXIMUM_PORT = 65535;

/** Timeouts, retries, keep-alive and the proxy. */
@Component({
  selector: 'app-network-settings',
  imports: [TranslatePipe, SegmentedControl, NumberField],
  template: `
    <section>
      <h3 class="card-title">{{ 'Connections' | t }}</h3>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Timeout' | t }}</span>
            <span class="row-hint">{{
              'To connect, and for a server that stops answering' | t
            }}</span>
          </span>
          <app-number-field
            label="Timeout"
            unit="s"
            [minimum]="1"
            [maximum]="limits.timeout"
            [value]="sessions().timeoutSeconds"
            (changed)="preferences.change({ timeoutSeconds: $event })"
          />
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Keep-alive' | t }}</span>
            <span class="row-hint">{{
              'How often an idle connection is checked. 0 turns it off' | t
            }}</span>
          </span>
          <app-number-field
            label="Keep-alive"
            unit="s"
            [maximum]="limits.keepAlive"
            [value]="sessions().keepAliveSeconds"
            (changed)="preferences.change({ keepAliveSeconds: $event })"
          />
        </div>
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Reconnect attempts' | t }}</span>
            <span class="row-hint">{{
              'After a dropped connection, 2, 5 then 10 seconds apart' | t
            }}</span>
          </span>
          <app-number-field
            label="Reconnect attempts"
            [maximum]="limits.retries"
            [value]="sessions().reconnectAttempts"
            (changed)="preferences.change({ reconnectAttempts: $event })"
          />
        </div>
      </div>
    </section>
    @if (transfers.preferences(); as values) {
      <section>
        <h3 class="card-title">{{ 'Transfers' | t }}</h3>
        <div class="card">
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'Retries' | t }}</span>
              <span class="row-hint">{{ 'Of a failed transfer, resuming where it can' | t }}</span>
            </span>
            <app-number-field
              label="Retries"
              [maximum]="limits.retries"
              [value]="values.retryCount"
              (changed)="transfers.changePreferences({ retryCount: $event })"
            />
          </div>
          <div class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Delay between retries' | t }}</span></span
            >
            <app-number-field
              label="Delay between retries"
              unit="s"
              [maximum]="limits.retryDelay"
              [value]="values.retryDelaySeconds"
              (changed)="transfers.changePreferences({ retryDelaySeconds: $event })"
            />
          </div>
        </div>
      </section>
    }
    <section>
      <h3 class="card-title">{{ 'Proxy' | t }}</h3>
      <div class="card">
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ 'Proxy' | t }}</span>
            <span class="row-hint">{{
              'SFTP, FTP and S3 go through it. It applies to new connections; reconnect open tabs to use it'
                | t
            }}</span>
          </span>
          <app-segmented-control
            [options]="proxyKinds"
            [value]="proxy().kind || 'none'"
            (valueChange)="changeProxy({ kind: $event })"
          />
        </div>
        @if (manualProxy()) {
          <div class="row">
            <span class="row-text"
              ><span class="row-label">{{ 'Host and port' | t }}</span></span
            >
            <span class="fields">
              <input
                #host
                class="text-input monospace"
                spellcheck="false"
                [value]="proxy().host"
                (change)="changeProxy({ host: host.value.trim() })"
                [attr.aria-label]="'Proxy host' | t"
              />
              <app-number-field
                label="Proxy port"
                [maximum]="limits.port"
                [value]="proxy().port"
                (changed)="changeProxy({ port: $event })"
              />
            </span>
          </div>
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ 'User' | t }}</span>
              <span class="row-hint">{{ 'Empty for a proxy without sign in' | t }}</span>
            </span>
            <input
              #user
              class="text-input"
              spellcheck="false"
              [value]="proxy().user"
              (change)="changeProxy({ user: user.value.trim() })"
              [attr.aria-label]="'Proxy user' | t"
            />
          </div>
          @if (proxy().user) {
            <div class="row">
              <span class="row-text">
                <span class="row-label">{{ 'Password' | t }}</span>
                <span class="row-hint">{{
                  'Kept in the macOS Keychain, never shown again' | t
                }}</span>
              </span>
              <input
                #password
                type="password"
                class="text-input"
                autocomplete="off"
                [placeholder]="(hasPassword() ? 'Stored in the Keychain' : '') | t"
                [attr.aria-label]="'Proxy password' | t"
                (change)="savePassword(password)"
              />
              @if (hasPassword()) {
                <button type="button" class="button small" (click)="removePassword()">
                  {{ 'Remove' | t }}
                </button>
              }
            </div>
          }
        }
      </div>
    </section>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
  styles: `
    .fields {
      display: flex;
      gap: var(--space-3);
    }
  `,
})
export class NetworkSettings {
  protected readonly preferences = inject(SessionPreferencesStore);
  protected readonly transfers = inject(TransfersStore);
  protected readonly proxyKinds = PROXY_KINDS;
  protected readonly limits = {
    timeout: MAXIMUM_TIMEOUT_SECONDS,
    keepAlive: MAXIMUM_KEEP_ALIVE_SECONDS,
    retries: MAXIMUM_RETRIES,
    retryDelay: MAXIMUM_RETRY_DELAY_SECONDS,
    port: MAXIMUM_PORT,
  };
  protected readonly sessions = this.preferences.values;
  protected readonly proxy = computed(
    () => this.sessions().proxy ?? { kind: 'none', host: '', port: 0, user: '' },
  );
  protected readonly manualProxy = computed(
    () => this.proxy().kind === 'socks5' || this.proxy().kind === 'http',
  );

  private readonly toasts = inject(ToastStore);
  /** Whether a proxy password is in the Keychain; the password itself never comes back. */
  protected readonly hasPassword = signal(false);

  constructor() {
    void this.transfers.loadPreferences();
    if (inDesktopHost()) {
      void SessionsService.HasProxyPassword().then((stored) => this.hasPassword.set(stored));
    }
  }

  /** Stores the typed password, then clears the field. */
  protected async savePassword(field: HTMLInputElement): Promise<void> {
    const password = field.value;
    field.value = '';
    if (password) {
      await this.storePassword(password);
    }
  }

  protected async removePassword(): Promise<void> {
    await this.storePassword('');
  }

  /** An empty password removes the stored one. */
  private async storePassword(password: string): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      await SessionsService.SetProxyPassword(password);
      this.hasPassword.set(password !== '');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected changeProxy(partial: Partial<Proxy>): void {
    void this.preferences.change({ proxy: { ...this.proxy(), ...partial } });
  }
}
