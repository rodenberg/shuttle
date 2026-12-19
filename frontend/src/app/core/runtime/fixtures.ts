import type { Bookmark, Connection, Entry, Folder, Session, Transfer } from '@backend/domain';
import { Protocol, SessionState } from '@backend/domain';

/**
 * Sample data for working on the interface under `ng serve`, outside the
 * desktop window, where the backend is absent.
 */
const NOW = new Date();
const minutesAgo = (minutes: number) => new Date(NOW.getTime() - minutes * 60000).toISOString();
const daysAgo = (days: number) => new Date(NOW.getTime() - days * 86400000).toISOString();

export const FIXTURE_FOLDERS: Folder[] = [
  { id: 'work', name: 'Work', position: 0, collapsed: false, createdAt: daysAgo(30) },
  { id: 'clients', name: 'Clients', position: 1, collapsed: false, createdAt: daysAgo(30) },
];

function connection(partial: Partial<Connection>): Connection {
  return {
    id: '',
    folderId: '',
    name: '',
    protocol: Protocol.ProtocolSFTP,
    host: '',
    port: 0,
    user: '',
    authentication: 'agent',
    remoteStartPath: '',
    localStartPath: '',
    color: '',
    notes: '',
    starred: false,
    maximumTransfers: 0,
    hasSecret: false,
    position: 0,
    createdAt: daysAgo(10),
    updatedAt: daysAgo(1),
    lastConnectedAt: minutesAgo(14),
    ...partial,
  } as Connection;
}

export const FIXTURE_CONNECTIONS: Connection[] = [
  connection({
    id: 'prod',
    folderId: 'work',
    name: 'prod-web-01',
    host: '10.20.4.17',
    user: 'deploy',
    color: 'red',
    starred: true,
    sftp: {
      identityFile: '',
      useSshConfiguration: true,
      jumpConnectionId: '',
      keepAliveSeconds: 0,
      uploadUnderTemporaryName: null,
    },
  }),
  connection({
    id: 'staging',
    folderId: 'work',
    name: 'staging-web',
    host: 'staging.internal',
    user: 'deploy',
    position: 1,
  }),
  connection({
    id: 'exports',
    folderId: 'work',
    name: 'data-exports',
    protocol: Protocol.ProtocolS3,
    authentication: 'profile',
    position: 2,
    s3: {
      provider: 'aws',
      region: 'us-east-1',
      endpoint: '',
      bucket: 'data-exports',
      profile: 'prod',
      accessKeyId: '',
      addressing: 'auto',
      storageClass: '',
      serverSideEncryption: '',
      kmsKeyId: '',
      acl: '',
      accountId: '',
    },
  }),
  connection({
    id: 'dropbox',
    folderId: 'clients',
    name: 'acme-dropbox',
    protocol: Protocol.ProtocolFTP,
    host: 'ftp.acme.example',
    user: 'acme',
    authentication: 'password',
    ftp: {
      encryption: 'explicit',
      passive: true,
      encoding: 'utf-8',
      trustSystemCertificates: true,
      uploadUnderTemporaryName: null,
    },
  }),
  connection({
    id: 'legacy',
    folderId: 'clients',
    name: 'legacy-vendor',
    protocol: Protocol.ProtocolFTP,
    host: 'files.vendor.example',
    user: 'vendor',
    authentication: 'password',
    position: 1,
    ftp: {
      encryption: 'none',
      passive: true,
      encoding: 'utf-8',
      trustSystemCertificates: true,
      uploadUnderTemporaryName: null,
    },
  }),
];

export const FIXTURE_SESSION: Session = {
  id: 'fixture-session',
  connectionId: 'prod',
  name: 'prod-web-01',
  protocol: Protocol.ProtocolSFTP,
  color: 'red',
  address: 'sftp://deploy@10.20.4.17',
  state: SessionState.SessionConnected,
  security: 'ssh-ed25519 · verified',
  securityDetail: 'SHA256:3m0o5X8fQh9...',
  insecure: false,
  homePath: '/home/deploy',
  remotePath: '/var/www/acme/current',
  localPath: '/Users/you/Sites/acme-site/dist',
  localHidden: false,
  capabilities: {
    permissions: true,
    rename: true,
    serverSideCopy: false,
    checksums: false,
    resumeUploads: true,
    shareLinks: false,
    storageClasses: [],
    versions: false,
    freeSpace: true,
    buckets: false,
    paged: false,
    setModifiedTime: true,
    minutePrecision: false,
    metadata: false,
  },
  connectedAt: minutesAgo(14),
  failureKind: '',
  failureMessage: '',
  quick: false,
  temporaryCredentials: false,
  revision: 0,
} as Session;

