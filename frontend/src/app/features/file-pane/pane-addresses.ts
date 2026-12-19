import type { Session } from '@backend/domain';

/**
 * The address of a remote path to share: sftp://user@host/path,
 * ftp://host/path, or s3://bucket/key. The local disk has none.
 */
export function remoteAddress(session: Session, path: string): string {
  if (session.protocol === 's3') {
    const bucket = configuredBucket(session);
    const key = path.replace(/^\/+/, '');
    return bucket ? `s3://${bucket}/${key}` : `s3://${key}`;
  }
  const address = session.address.replace(/\/+$/, '');
  const encoded = path
    .split('/')
    .map((element) => encodeURIComponent(element))
    .join('/');
  return `${address}${encoded.startsWith('/') ? '' : '/'}${encoded}`;
}

/** The bucket an S3 session is set to, without the s3:// or an ACCESSKEYID@. */
function configuredBucket(session: Pick<Session, 'address'>): string {
  return session.address
    .replace(/^s3:\/\//, '')
    .replace(/^[^@/]*@/, '')
    .replace(/\/+$/, '');
}

/** The bucket and key of an S3 path, for a connection with or without a bucket. */
export function bucketAndKey(session: Session, path: string): { bucket: string; key: string } {
  const configured = configuredBucket(session);
  const trimmed = path.replace(/^\/+/, '');
  if (configured) {
    return { bucket: configured, key: trimmed };
  }
  const index = trimmed.indexOf('/');
  return index < 0
    ? { bucket: trimmed, key: '' }
    : { bucket: trimmed.slice(0, index), key: trimmed.slice(index + 1) };
}
