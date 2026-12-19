import type { Connection } from '@backend/domain';
import { FIXTURE_CONNECTIONS } from '@core/runtime/fixtures';
import { addressOf } from './connection-actions';

function fixture(identifier: string): Connection {
  return FIXTURE_CONNECTIONS.find((connection) => connection.id === identifier)!;
}

describe('addressOf', () => {
  it('writes an SFTP address with its user', () => {
    expect(addressOf(fixture('prod'))).toBe('sftp://deploy@10.20.4.17');
  });

  it('writes ftps for encrypted FTP and ftp for plain FTP', () => {
    expect(addressOf(fixture('dropbox'))).toBe('ftps://acme@ftp.acme.example');
    expect(addressOf(fixture('legacy'))).toBe('ftp://vendor@files.vendor.example');
  });

  it('writes the bucket of S3', () => {
    expect(addressOf(fixture('exports'))).toBe('s3://data-exports');
  });

  it('adds a typed port', () => {
    expect(addressOf({ ...fixture('staging'), port: 2222 })).toBe(
      'sftp://deploy@staging.internal:2222',
    );
  });
});