function entry(
  name: string,
  kind: string,
  size: number,
  modifiedAt: string,
  permissions = '',
): Entry {
  return {
    name,
    path: name,
    kind,
    size,
    modifiedAt,
    permissions,
    owner: 'deploy',
    group: 'www',
    linkTarget: '',
    linkToFolder: false,
    storageClass: '',
    etag: '',
    hidden: name.startsWith('.'),
    region: '',
  } as Entry;
}

/** A folder listing, with paths set under the folder. */
export function fixtureListing(folder: string, remote: boolean): Entry[] {
  const entries = [
    entry('assets', 'folder', 0, minutesAgo(60), 'drwxr-xr-x'),
    entry('fonts', 'folder', 0, daysAgo(4), 'drwxr-xr-x'),
    entry('images', 'folder', 0, minutesAgo(60), 'drwxr-xr-x'),
    entry('app.4f1c2a.js', 'file', 48_000_000, minutesAgo(60), '-rw-r--r--'),
    entry('app.4f1c2a.js.map', 'file', 21_700_000, minutesAgo(60), '-rw-r--r--'),
    entry('index.html', 'file', 4_200, minutesAgo(60), '-rw-r--r--'),
    entry('styles.91be.css', 'file', 312_000, minutesAgo(60), '-rw-r--r--'),
    entry('robots.txt', 'file', 96, daysAgo(46), '-rw-r--r--'),
    entry('favicon.ico', 'file', 15_000, daysAgo(88), '-rw-r--r--'),
    entry('.htaccess', 'file', 1_200, daysAgo(110), '-rw-r-----'),
  ];
  const separator = remote ? '/' : '/';
  return entries.map((item) => ({
    ...item,
    path: `${folder.replace(/\/$/, '')}${separator}${item.name}`,
    permissions: remote ? item.permissions : '',
  }));
}

export const FIXTURE_TRANSFERS: Transfer[] = [
  {
    id: 't1',
    batchId: 'b1',
    connectionId: 'prod',
    sessionId: 'fixture-session',
    connectionName: 'prod-web-01',
    direction: 'upload',
    localPath: '/Users/you/Sites/acme-site/dist/app.4f1c2a.js',
    remotePath: '/var/www/acme/current/app.4f1c2a.js',
    sizeBytes: 48_000_000,
    transferredBytes: 12_400_000,
    status: 'active',
    attempts: 1,
    verification: '',
    failureKind: '',
    failureMessage: '',
    failureDetail: '',
    canResume: false,
    position: 1,
    queuedAt: minutesAgo(1),
    startedAt: minutesAgo(1),
    finishedAt: '',
  },
  {
    id: 't2',
    batchId: 'b1',
    connectionId: 'prod',
    sessionId: 'fixture-session',
    connectionName: 'prod-web-01',
    direction: 'upload',
    localPath: '/Users/you/Sites/acme-site/dist/index.html',
    remotePath: '/var/www/acme/current/index.html',
    sizeBytes: 4_200,
    transferredBytes: 0,
    status: 'queued',
    attempts: 0,
    verification: '',
    failureKind: '',
    failureMessage: '',
    failureDetail: '',
    canResume: false,
    position: 2,
    queuedAt: minutesAgo(1),
    startedAt: '',
    finishedAt: '',
  },
  {
    id: 't3',
    batchId: 'b2',
    connectionId: 'exports',
    sessionId: 'fixture-session',
    connectionName: 'data-exports',
    direction: 'download',
    localPath: '/Users/you/Downloads/exports/2026-12-14.parquet',
    remotePath: '/warehouse/exports/2026/2026-12-14.parquet',
    sizeBytes: 1_740_000_000,
    transferredBytes: 412_000_000,
    status: 'failed',
    attempts: 3,
    verification: '',
    failureKind: 'connectionLost',
    failureMessage: 'The connection dropped during the transfer',
    failureDetail:
      '09:41:02 GET /warehouse/exports/2026/2026-12-14.parquet\n09:41:31 read: connection reset by peer',
    canResume: true,
    position: 3,
    queuedAt: minutesAgo(20),
    startedAt: minutesAgo(19),
    finishedAt: minutesAgo(10),
  },
] as Transfer[];

export const FIXTURE_BOOKMARKS: Bookmark[] = [
  {
    id: 'bm1',
    connectionId: 'prod',
    name: 'current',
    path: '/var/www/acme/current',
    position: 0,
    createdAt: daysAgo(3),
  },
  {
    id: 'bm2',
    connectionId: 'exports',
    name: '2026',
    path: '/warehouse/exports/2026',
    position: 0,
    createdAt: daysAgo(3),
  },
];
