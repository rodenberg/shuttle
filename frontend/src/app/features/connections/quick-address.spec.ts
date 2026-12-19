import { quickPort, quickProtocolOf } from './quick-address';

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
