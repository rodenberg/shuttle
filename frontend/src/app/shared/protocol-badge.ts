import { Component, computed, input } from '@angular/core';

/**
 * The badge of a saved connection: R2 for S3 on Cloudflare R2, else its
 * protocol.
 */
export function connectionBadge(connection: {
  protocol: string;
  s3?: { provider: string } | null;
}): string {
  return connection.protocol === 's3' && connection.s3?.provider === 'r2'
    ? 'r2'
    : connection.protocol;
}

/** The badge of a session or history entry, which only has its address. */
export function addressBadge(protocol: string, address: string): string {
  return protocol === 's3' && address.startsWith('r2://') ? 'r2' : protocol;
}

/** The colored protocol label: SFTP blue, S3 and R2 amber, FTPS green, FTP red. */
@Component({
  selector: 'app-protocol-badge',
  template: '{{ label() }}',
  host: { '[attr.data-kind]': 'kind()', '[class.compact]': 'compact()' },
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-width: 40px;
      height: 20px;
      padding: 0 var(--space-3);
      border-radius: var(--radius-sm);
      font-family: var(--font-mono);
      font-size: var(--text-xs);
      font-weight: 600;
      letter-spacing: 0.04em;
      flex: none;
    }
    :host(.compact) {
      min-width: 32px;
      padding: 0 var(--space-2);
    }
    :host([data-kind='sftp']) {
      color: var(--color-protocol-sftp);
      background: color-mix(in srgb, var(--color-protocol-sftp) 14%, transparent);
    }
    :host([data-kind='s3']),
    :host([data-kind='r2']) {
      color: var(--color-protocol-s3);
      background: color-mix(in srgb, var(--color-protocol-s3) 14%, transparent);
    }
    :host([data-kind='ftps']) {
      color: var(--color-protocol-ftps);
      background: color-mix(in srgb, var(--color-protocol-ftps) 14%, transparent);
    }
    :host([data-kind='ftp']) {
      color: var(--color-protocol-ftp);
      background: color-mix(in srgb, var(--color-protocol-ftp) 14%, transparent);
    }
  `,
})
export class ProtocolBadge {
  readonly protocol = input.required<string>();
  /** True for FTP without encryption. */
  readonly insecure = input(false);
  readonly compact = input(false);
  protected readonly kind = computed(() => {
    if (this.protocol() === 'ftp') {
      return this.insecure() ? 'ftp' : 'ftps';
    }
    return this.protocol();
  });
  protected readonly label = computed(() => this.kind().toUpperCase());
}
