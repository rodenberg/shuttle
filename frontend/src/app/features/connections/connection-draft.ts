import type { Connection, FTPOptions, Provider, S3Options, SFTPOptions } from '@backend/domain';
import { Protocol } from '@backend/domain';
import type { Secrets } from '@backend/features/connections';
import { UNSET_TIME } from '@shared/format';

/** The protocols the editor offers. */
export type DraftProtocol = 'sftp' | 'ftp' | 's3';

/** Fields that can carry a validation message. */
export type DraftField =
  | 'name'
  | 'host'
  | 'port'
  | 'endpoint'
  | 'accountId'
  | 'accessKeyId'
  | 'profile'
  | 'region'
  | 'keyFile'
  | 'maximumTransfers';

/** What the editor holds: the connection with the options of every protocol, so switching keeps them, and the typed secrets. */
export interface ConnectionDraft {
  connection: Connection;
  sftp: SFTPOptions;
  ftp: FTPOptions;
  s3: S3Options;
  secrets: Secrets;
  /** True once the user typed in the name, which then stops following the host. */
  nameTouched: boolean;
}

/** A sign-in method of a protocol. */
export interface AuthenticationOption {
  value: string;
  label: string;
}

const MAXIMUM_PORT = 65535;
const MAXIMUM_TRANSFERS = 10;
const DEFAULT_PORTS: Record<DraftProtocol, number> = { sftp: 22, ftp: 21, s3: 0 };
const IMPLICIT_FTP_PORT = 990;

/** Sign-in methods per protocol, in the order of the segmented control. */
export const AUTHENTICATION_OPTIONS: Record<DraftProtocol, AuthenticationOption[]> = {
  sftp: [
    { value: 'password', label: 'Password' },
    { value: 'keyFile', label: 'Key file' },
    { value: 'agent', label: 'SSH agent' },
  ],
  ftp: [
    { value: 'password', label: 'Password' },
    { value: 'anonymous', label: 'Anonymous' },
  ],
  s3: [
    { value: 'accessKey', label: 'Access key' },
    { value: 'profile', label: 'AWS profile' },
    { value: 'environment', label: 'Environment' },
  ],
};

const DEFAULT_AUTHENTICATION: Record<DraftProtocol, string> = {
  sftp: 'agent',
  ftp: 'password',
  s3: 'accessKey',
};

/** The seven label colors, in the order of the picker. */
export const COLOR_LABELS = ['red', 'orange', 'yellow', 'green', 'blue', 'purple', 'grey'] as const;

function defaultSFTP(): SFTPOptions {
  return {
    identityFile: '',
    useSshConfiguration: true,
    jumpConnectionId: '',
    keepAliveSeconds: 0,
    uploadUnderTemporaryName: null,
  };
}

function defaultFTP(): FTPOptions {
  return {
    encryption: 'explicit',
    passive: true,
    encoding: 'utf-8',
    trustSystemCertificates: true,
    uploadUnderTemporaryName: null,
  };
}

function defaultS3(): S3Options {
  return {
    provider: 'aws',
    region: 'us-east-1',
    endpoint: '',
    bucket: '',
    profile: '',
    accessKeyId: '',
    addressing: 'auto',
    storageClass: '',
    serverSideEncryption: '',
    kmsKeyId: '',
    acl: '',
    accountId: '',
  };
}

function emptySecrets(): Secrets {
  return { password: '', passphrase: '', secretAccessKey: '', sessionToken: '', clear: false };
}

/** A new connection of a protocol. */
export function newDraft(protocol: DraftProtocol = 'sftp', folderId = ''): ConnectionDraft {
  const connection = {
    id: '',
    folderId,
    name: '',
    protocol: protocol as Protocol,
    host: '',
    port: 0,
    user: '',
    authentication: DEFAULT_AUTHENTICATION[protocol],
    remoteStartPath: '',
    localStartPath: '',
    color: '',
    notes: '',
    starred: false,
    maximumTransfers: 0,
    hasSecret: false,
    position: 0,
    createdAt: UNSET_TIME,
    updatedAt: UNSET_TIME,
    lastConnectedAt: UNSET_TIME,
  } as Connection;
  return {
    connection,
    sftp: defaultSFTP(),
    ftp: defaultFTP(),
    s3: defaultS3(),
    secrets: emptySecrets(),
    nameTouched: false,
  };
}

