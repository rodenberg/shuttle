import { Component, effect, inject, input, model, output, signal } from '@angular/core';
import { ApplicationService } from '@backend/app';
import { Service as ConnectionsService } from '@backend/features/connections';
import { ConnectionsStore } from '@core/connections/connections-store';
import { ToastStore } from '@core/notifications/toast-store';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { IconButton } from '@shared/icon-button';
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

const ALIAS_LOOKUP_DELAY_MILLISECONDS = 300;

/** The fields of an SFTP connection: host, user, sign-in, key file and secrets. */
@Component({
  selector: 'app-sftp-fields',
  imports: [TranslatePipe, IconButton, SegmentedControl, HostFields, SecretField],
  template: `
    <app-host-fields
      [(draft)]="draft"
      [problems]="problems()"
      [configured]="configured()"
      [hostSuggestions]="connections.sshHosts()"
      [showUser]="false"
      (blurred)="blurred.emit($event)"
    />
    <label class="field">
      <span class="field-label">{{ 'User' | t }}</span>
      <input
        class="text-input"
        spellcheck="false"
        autocomplete="off"
        [value]="draft().connection.user"
        [placeholder]="configured()?.user ?? ''"
        (input)="setUser($any($event.target).value)"
      />
    </label>
    <div class="field">
      <span class="field-label">{{ 'Sign in with' | t }}</span>
      <app-segmented-control
        [options]="methods"
        [value]="draft().connection.authentication"
        (valueChange)="setMethod($event)"
      />
    </div>
    @switch (draft().connection.authentication) {
      @case ('password') {
        <app-secret-field
          class="wide"
          label="Password"
          [stored]="draft().connection.hasSecret"
          [value]="draft().secrets.password"
          (valueChange)="setSecret('password', $event)"
        />
      }
      @case ('keyFile') {
        <label class="field" data-field="keyFile">
          <span class="field-label">{{ 'Key file' | t }}</span>
          <span class="with-button">
            <input
              class="text-input monospace"
              spellcheck="false"
              [class.invalid]="!!problems().keyFile"
              [value]="draft().sftp.identityFile"
              placeholder="~/.ssh/id_ed25519"
              (input)="setKeyFile($any($event.target).value)"
              (blur)="blurred.emit('keyFile')"
            />
            <app-icon-button
              icon="folderOpen"
              label="Choose a key file"
              [size]="14"
              (pressed)="chooseKey()"
            />
          </span>
          @if (problems().keyFile; as problem) {
            <span class="field-error">{{ problem | t }}</span>
          }
        </label>
        <app-secret-field
          label="Passphrase"
          placeholder="None"
          [stored]="draft().connection.hasSecret"
          [value]="draft().secrets.passphrase"
          (valueChange)="setSecret('passphrase', $event)"
        />
      }
      @default {
        <p class="field-hint wide">
          {{
            'Tries the ssh agent (1Password and Secretive included), the keys of your ssh configuration and the default keys, then asks for a password.'
              | t
          }}
        </p>
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }
    .with-button {
      position: relative;
      display: flex;
    }
    .with-button input {
      padding-right: 34px;
    }
    .with-button app-icon-button {
      position: absolute;
      top: 50%;
      right: 4px;
      transform: translateY(-50%);
    }
  `,
})
export class SFTPFields {
  readonly draft = model.required<ConnectionDraft>();
  readonly problems = input<Partial<Record<DraftField, string>>>({});
  readonly blurred = output<DraftField>();
  protected readonly connections = inject(ConnectionsStore);
  private readonly toasts = inject(ToastStore);
  protected readonly methods: SegmentOption<string>[] = AUTHENTICATION_OPTIONS.sftp;
  protected readonly configured = signal<{ user: string; port: number; key: string } | undefined>(
    undefined,
  );
  private lookupTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    effect(() => {
      const host = this.draft().connection.host.trim();
      clearTimeout(this.lookupTimer);
      this.lookupTimer = setTimeout(() => void this.lookUp(host), ALIAS_LOOKUP_DELAY_MILLISECONDS);
    });
  }

  protected setUser(user: string): void {
    this.draft.set(withConnection(this.draft(), { user }));
  }

  protected setMethod(authentication: string): void {
    this.draft.set(withConnection(this.draft(), { authentication }));
  }

  protected setKeyFile(identityFile: string): void {
    this.draft.update((draft) => ({ ...draft, sftp: { ...draft.sftp, identityFile } }));
  }

  protected setSecret(name: 'password' | 'passphrase', value: string): void {
    this.draft.set(withSecret(this.draft(), name, value));
  }

  protected async chooseKey(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    try {
      const directory = await ConnectionsService.KeysDirectory();
      const path = await ApplicationService.ChooseFile('Choose a key file', directory);
      if (path) {
        this.setKeyFile(path);
      }
    } catch (error) {
      this.toasts.showFailure(error);
    }
  }

  private async lookUp(host: string): Promise<void> {
    if (!host || !inDesktopHost() || !this.draft().sftp.useSshConfiguration) {
      this.configured.set(undefined);
      return;
    }
    const described = await ConnectionsService.DescribeSSHHost(host);
    if (!described.configured) {
      this.configured.set(undefined);
      return;
    }
    const key = (described.identityFiles ?? [])[0]?.split('/').pop() ?? '';
    this.configured.set({ user: described.user, port: described.port, key });
  }
}
