import type { Provider } from '@backend/domain';
import {
  advancedSummary,
  applyProvider,
  defaultPort,
  fromConnection,
  fromQuickSession,
  newDraft,
  r2FromURL,
  suggestedName,
  switchProtocol,
  toConnection,
  toSecrets,
  validate,
  withConnection,
  withS3,
  withSecret,
} from './connection-draft';

function provider(partial: Partial<Provider>): Provider {
  return {
    id: 'aws',
    name: 'Amazon S3',
    endpointPattern: '',
    endpointTyped: false,
    needsAccountId: false,
    regions: [],
    fixedRegion: '',
    regionTyped: false,
    addressing: 'virtual',
    storageClasses: [],
    storageClassTyped: false,
    encryptions: [],
    acls: [],
    versions: false,
    ...partial,
  };
}

const AWS = provider({
  id: 'aws',
  regions: ['us-east-1', 'eu-west-1'],
  storageClasses: ['STANDARD'],
  encryptions: ['AES256'],
});
const R2 = provider({ id: 'r2', name: 'Cloudflare R2', needsAccountId: true, fixedRegion: 'auto' });
const MINIO = provider({
  id: 'minio',
  name: 'MinIO',
  endpointTyped: true,
  fixedRegion: 'us-east-1',
  addressing: 'path',
});
const B2 = provider({ id: 'b2', name: 'Backblaze B2', regions: ['us-west-004', 'eu-central-003'] });
const OTHER = provider({
  id: 'other',
  name: 'Other',
  endpointTyped: true,
  regionTyped: true,
  addressing: 'auto',
});
const PROVIDERS = [AWS, R2, MINIO, B2, OTHER];

describe('newDraft', () => {
  it('starts each protocol with its default sign-in', () => {
    expect(newDraft('sftp').connection.authentication).toBe('agent');
    expect(newDraft('ftp').connection.authentication).toBe('password');
    expect(newDraft('s3').connection.authentication).toBe('accessKey');
  });

  it('requires TLS for FTP and reads the ssh configuration for SFTP', () => {
    const draft = newDraft('ftp');
    expect(draft.ftp.encryption).toBe('explicit');
    expect(draft.ftp.passive).toBe(true);
    expect(draft.sftp.useSshConfiguration).toBe(true);
  });

  it('puts the connection in the folder it was created from', () => {
    expect(newDraft('sftp', 'work').connection.folderId).toBe('work');
  });
});

describe('defaultPort', () => {
  it('follows the protocol and the FTP encryption', () => {
    expect(defaultPort(newDraft('sftp'))).toBe(22);
    expect(defaultPort(newDraft('ftp'))).toBe(21);
    const implicit = newDraft('ftp');
    expect(defaultPort({ ...implicit, ftp: { ...implicit.ftp, encryption: 'implicit' } })).toBe(
      990,
    );
    expect(defaultPort(newDraft('s3'))).toBe(0);
  });
});

describe('name filling', () => {
  it('follows the host until the user types a name', () => {
    let draft = withConnection(newDraft('sftp'), { host: 'prod.example.com' });
    expect(draft.connection.name).toBe('prod.example.com');
    draft = withConnection(draft, { name: 'prod' });
    draft = withConnection(draft, { host: 'other.example.com' });
    expect(draft.connection.name).toBe('prod');
  });

  it('follows the host again once the name is cleared', () => {
    let draft = withConnection(newDraft('sftp'), { name: 'typed' });
    draft = withConnection(draft, { name: '' });
    draft = withConnection(draft, { host: 'files.example.com' });
    expect(draft.connection.name).toBe('files.example.com');
  });

  it('follows the bucket, or the profile, for S3', () => {
    expect(withS3(newDraft('s3'), { bucket: 'data-exports' }).connection.name).toBe('data-exports');
    expect(suggestedName(withS3(newDraft('s3'), { profile: 'prod' }))).toBe('aws-prod');
  });

  it('keeps a saved name', () => {
    const saved = toConnection(withConnection(newDraft('sftp'), { name: 'prod', host: 'a' }));
    const draft = withConnection(fromConnection(saved), { host: 'b' });
    expect(draft.connection.name).toBe('prod');
  });
});