/** The draft of a saved connection; its secrets stay where they are. */
export function fromConnection(connection: Connection): ConnectionDraft {
  return {
    connection: { ...connection },
    sftp: { ...defaultSFTP(), ...(connection.sftp ?? {}) },
    ftp: { ...defaultFTP(), ...(connection.ftp ?? {}) },
    s3: { ...defaultS3(), ...(connection.s3 ?? {}) },
    secrets: emptySecrets(),
    nameTouched: true,
  };
}

/** Switches the protocol, keeping name, folder, color, start folders and notes. */
export function switchProtocol(draft: ConnectionDraft, protocol: DraftProtocol): ConnectionDraft {
  if (draft.connection.protocol === protocol) {
    return draft;
  }
  const connection = {
    ...draft.connection,
    protocol: protocol as Protocol,
    port: 0,
    authentication: DEFAULT_AUTHENTICATION[protocol],
  };
  const next = { ...draft, connection, secrets: emptySecrets() };
  return next.nameTouched
    ? next
    : { ...next, connection: { ...connection, name: suggestedName(next) } };
}

/** Resets region, endpoint and the upload settings from a provider preset. */
export function applyProvider(draft: ConnectionDraft, provider: Provider): ConnectionDraft {
  const regions = provider.regions ?? [];
  const region = provider.fixedRegion || (provider.regionTyped ? '' : (regions[0] ?? ''));
  const s3: S3Options = {
    ...draft.s3,
    provider: provider.id,
    region: provider.id === 'aws' ? draft.s3.region || 'us-east-1' : region,
    endpoint: '',
    addressing: provider.addressing || 'auto',
    storageClass: '',
    serverSideEncryption: '',
    kmsKeyId: '',
    acl: '',
  };
  return { ...draft, s3 };
}

/** The name the editor proposes: the host, or the bucket, or the profile. */
export function suggestedName(draft: ConnectionDraft): string {
  if (draft.connection.protocol === 's3') {
    return draft.s3.bucket || (draft.s3.profile ? `aws-${draft.s3.profile}` : '');
  }
  return draft.connection.host.trim();
}

/** Sets a field of the connection, and the name while it follows the host. */
export function withConnection(
  draft: ConnectionDraft,
  partial: Partial<Connection>,
): ConnectionDraft {
  const next = { ...draft, connection: { ...draft.connection, ...partial } };
  if ('name' in partial) {
    next.nameTouched = (partial.name ?? '') !== '';
  }
  return followName(next);
}

/** Sets S3 options, and the name while it follows the bucket. */
export function withS3(draft: ConnectionDraft, partial: Partial<S3Options>): ConnectionDraft {
  return followName({ ...draft, s3: { ...draft.s3, ...partial } });
}

function followName(draft: ConnectionDraft): ConnectionDraft {
  if (draft.nameTouched) {
    return draft;
  }
  return { ...draft, connection: { ...draft.connection, name: suggestedName(draft) } };
}

/** The port of the protocol when none is typed. */
export function defaultPort(draft: ConnectionDraft): number {
  const protocol = draft.connection.protocol as DraftProtocol;
  if (protocol === 'ftp' && draft.ftp.encryption === 'implicit') {
    return IMPLICIT_FTP_PORT;
  }
  return DEFAULT_PORTS[protocol] ?? 0;
}

