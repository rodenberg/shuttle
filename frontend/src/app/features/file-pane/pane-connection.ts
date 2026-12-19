import type { Session } from '@backend/domain';

/**
 * The button of a remote pane that shows no files: Connect opens the
 * connection editor for a quick tab, which has nothing saved to reconnect
 * with; Reconnect dials a saved connection again; Retry lists again.
 */
export type RemotePaneAction = 'connect' | 'reconnect' | 'retry' | '';

export function remotePaneAction(
  session: Pick<Session, 'quick' | 'state'>,
  listingFailed: boolean,
): RemotePaneAction {
  const down = session.state === 'disconnected' || session.state === 'failed';
  if (down) {
    return session.quick ? 'connect' : 'reconnect';
  }
  return listingFailed && session.state === 'connected' ? 'retry' : '';
}

/** Says which connection a disconnected tab is for. */
export function notConnectedText(session: Pick<Session, 'name' | 'address'>): string {
  const address = /^[a-z0-9]+:\/\/$/i.test(session.address) ? '' : session.address;
  const target =
    address && address !== session.name ? `${session.name} (${address})` : session.name;
  return `Not connected to ${target}.`;
}