describe('switchProtocol', () => {
  it('keeps name, folder, color, start folders and notes', () => {
    let draft = withConnection(newDraft('sftp', 'work'), {
      name: 'prod',
      color: 'red',
      remoteStartPath: '/var/www',
      localStartPath: '/Users/me/site',
      notes: 'careful',
    });
    draft = switchProtocol(draft, 's3');
    expect(draft.connection).toMatchObject({
      protocol: 's3',
      name: 'prod',
      folderId: 'work',
      color: 'red',
      remoteStartPath: '/var/www',
      localStartPath: '/Users/me/site',
      notes: 'careful',
    });
  });

  it('resets the sign-in, the port and the typed secrets', () => {
    let draft = withConnection(newDraft('sftp'), { port: 2222, authentication: 'password' });
    draft = withSecret(draft, 'password', 'hunter2');
    draft = switchProtocol(draft, 'ftp');
    expect(draft.connection.port).toBe(0);
    expect(draft.connection.authentication).toBe('password');
    expect(draft.secrets.password).toBe('');
  });

  it('keeps the options of the protocol left, for coming back', () => {
    let draft = newDraft('sftp');
    draft = { ...draft, sftp: { ...draft.sftp, identityFile: '~/.ssh/deploy' } };
    draft = switchProtocol(switchProtocol(draft, 'ftp'), 'sftp');
    expect(draft.sftp.identityFile).toBe('~/.ssh/deploy');
  });

  it('changes nothing for the same protocol', () => {
    const draft = newDraft('ftp');
    expect(switchProtocol(draft, 'ftp')).toBe(draft);
  });
});

describe('applyProvider', () => {
  it('uses the fixed region of R2 and clears the upload settings', () => {
    let draft = withS3(newDraft('s3'), {
      storageClass: 'GLACIER',
      serverSideEncryption: 'AES256',
      acl: 'private',
      endpoint: 'https://old',
    });
    draft = applyProvider(draft, R2);
    expect(draft.s3).toMatchObject({
      provider: 'r2',
      region: 'auto',
      endpoint: '',
      storageClass: '',
      serverSideEncryption: '',
      acl: '',
    });
  });

  it('picks the first region of a listed provider and the path style of MinIO', () => {
    expect(applyProvider(newDraft('s3'), B2).s3.region).toBe('us-west-004');
    expect(applyProvider(newDraft('s3'), MINIO).s3.addressing).toBe('path');
  });

  it('keeps the AWS region chosen before', () => {
    const draft = withS3(newDraft('s3'), { region: 'eu-west-1' });
    expect(applyProvider(draft, AWS).s3.region).toBe('eu-west-1');
  });

  it('leaves a typed region empty for other providers', () => {
    expect(applyProvider(newDraft('s3'), OTHER).s3.region).toBe('');
  });
});

describe('validate', () => {
  it('requires a name and a host', () => {
    expect(validate(newDraft('sftp'), [], PROVIDERS)).toEqual({
      name: 'A name is required',
      host: 'A host is required',
    });
  });

  it('refuses a name already used, case ignored', () => {
    const draft = withConnection(newDraft('sftp'), { name: 'Prod', host: 'prod' });
    expect(validate(draft, ['prod'], PROVIDERS).name).toBe('Another connection has this name');
  });

  it('checks the port range', () => {
    const draft = withConnection(newDraft('sftp'), { host: 'a', port: 70000 });
    expect(validate(draft, [], PROVIDERS).port).toBe('The port is between 1 and 65535');
  });

  it('asks for a key file when signing in with one', () => {
    const draft = withConnection(newDraft('sftp'), { host: 'a', authentication: 'keyFile' });
    expect(validate(draft, [], PROVIDERS).keyFile).toBe('Choose a key file');
  });

  it('asks S3 for what the provider needs', () => {
    expect(
      validate(applyProvider(withS3(newDraft('s3'), { bucket: 'b' }), MINIO), [], PROVIDERS),
    ).toEqual({
      endpoint: 'This provider needs an endpoint',
      accessKeyId: 'The access key ID is required',
    });
    expect(
      validate(
        applyProvider(withS3(newDraft('s3'), { bucket: 'b', accessKeyId: 'AKIA' }), R2),
        [],
        PROVIDERS,
      ),
    ).toEqual({
      accountId: 'The account ID is required',
    });
    const profile = withConnection(withS3(newDraft('s3'), { bucket: 'b' }), {
      authentication: 'profile',
    });
    expect(validate(profile, [], PROVIDERS)).toEqual({ profile: 'Choose a profile' });
  });

  it('accepts a complete connection', () => {
    const draft = withConnection(newDraft('ftp'), { host: 'ftp.example.com' });
    expect(validate(draft, ['other'], PROVIDERS)).toEqual({});
  });

  it('limits transfers at once to ten', () => {
    const draft = withConnection(newDraft('sftp'), { host: 'a', maximumTransfers: 11 });
    expect(validate(draft, [], PROVIDERS).maximumTransfers).toBe('Between 0 and 10');
  });
});