/** Checks a draft; returns a message per field with a problem, in the order of the form. */
export function validate(
  draft: ConnectionDraft,
  existingNames: readonly string[],
  providers: readonly Provider[],
): Partial<Record<DraftField, string>> {
  const problems: Partial<Record<DraftField, string>> = {};
  const connection = draft.connection;
  const name = connection.name.trim();
  if (!name) {
    problems.name = 'A name is required';
  } else if (existingNames.some((existing) => existing.toLowerCase() === name.toLowerCase())) {
    problems.name = 'Another connection has this name';
  }
  if (connection.protocol !== 's3') {
    if (!connection.host.trim()) {
      problems.host = 'A host is required';
    }
    if (
      connection.port < 0 ||
      connection.port > MAXIMUM_PORT ||
      !Number.isInteger(connection.port)
    ) {
      problems.port = 'The port is between 1 and 65535';
    }
    if (
      connection.protocol === 'sftp' &&
      connection.authentication === 'keyFile' &&
      !draft.sftp.identityFile.trim()
    ) {
      problems.keyFile = 'Choose a key file';
    }
  } else {
    const preset = providers.find((provider) => provider.id === draft.s3.provider);
    if (preset?.endpointTyped && !draft.s3.endpoint.trim()) {
      problems.endpoint = 'This provider needs an endpoint';
    }
    if (preset?.needsAccountId && !draft.s3.accountId.trim() && !draft.s3.endpoint.trim()) {
      problems.accountId = 'The account ID is required';
    }
    if (preset?.regionTyped && !draft.s3.region.trim()) {
      problems.region = 'A region is required';
    }
    if (connection.authentication === 'accessKey' && !draft.s3.accessKeyId.trim()) {
      problems.accessKeyId = 'The access key ID is required';
    }
    if (connection.authentication === 'profile' && !draft.s3.profile.trim()) {
      problems.profile = 'Choose a profile';
    }
  }
  if (connection.maximumTransfers < 0 || connection.maximumTransfers > MAXIMUM_TRANSFERS) {
    problems.maximumTransfers = 'Between 0 and 10';
  }
  return problems;
}

/** The connection to save, with only the options of its protocol. */
export function toConnection(draft: ConnectionDraft): Connection {
  const connection: Connection = {
    ...draft.connection,
    name: draft.connection.name.trim(),
    host: draft.connection.host.trim(),
  };
  connection.sftp = connection.protocol === 'sftp' ? { ...draft.sftp } : null;
  connection.ftp = connection.protocol === 'ftp' ? { ...draft.ftp } : null;
  connection.s3 = connection.protocol === 's3' ? { ...draft.s3 } : null;
  if (connection.protocol === 's3') {
    connection.host = '';
    connection.port = 0;
    connection.user = '';
  }
  if (connection.protocol === 'ftp' && connection.authentication === 'anonymous') {
    connection.user = connection.user || 'anonymous';
  }
  return connection;
}

/** The secrets to store: only those of the chosen sign-in method; empty keeps the stored ones. */
export function toSecrets(draft: ConnectionDraft): Secrets {
  const typed = draft.secrets;
  const secrets: Secrets = {
    password: '',
    passphrase: '',
    secretAccessKey: '',
    sessionToken: '',
    clear: false,
  };
  switch (draft.connection.authentication) {
    case 'password':
      secrets.password = typed.password;
      break;
    case 'keyFile':
      secrets.passphrase = typed.passphrase;
      break;
    case 'accessKey':
      secrets.secretAccessKey = typed.secretAccessKey;
      secrets.sessionToken = typed.sessionToken;
      break;
  }
  return secrets;
}

/** The one line summary of what Advanced holds. */
export function advancedSummary(protocol: DraftProtocol): string {
  switch (protocol) {
    case 'sftp':
      return 'jump host, keep-alive, transfer limits, temporary names';
    case 'ftp':
      return 'passive mode, file name encoding, certificates, transfer limits';
    default:
      return 'endpoint, addressing, storage class, encryption, ACL, transfer limits';
  }
}

/** Sets one typed secret. */
export function withSecret(
  draft: ConnectionDraft,
  name: keyof Omit<Secrets, 'clear'>,
  value: string,
): ConnectionDraft {
  return { ...draft, secrets: { ...draft.secrets, [name]: value } };
}

/** What a quick session tells of its connection, for "Save this connection". */
export interface QuickSessionSource {
  name: string;
  protocol: string;
  address: string;
  remotePath: string;
  insecure: boolean;
}

