import type { Session } from '@backend/domain';

/** The label of a protocol, FTPS when encrypted. */
export function protocolLabel(session: Pick<Session, 'protocol' | 'insecure'>): string {
  if (session.protocol === 'ftp') {
    return session.insecure ? 'FTP' : 'FTPS';
  }
  return session.protocol.toUpperCase();
}

/** True while a session can be disconnected. */
export function isLive(session: Session): boolean {
  return (
    session.state === 'connected' ||
    session.state === 'connecting' ||
    session.state === 'reconnecting'
  );
}