describe('toConnection and fromConnection', () => {
  it('sends times Go can read on a new connection', () => {
    const connection = toConnection(newDraft('s3'));
    for (const time of [connection.createdAt, connection.updatedAt, connection.lastConnectedAt]) {
      expect(time).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/);
    }
  });

  it('keeps only the options of the protocol', () => {
    const connection = toConnection(
      withConnection(newDraft('ftp'), { host: ' ftp.example.com ', name: ' files ' }),
    );
    expect(connection.ftp).not.toBeNull();
    expect(connection.sftp).toBeNull();
    expect(connection.s3).toBeNull();
    expect(connection.host).toBe('ftp.example.com');
    expect(connection.name).toBe('files');
  });

  it('clears host, port and user of an S3 connection', () => {
    const draft = withConnection(withS3(newDraft('s3'), { bucket: 'b' }), {
      host: 'left over',
      port: 22,
      user: 'x',
    });
    expect(toConnection(draft)).toMatchObject({ host: '', port: 0, user: '' });
  });

  it('signs in as anonymous for anonymous FTP', () => {
    const draft = withConnection(newDraft('ftp'), { host: 'a', authentication: 'anonymous' });
    expect(toConnection(draft).user).toBe('anonymous');
  });

  it('round trips a saved connection', () => {
    let draft = withConnection(newDraft('sftp', 'work'), {
      name: 'prod',
      host: '10.0.0.1',
      user: 'deploy',
      port: 2222,
      color: 'red',
    });
    draft = {
      ...draft,
      sftp: { ...draft.sftp, identityFile: '~/.ssh/id_ed25519', jumpConnectionId: 'bastion' },
    };
    const saved = { ...toConnection(draft), id: 'prod-id', hasSecret: true };
    const again = toConnection(fromConnection(saved));
    expect(again).toEqual(saved);
  });

  it('starts a saved connection without typed secrets', () => {
    const saved = {
      ...toConnection(withConnection(newDraft('sftp'), { name: 'a', host: 'a' })),
      id: 'x',
      hasSecret: true,
    };
    expect(fromConnection(saved).secrets).toEqual({
      password: '',
      passphrase: '',
      secretAccessKey: '',
      sessionToken: '',
      clear: false,
    });
  });
});

describe('toSecrets', () => {
  it('sends only the secret of the chosen sign-in', () => {
    let draft = withConnection(newDraft('sftp'), { authentication: 'keyFile' });
    draft = withSecret(withSecret(draft, 'password', 'left over'), 'passphrase', 'phrase');
    expect(toSecrets(draft)).toEqual({
      password: '',
      passphrase: 'phrase',
      secretAccessKey: '',
      sessionToken: '',
      clear: false,
    });
  });

  it('sends the secret key and the session token of an access key', () => {
    let draft = withSecret(
      withSecret(newDraft('s3'), 'secretAccessKey', 'secret'),
      'sessionToken',
      'token',
    );
    draft = withSecret(draft, 'password', 'ignored');
    expect(toSecrets(draft)).toMatchObject({
      secretAccessKey: 'secret',
      sessionToken: 'token',
      password: '',
    });
  });

  it('sends nothing for the agent, anonymous FTP or a profile, so stored secrets stay', () => {
    expect(toSecrets(withSecret(newDraft('sftp'), 'password', 'x')).password).toBe('');
    expect(
      toSecrets(
        withConnection(withSecret(newDraft('ftp'), 'password', 'x'), {
          authentication: 'anonymous',
        }),
      ).password,
    ).toBe('');
  });

  it('sends an empty password, which keeps the stored one', () => {
    expect(
      toSecrets(withConnection(newDraft('sftp'), { authentication: 'password' })).password,
    ).toBe('');
  });
});

