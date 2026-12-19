import { TestBed } from '@angular/core/testing';
import {
  ConnectionsStore,
  connectionDetail,
  isPlainFTP,
} from '@core/connections/connections-store';
import { FIXTURE_CONNECTIONS } from '@core/runtime/fixtures';

function fixture(identifier: string) {
  return FIXTURE_CONNECTIONS.find((connection) => connection.id === identifier)!;
}

describe('ConnectionsStore.groups', () => {
  let store: ConnectionsStore;

  beforeEach(async () => {
    store = TestBed.inject(ConnectionsStore);
    await store.refresh();
  });

  it('groups the connections by folder, in folder order', () => {
    const groups = store.groups();
    expect(groups.map((group) => group.folder?.name)).toEqual(['Work', 'Clients']);
    expect(groups[0].connections.map((connection) => connection.name)).toEqual([
      'prod-web-01',
      'staging-web',
      'data-exports',
    ]);
    expect(groups[1].connections.map((connection) => connection.name)).toEqual([
      'acme-dropbox',
      'legacy-vendor',
    ]);
  });

  it('puts connections without a folder last', () => {
    store.connections.update((connections) => [
      ...connections,
      { ...fixture('prod'), id: 'loose', name: 'loose', folderId: '' },
    ]);
    const groups = store.groups();
    expect(groups.at(-1)?.folder).toBeUndefined();
    expect(groups.at(-1)?.connections.map((connection) => connection.id)).toEqual(['loose']);
  });

  it('keeps empty folders without a filter', () => {
    store.folders.update((folders) => [
      ...folders,
      { id: 'empty', name: 'Personal', position: 2, collapsed: false, createdAt: '' },
    ]);
    expect(store.groups().find((group) => group.folder?.id === 'empty')?.connections).toEqual([]);
  });

  it('filters by name, host, user and folder name, case ignored', () => {
    store.filter.set('STAGING');
    expect(
      store.groups().flatMap((group) => group.connections.map((connection) => connection.id)),
    ).toEqual(['staging']);
    store.filter.set('vendor.example');
    expect(
      store.groups().flatMap((group) => group.connections.map((connection) => connection.id)),
    ).toEqual(['legacy']);
    store.filter.set('clients');
    expect(
      store.groups().flatMap((group) => group.connections.map((connection) => connection.id)),
    ).toEqual(['dropbox', 'legacy']);
  });

  it('hides the folders without a match while filtering', () => {
    store.filter.set('acme');
    expect(store.groups().map((group) => group.folder?.name)).toEqual(['Clients']);
  });

  it('lists the starred connections by name', async () => {
    expect(store.starred().map((connection) => connection.id)).toEqual(['prod']);
    await store.setStarred('dropbox', true);
    expect(store.starred().map((connection) => connection.id)).toEqual(['dropbox', 'prod']);
    await store.setStarred('prod', false);
    expect(store.starred().map((connection) => connection.id)).toEqual(['dropbox']);
  });

  it('finds a connection by identifier', () => {
    expect(store.byId('exports')?.name).toBe('data-exports');
    expect(store.byId('missing')).toBeUndefined();
  });
});

describe('connectionDetail', () => {
  it('shows user and host, and the FTP port', () => {
    expect(connectionDetail(fixture('prod'))).toBe('deploy@10.20.4.17');
    expect(connectionDetail(fixture('dropbox'))).toBe('acme@ftp.acme.example:21');
    expect(connectionDetail({ ...fixture('prod'), port: 2222 })).toBe('deploy@10.20.4.17:2222');
  });

  it('shows region and profile, or region and bucket, for S3', () => {
    expect(connectionDetail(fixture('exports'))).toBe('us-east-1 · profile prod');
    const withKey = { ...fixture('exports'), s3: { ...fixture('exports').s3!, profile: '' } };
    expect(connectionDetail(withKey)).toBe('us-east-1 · data-exports');
  });
});

describe('isPlainFTP', () => {
  it('marks only FTP without encryption', () => {
    expect(isPlainFTP(fixture('legacy'))).toBe(true);
    expect(isPlainFTP(fixture('dropbox'))).toBe(false);
    expect(isPlainFTP(fixture('prod'))).toBe(false);
  });
});
