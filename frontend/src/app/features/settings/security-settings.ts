import { Component, inject, signal } from '@angular/core';
import type { TrustedCertificate } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import { Service as SessionsService } from '@backend/features/sessions';
import { ConfirmationStore } from '@core/dialogs/confirmation-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { formatDate } from '@shared/format';
import { IconButton } from '@shared/icon-button';
import { TranslatePipe } from '@shared/i18n/translate-pipe';

const KNOWN_HOSTS_FILE = 'known_hosts';
const FINGERPRINT_SHOWN = 16;

/** Where secrets live, trusted certificates, known hosts, and forgetting it all. */
@Component({
  selector: 'app-security-settings',
  imports: [TranslatePipe, IconButton],
  template: `
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Secrets' | t }}</span>
          <span class="row-hint">{{
            'Passwords, passphrases and secret keys are kept in the macOS Keychain, never in the database, an export or a log'
              | t
          }}</span>
        </span>
      </div>
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Known hosts' | t }}</span>
          <span class="row-hint">{{ 'Host keys are shared with OpenSSH' | t }}</span>
          <span class="row-hint monospace">{{ knownHosts() }}</span>
        </span>
        <button type="button" class="button" (click)="openKnownHosts()">{{ 'Open' | t }}</button>
      </div>
    </div>
    <section>
      <h3 class="card-title">{{ 'Trusted certificates' | t }}</h3>
      <div class="card">
        @for (certificate of certificates(); track certificate.id) {
          <div class="row">
            <span class="row-text">
              <span class="row-label">{{ certificate.host }}:{{ certificate.port }}</span>
              <span class="row-hint"
                >{{ certificate.subject }} · {{ 'expires' | t }}
                {{ date(certificate.expiresAt) }}</span
              >
              <span class="row-hint monospace">{{ short(certificate.fingerprintSha256) }}</span>
            </span>
            <app-icon-button
              icon="trash"
              label="Stop trusting"
              [size]="14"
              (pressed)="remove(certificate)"
            />
          </div>
        } @empty {
          <div class="row">
            <span class="row-hint">{{
              'No certificate was trusted by hand. Certificates the system trusts need nothing here.'
                | t
            }}</span>
          </div>
        }
      </div>
    </section>
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Forget all saved secrets' | t }}</span>
          <span class="row-hint">{{
            'Removes the secret of every connection from the Keychain. The connections stay, and ask again'
              | t
          }}</span>
        </span>
        <button type="button" class="button danger" (click)="forget()">{{ 'Forget' | t }}</button>
      </div>
    </div>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class SecuritySettings {
  private readonly confirmations = inject(ConfirmationStore);
  private readonly toasts = inject(ToastStore);
  protected readonly certificates = signal<TrustedCertificate[]>([]);
  protected readonly knownHosts = signal('~/.ssh/known_hosts');
  protected readonly date = (value: string) => formatDate(value);

  constructor() {
    if (inDesktopHost()) {
      void this.refresh();
      void ConnectionsService.KeysDirectory().then((directory) =>
        this.knownHosts.set(`${directory}/${KNOWN_HOSTS_FILE}`),
      );
    }
  }

  protected short(fingerprint: string): string {
    return fingerprint.length > FINGERPRINT_SHOWN
      ? `${fingerprint.slice(0, FINGERPRINT_SHOWN)}…`
      : fingerprint;
  }

  protected async openKnownHosts(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      await SessionsService.OpenLocal(this.knownHosts());
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  protected async remove(certificate: TrustedCertificate): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    await ConnectionsService.RemoveTrustedCertificate(certificate.id);
    await this.refresh();
  }

  protected async forget(): Promise<void> {
    const confirmed = await this.confirmations.ask({
      title: 'Forget all saved secrets?',
      message:
        'Every password, passphrase and secret key Shuttle saved is removed from the Keychain. This cannot be undone.',
      confirmLabel: 'Forget all',
      tone: 'danger',
    });
    if (!confirmed || !inDesktopHost()) {
      return;
    }
    try {
      await ConnectionsService.ForgetAllSecrets();
      this.toasts.show('The saved secrets are forgotten', 'success');
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async refresh(): Promise<void> {
    this.certificates.set((await ConnectionsService.TrustedCertificates()) ?? []);
  }
}