describe('fromQuickSession', () => {
  it('keeps the access key ID of an S3 address', () => {
    const draft = fromQuickSession({
      name: 'data',
      protocol: 's3',
      address: 's3://AKIAEXAMPLE@data',
      remotePath: '/reports',
      insecure: false,
    });
    expect(draft.s3).toMatchObject({ bucket: 'data', accessKeyId: 'AKIAEXAMPLE' });
    expect(draft.connection.authentication).toBe('accessKey');
  });

  it('reads the account, bucket and access key of an R2 address', () => {
    const draft = fromQuickSession({
      name: 'photos',
      protocol: 's3',
      address: 'r2://r2key@abc123/photos',
      remotePath: '/2026',
      insecure: false,
    });
    expect(draft.s3).toMatchObject({
      provider: 'r2',
      region: 'auto',
      accountId: 'abc123',
      endpoint: '',
      bucket: 'photos',
      accessKeyId: 'r2key',
    });
    expect(draft.connection).toMatchObject({ name: 'photos', remoteStartPath: '/2026' });
    expect(validate(draft, [], PROVIDERS)).toEqual({});
  });

  it('types the endpoint of an R2 account in a jurisdiction', () => {
    const draft = fromQuickSession({
      name: 'R2 buckets of abc123.eu',
      protocol: 's3',
      address: 'r2://abc123.eu',
      remotePath: '',
      insecure: false,
    });
    expect(draft.s3).toMatchObject({
      provider: 'r2',
      accountId: 'abc123',
      endpoint: 'https://abc123.eu.r2.cloudflarestorage.com',
      bucket: '',
    });
  });

  it('reads user, host and port of an SFTP address', () => {
    const draft = fromQuickSession({
      name: 'deploy@prod',
      protocol: 'sftp',
      address: 'sftp://deploy@prod.example.com:2222',
      remotePath: '/var/www',
      insecure: false,
    });
    expect(draft.connection).toMatchObject({
      protocol: 'sftp',
      name: 'deploy@prod',
      host: 'prod.example.com',
      user: 'deploy',
      port: 2222,
      remoteStartPath: '/var/www',
    });
    expect(draft.nameTouched).toBe(true);
  });

  it('keeps plain FTP plain and anonymous FTP anonymous', () => {
    const draft = fromQuickSession({
      name: 'mirror',
      protocol: 'ftp',
      address: 'ftp://mirror.example.com',
      remotePath: '/pub',
      insecure: true,
    });
    expect(draft.ftp.encryption).toBe('none');
    expect(draft.connection.authentication).toBe('anonymous');
  });

  it('reads implicit TLS from port 990', () => {
    const draft = fromQuickSession({
      name: 'f',
      protocol: 'ftp',
      address: 'ftps://me@files.example.com:990',
      remotePath: '',
      insecure: false,
    });
    expect(draft.ftp.encryption).toBe('implicit');
    expect(draft.connection.authentication).toBe('password');
  });

  it('reads the bucket of an S3 address', () => {
    const draft = fromQuickSession({
      name: 'data',
      protocol: 's3',
      address: 's3://data-exports',
      remotePath: '/2026',
      insecure: false,
    });
    expect(draft.s3.bucket).toBe('data-exports');
    expect(draft.connection.remoteStartPath).toBe('/2026');
  });

  it('reads an IPv6 host', () => {
    const draft = fromQuickSession({
      name: 'v6',
      protocol: 'sftp',
      address: 'sftp://root@[::1]:22',
      remotePath: '',
      insecure: false,
    });
    expect(draft.connection.host).toBe('::1');
  });
});

describe('advancedSummary', () => {
  it('names what Advanced holds for each protocol', () => {
    expect(advancedSummary('sftp')).toContain('jump host');
    expect(advancedSummary('ftp')).toContain('encoding');
    expect(advancedSummary('s3')).toContain('storage class');
  });
});

describe('r2FromURL', () => {
  it('reads the S3 API URL of a bucket', () => {
    expect(r2FromURL(' https://abc123.r2.cloudflarestorage.com/photos ')).toMatchObject({
      provider: 'r2',
      accountId: 'abc123',
      endpoint: '',
      bucket: 'photos',
    });
  });

  it('reads a jurisdiction and a bucket in the host', () => {
    expect(r2FromURL('https://photos.abc123.eu.r2.cloudflarestorage.com')).toMatchObject({
      accountId: 'abc123',
      endpoint: 'https://abc123.eu.r2.cloudflarestorage.com',
      bucket: 'photos',
    });
  });

  it.each(['abc123', 'https://s3.amazonaws.com/photos', ''])('leaves %s alone', (text) => {
    expect(r2FromURL(text)).toBeUndefined();
  });
});
