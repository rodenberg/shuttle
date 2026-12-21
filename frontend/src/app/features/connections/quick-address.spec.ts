import { quickPort, quickProtocolOf, quickRequestOf } from './quick-address';

describe('quickProtocolOf', () => {
  it.each([
    ['sftp://deploy@host', 'sftp'],
    ['ssh://host', 'sftp'],
    ['SCP://host', 'sftp'],
    ['ftp://ftp.example.com', 'ftp'],
    ['ftps://ftp.example.com:990', 'ftp'],
    ['ftpes://ftp.example.com', 'ftp'],
    ['s3://bucket/prefix', 's3'],
    ['  s3://bucket  ', 's3'],
    ['r2://abc123/photos', 'r2'],
    ['https://abc123.r2.cloudflarestorage.com/photos', 'r2'],
    ['abc123.eu.r2.cloudflarestorage.com', 'r2'],
  ])('reads %s as %s', (address, protocol) => {
    expect(quickProtocolOf(address)).toBe(protocol);
  });

  it.each(['deploy@host', 'host:2222', 'prod-alias', 'https://example.com', ''])(
    'leaves %s to the protocol menu',
    (address) => {
      expect(quickProtocolOf(address)).toBeUndefined();
    },
  );
});

describe('quickPort', () => {
  it('gives the default port of each protocol', () => {
    expect(quickPort('sftp')).toBe(22);
    expect(quickPort('ftp')).toBe(21);
    expect(quickPort('ftp', 'explicit')).toBe(21);
    expect(quickPort('s3')).toBe(0);
  });

  it('uses port 990 for implicit FTP', () => {
    expect(quickPort('ftp', 'implicit')).toBe(990);
  });
});

describe('quickRequestOf', () => {
  it('sends R2 as S3 with an r2:// address', () => {
    expect(quickRequestOf('r2', ' abc123/photos ')).toEqual({
      protocol: 's3',
      address: 'r2://abc123/photos',
    });
  });

  it('keeps an R2 address that names its scheme or host', () => {
    const url = 'https://abc123.r2.cloudflarestorage.com/photos';
    expect(quickRequestOf('r2', url)).toEqual({ protocol: 's3', address: url });
    expect(quickRequestOf('r2', 'abc123.r2.cloudflarestorage.com')).toEqual({
      protocol: 's3',
      address: 'abc123.r2.cloudflarestorage.com',
    });
  });

  it('leaves the other protocols alone', () => {
    expect(quickRequestOf('sftp', 'deploy@host')).toEqual({
      protocol: 'sftp',
      address: 'deploy@host',
    });
  });
});
