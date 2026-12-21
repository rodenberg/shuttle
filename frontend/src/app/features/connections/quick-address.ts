/** The protocols of the quick connect bar. R2 is S3 on Cloudflare R2. */
export type QuickProtocol = 'sftp' | 'ftp' | 's3' | 'r2';

const SCHEMES: Record<string, QuickProtocol> = {
  sftp: 'sftp',
  ssh: 'sftp',
  scp: 'sftp',
  ftp: 'ftp',
  ftps: 'ftp',
  ftpes: 'ftp',
  s3: 's3',
  r2: 'r2',
};

const PORTS: Record<QuickProtocol, number> = { sftp: 22, ftp: 21, s3: 0, r2: 0 };
const IMPLICIT_FTP_PORT = 990;

/** The host of every Cloudflare R2 endpoint ends with this. */
const R2_HOST = /^(?:https?:\/\/)?(?:[^@/]*@)?[^/]*\.r2\.cloudflarestorage\.com(?:[:/]|$)/i;

/** The protocol a typed address names by its scheme, before the backend parses it. */
export function quickProtocolOf(address: string): QuickProtocol | undefined {
  const text = address.trim();
  if (R2_HOST.test(text)) {
    return 'r2';
  }
  const match = /^([a-z0-9]+):\/\//i.exec(text);
  return match ? SCHEMES[match[1].toLowerCase()] : undefined;
}

/** Whether a protocol of the bar signs in with an access key, as S3 does. */
export function usesAccessKey(protocol: QuickProtocol): boolean {
  return protocol === 's3' || protocol === 'r2';
}

/**
 * The address and protocol the backend gets. The backend knows R2 as S3 with
 * an r2:// address, so bare text typed with R2 chosen gets that scheme.
 */
export function quickRequestOf(
  protocol: QuickProtocol,
  address: string,
): { protocol: 'sftp' | 'ftp' | 's3'; address: string } {
  const text = address.trim();
  if (protocol !== 'r2') {
    return { protocol, address: text };
  }
  const named = /^[a-z0-9]+:\/\//i.test(text) || R2_HOST.test(text);
  return { protocol: 's3', address: named ? text : `r2://${text}` };
}

/** The default port of a protocol and FTP encryption. */
export function quickPort(protocol: QuickProtocol, encryption = ''): number {
  if (protocol === 'ftp' && encryption === 'implicit') {
    return IMPLICIT_FTP_PORT;
  }
  return PORTS[protocol];
}
