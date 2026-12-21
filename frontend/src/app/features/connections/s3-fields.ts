import { Component, computed, inject, input, model, output } from '@angular/core';
import type { S3Options } from '@backend/domain';
import { ConnectionsStore } from '@core/connections/connections-store';
import { isSetTime, formatDate } from '@shared/format';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';
import {
  applyProvider,
  AUTHENTICATION_OPTIONS,
  r2FromURL,
  withConnection,
  withS3,
  withSecret,
  type ConnectionDraft,
  type DraftField,
} from './connection-draft';
import { SecretField } from './secret-field';

/** The fields of an S3 connection: provider, region, bucket and credentials. */
@Component({
  selector: 'app-s3-fields',
  imports: [TranslatePipe, SegmentedControl, SelectMenu, SecretField],
  templateUrl: './s3-fields.html',
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class S3Fields {
  readonly draft = model.required<ConnectionDraft>();
  readonly problems = input<Partial<Record<DraftField, string>>>({});
  readonly blurred = output<DraftField>();
  private readonly connections = inject(ConnectionsStore);
  protected readonly methods: SegmentOption<string>[] = AUTHENTICATION_OPTIONS.s3;
  protected readonly withSecret = withSecret;

  protected readonly preset = computed(() =>
    this.connections.providers().find((provider) => provider.id === this.draft().s3.provider),
  );
  protected readonly providerOptions = computed<SelectMenuOption<string>[]>(() => {
    const providers = this.connections.providers();
    return providers.length > 0
      ? providers.map((provider) => ({ value: provider.id, label: provider.name }))
      : [{ value: 'aws', label: 'Amazon S3' }];
  });
  protected readonly regionOptions = computed<SelectMenuOption<string>[]>(() =>
    (this.preset()?.regions ?? []).map((region) => ({ value: region, label: region })),
  );
  protected readonly profileOptions = computed<SelectMenuOption<string>[]>(() =>
    this.connections.awsProfiles().map((profile) => ({ value: profile.name, label: profile.name })),
  );
  protected readonly profileHint = computed(() => {
    const profile = this.connections
      .awsProfiles()
      .find((candidate) => candidate.name === this.draft().s3.profile);
    if (!profile) {
      return this.connections.awsProfiles().length === 0
        ? 'No profile found in ~/.aws/config or ~/.aws/credentials'
        : '';
    }
    switch (profile.kind) {
      case 'static':
        return 'Static keys from ~/.aws/credentials';
      case 'sso':
        return isSetTime(profile.ssoExpiresAt)
          ? `SSO sign-in, cached until ${formatDate(profile.ssoExpiresAt)}`
          : `SSO: sign in with aws sso login --profile ${profile.name}`;
      case 'role':
        return 'Assumes a role';
      case 'process':
        return 'Credentials from a command';
    }
    return '';
  });

  protected setProvider(identifier: string): void {
    const provider = this.connections.providers().find((candidate) => candidate.id === identifier);
    if (provider) {
      this.draft.set(applyProvider(this.draft(), provider));
    } else {
      this.set({ provider: identifier });
    }
  }

  protected set(partial: Partial<S3Options>): void {
    this.draft.set(withS3(this.draft(), partial));
  }

  /** Reads the account out of an R2 endpoint URL pasted or typed in the account field. */
  protected setAccountId(text: string): void {
    const pasted = r2FromURL(text);
    if (!pasted) {
      this.set({ accountId: text.trim() });
      return;
    }
    const bucket = this.draft().s3.bucket || pasted.bucket || '';
    this.set({ accountId: pasted.accountId, endpoint: pasted.endpoint, bucket });
  }

  protected setMethod(authentication: string): void {
    this.draft.set(withConnection(this.draft(), { authentication }));
  }

  protected setProfile(profile: string): void {
    const found = this.connections.awsProfiles().find((candidate) => candidate.name === profile);
    const partial: Partial<S3Options> = { profile };
    if (found?.region && this.draft().s3.provider === 'aws') {
      partial.region = found.region;
    }
    this.set(partial);
  }

  protected setSecret(name: 'secretAccessKey' | 'sessionToken', value: string): void {
    this.draft.set(withSecret(this.draft(), name, value));
  }
}