const ADDRESS_PATTERN = /^([a-z0-9]+):\/\/(?:([^@/]*)@)?([^/:]*|\[[^\]]*\])(?::(\d+))?(\/.*)?$/i;

/** Jurisdictions R2 writes between the account and its endpoint suffix. */
const R2_JURISDICTIONS = ['eu', 'fedramp'];

/**
 * The R2 options of the host of an r2:// address: ACCOUNT, or ACCOUNT.eu,
 * whose endpoint must be typed since the account pattern lacks the
 * jurisdiction.
 */
function r2Options(host: string): Partial<S3Options> {
  const [account, jurisdiction] = host.toLowerCase().split('.');
  const options: Partial<S3Options> = {
    provider: 'r2',
    region: 'auto',
    addressing: 'virtual',
    accountId: account ?? '',
    endpoint: '',
  };
  if (jurisdiction && R2_JURISDICTIONS.includes(jurisdiction)) {
    options.endpoint = `https://${account}.${jurisdiction}.r2.cloudflarestorage.com`;
  }
  return options;
}

/**
 * The R2 options of a pasted R2 endpoint URL, such as the S3 API URL the
 * Cloudflare dashboard shows for a bucket:
 * https://ACCOUNT.r2.cloudflarestorage.com/bucket. Undefined for other text.
 */
export function r2FromURL(text: string): Partial<S3Options> | undefined {
  const match =
    /^(?:https?:\/\/)?([a-z0-9.-]+)\.r2\.cloudflarestorage\.com(?::\d+)?(?:\/([^/?#]*))?/i.exec(
      text.trim(),
    );
  if (!match) {
    return undefined;
  }
  // [bucket.]ACCOUNT[.jurisdiction], as the backend reads it.
  const labels = match[1].toLowerCase().split('.');
  const jurisdiction =
    labels.length > 1 && R2_JURISDICTIONS.includes(labels.at(-1)!) ? labels.pop() : '';
  const account = labels.pop() ?? '';
  const bucket = match[2] || labels.join('.');
  const options = r2Options(jurisdiction ? `${account}.${jurisdiction}` : account);
  return bucket ? { ...options, bucket } : options;
}

/**
 * A new draft from a quick session: its address (sftp://user@host:port,
 * ftp:// for plain FTP, ftps:// otherwise, s3://ACCESSKEYID@bucket,
 * r2://ACCESSKEYID@ACCOUNT/bucket), its name and the folder it shows.
 */
export function fromQuickSession(session: QuickSessionSource): ConnectionDraft {
  const protocol = (
    ['sftp', 'ftp', 's3'].includes(session.protocol) ? session.protocol : 'sftp'
  ) as DraftProtocol;
  let draft = newDraft(protocol);
  const match = ADDRESS_PATTERN.exec(session.address.trim());
  if (protocol === 's3' && match?.[1].toLowerCase() === 'r2') {
    draft = withS3(draft, {
      ...r2Options(match[3]),
      bucket: match[5]?.replace(/^\/|\/$/g, '') ?? '',
      accessKeyId: match[2] ?? '',
    });
  } else if (protocol === 's3') {
    draft = withS3(draft, { bucket: match?.[3] ?? '', accessKeyId: match?.[2] ?? '' });
  } else if (match) {
    const port = match[4] ? Number.parseInt(match[4], 10) : 0;
    const user = match[2] ? decodeURIComponent(match[2]) : '';
    draft = withConnection(draft, { host: match[3].replace(/^\[|\]$/g, ''), user, port });
    if (protocol === 'ftp') {
      const encryption =
        session.insecure || match[1].toLowerCase() === 'ftp'
          ? 'none'
          : port === IMPLICIT_FTP_PORT
            ? 'implicit'
            : 'explicit';
      draft = { ...draft, ftp: { ...draft.ftp, encryption } };
      if (!user || user.toLowerCase() === 'anonymous') {
        draft = withConnection(draft, { authentication: 'anonymous' });
      }
    }
  }
  return withConnection(draft, { name: session.name, remoteStartPath: session.remotePath });
}
