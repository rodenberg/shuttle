import type { Session } from '@backend/domain';
import { describe, expect, it } from 'vitest';
import { FIXTURE_SESSION } from '@core/runtime/fixtures';
import { bucketAndKey, remoteAddress } from './pane-addresses';
import { describeCount } from './pane-file-actions';
import { hasBit, modeFromOctal, modeFromText, octalOf, withBit } from './permissions';

const session = (protocol: string, address: string): Session =>
  ({ ...FIXTURE_SESSION, protocol, address }) as Session;

describe('S3 addresses with an access key ID', () => {
  it('leaves the access key ID out of the bucket', () => {
    const keyed = session('s3', 's3://AKIAEXAMPLE@data');
    expect(bucketAndKey(keyed, '/reports/a.csv')).toEqual({ bucket: 'data', key: 'reports/a.csv' });
    expect(remoteAddress(keyed, '/reports/a.csv')).toBe('s3://data/reports/a.csv');
    expect(bucketAndKey(session('s3', 's3://AKIAEXAMPLE@'), '/data/a.csv')).toEqual({
      bucket: 'data',
      key: 'a.csv',
    });
  });
});

describe('remoteAddress', () => {
  it('writes sftp://user@host/path with encoded names', () => {
    expect(
      remoteAddress(session('sftp', 'sftp://deploy@10.20.4.17'), '/var/www/my file.html'),
    ).toBe('sftp://deploy@10.20.4.17/var/www/my%20file.html');
  });

  it('writes ftp addresses with the port', () => {
    expect(remoteAddress(session('ftp', 'ftps://acme@ftp.acme.example:2121'), '/in/a.csv')).toBe(
      'ftps://acme@ftp.acme.example:2121/in/a.csv',
    );
    expect(remoteAddress(session('ftp', 'ftp://ftp.example'), '/')).toBe('ftp://ftp.example/');
  });

  it('writes s3://bucket/key with and without a configured bucket', () => {
    expect(remoteAddress(session('s3', 's3://data-exports'), '/warehouse/2026/a.parquet')).toBe(
      's3://data-exports/warehouse/2026/a.parquet',
    );
    expect(remoteAddress(session('s3', 's3://'), '/data-exports/warehouse/a.parquet')).toBe(
      's3://data-exports/warehouse/a.parquet',
    );
  });
});

describe('bucketAndKey', () => {
  it('reads the bucket from the connection or from the first element of the path', () => {
    expect(bucketAndKey(session('s3', 's3://data-exports'), '/warehouse/a.csv')).toEqual({
      bucket: 'data-exports',
      key: 'warehouse/a.csv',
    });
    expect(bucketAndKey(session('s3', 's3://'), '/logs/2026/a.gz')).toEqual({
      bucket: 'logs',
      key: '2026/a.gz',
    });
    expect(bucketAndKey(session('s3', 's3://'), '/logs')).toEqual({ bucket: 'logs', key: '' });
    expect(bucketAndKey(session('s3', 's3://'), '/')).toEqual({ bucket: '', key: '' });
  });
});

describe('describeCount', () => {
  it('names files, folders and the items inside', () => {
    expect(describeCount(1, 0, 1)).toBe('1 file');
    expect(describeCount(3, 1, 214)).toBe('3 files and 1 folder (214 items)');
    expect(describeCount(0, 2, 2)).toBe('2 folders');
    expect(describeCount(0, 1, 10000)).toBe('1 folder (more than 10,000 items)');
  });
});

describe('permissions', () => {
  it('reads rwx text into a mode and writes it as octal', () => {
    expect(octalOf(modeFromText('-rwxr-xr-x'))).toBe('755');
    expect(octalOf(modeFromText('drw-r-----'))).toBe('640');
    expect(octalOf(modeFromText('rw-rw-rw-'))).toBe('666');
    expect(modeFromText('')).toBe(0);
  });

  it('reads valid octal text only', () => {
    expect(modeFromOctal('644')).toBe(0o644);
    expect(modeFromOctal(' 700 ')).toBe(0o700);
    expect(modeFromOctal('800')).toBeUndefined();
    expect(modeFromOctal('64')).toBeUndefined();
  });

  it('maps each checkbox to its bit', () => {
    const mode = 0o750;
    expect(hasBit(mode, 0, 0)).toBe(true);
    expect(hasBit(mode, 0, 2)).toBe(true);
    expect(hasBit(mode, 1, 1)).toBe(false);
    expect(hasBit(mode, 1, 2)).toBe(true);
    expect(hasBit(mode, 2, 0)).toBe(false);
    expect(octalOf(withBit(mode, 2, 0, true))).toBe('754');
    expect(octalOf(withBit(mode, 0, 2, false))).toBe('650');
  });
});
