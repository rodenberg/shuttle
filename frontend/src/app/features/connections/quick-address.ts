/** The protocols of the quick connect bar. */
export type QuickProtocol = 'sftp' | 'ftp' | 's3';

const SCHEMES: Record<string, QuickProtocol> = {
  sftp: 'sftp',
  ssh: 'sftp',
  scp: 'sftp',
  ftp: 'ftp',
  ftps: 'ftp',
  ftpes: 'ftp',
  s3: 's3',
};

const PORTS: Record<QuickProtocol, number> = { sftp: 22, ftp: 21, s3: 0 };
const IMPLICIT_FTP_PORT = 990;

/** The protocol a typed address names by its scheme, before the backend parses it. */
export function quickProtocolOf(address: string): QuickProtocol | undefined {
  const match = /^([a-z0-9]+):\/\//i.exec(address.trim());
  return match ? SCHEMES[match[1].toLowerCase()] : undefined;
}

/** The default port of a protocol and FTP encryption. */
export function quickPort(protocol: QuickProtocol, encryption = ''): number {
  if (protocol === 'ftp' && encryption === 'implicit') {
    return IMPLICIT_FTP_PORT;
  }
  return PORTS[protocol];
}
