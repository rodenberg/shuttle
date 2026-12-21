import { addressBadge, connectionBadge } from './protocol-badge';

describe('protocol badges', () => {
  it('labels a saved connection on Cloudflare R2 as R2', () => {
    expect(connectionBadge({ protocol: 's3', s3: { provider: 'r2' } })).toBe('r2');
    expect(connectionBadge({ protocol: 's3', s3: { provider: 'aws' } })).toBe('s3');
    expect(connectionBadge({ protocol: 'sftp' })).toBe('sftp');
  });

  it('labels a session or history entry on an r2:// address as R2', () => {
    expect(addressBadge('s3', 'r2://key@abc123/photos')).toBe('r2');
    expect(addressBadge('s3', 's3://data')).toBe('s3');
    expect(addressBadge('ftp', 'ftp://host')).toBe('ftp');
  });
});
