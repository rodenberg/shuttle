import { Component, input, model, output } from '@angular/core';
import { Icon } from '@shared/icon';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import {
  AUTHENTICATION_OPTIONS,
  withConnection,
  withSecret,
  type ConnectionDraft,
  type DraftField,
} from './connection-draft';
import { HostFields } from './host-fields';
import { SecretField } from './secret-field';

/** The fields of an FTP connection: host, encryption, sign-in and password. */
@Component({
  selector: 'app-ftp-fields',
  imports: [TranslatePipe, Icon, SegmentedControl, HostFields, SecretField],
  template: `
    <app-host-fields [(draft)]="draft" [problems]="problems()" (blurred)="blurred.emit($event)" />
    <div class="field">
      <span class="field-label">{{ 'Encryption' | t }}</span>
      <app-segmented-control
        [options]="encryptions"
        [value]="draft().ftp.encryption"
        (valueChange)="setEncryption($event)"
      />
    </div>
    @if (draft().ftp.encryption === 'none') {
      <p class="warning wide">
        <app-icon name="warning" [size]="14" />
        {{
          'Without encryption, your password and files travel unprotected. Use it only for servers that offer nothing else.'
            | t
        }}
      </p>
    }
    <div class="field">
      <span class="field-label">{{ 'Sign in with' | t }}</span>
      <app-segmented-control
        [options]="methods"
        [value]="draft().connection.authentication"
        (valueChange)="setMethod($event)"
      />
    </div>
    @if (draft().connection.authentication === 'password') {
      <app-secret-field
        label="Password"
        [stored]="draft().connection.hasSecret"
        [value]="draft().secrets.password"
        (valueChange)="draft.set(withSecret(draft(), 'password', $event))"
      />
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .warning {
      display: flex;
      gap: var(--space-3);
      align-items: center;
      margin: 0;
      color: var(--color-warning);
      font-size: var(--text-sm);
    }
  `,
})
export class FTPFields {
  readonly draft = model.required<ConnectionDraft>();
  readonly problems = input<Partial<Record<DraftField, string>>>({});
  readonly blurred = output<DraftField>();
  protected readonly methods: SegmentOption<string>[] = AUTHENTICATION_OPTIONS.ftp;
  protected readonly withSecret = withSecret;
  protected readonly encryptions: SegmentOption<string>[] = [
    { value: 'explicit', label: 'Require TLS' },
    { value: 'implicit', label: 'Implicit TLS' },
    { value: 'none', label: 'None' },
  ];

  protected setEncryption(encryption: string): void {
    this.draft.update((draft) => ({ ...draft, ftp: { ...draft.ftp, encryption } }));
  }

  protected setMethod(authentication: string): void {
    this.draft.set(withConnection(this.draft(), { authentication }));
  }
}
