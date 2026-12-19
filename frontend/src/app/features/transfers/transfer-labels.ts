import type { Transfer } from '@backend/domain';
import { formatSize, type SizeUnits } from '@shared/format';

/** Last element of a path, with either separator. */
export function baseName(path: string): string {
  const trimmed = path.replace(/[/\\]+$/, '');
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  return index >= 0 ? trimmed.slice(index + 1) : trimmed;
}

/** The folder holding a path, with either separator. */
export function folderOf(path: string): string {
  const trimmed = path.replace(/[/\\]+$/, '');
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  if (index < 0) {
    return '';
  }
  return index === 0 ? trimmed.slice(0, 1) : trimmed.slice(0, index);
}

/** Writes a local path with the home folder shortened to ~. */
export function shortenHome(path: string, home: string): string {
  if (home && (path === home || path.startsWith(home + '/') || path.startsWith(home + '\\'))) {
    return '~' + path.slice(home.length);
  }
  return path;
}

/** The file a transfer moves. */
export function transferName(transfer: Transfer): string {
  return baseName(transfer.direction === 'download' ? transfer.remotePath : transfer.localPath);
}

/**
 * Where a transfer goes: "prod-web-01:/var/www/acme/current" for an upload
 * or a copy, "data-exports → ~/Downloads/exports" for a download.
 */
export function destinationLabel(transfer: Transfer, home: string): string {
  if (transfer.direction === 'download') {
    return `${transfer.connectionName} → ${shortenHome(folderOf(transfer.localPath), home)}`;
  }
  return `${transfer.connectionName}:${folderOf(transfer.remotePath)}`;
}

/** Plain words for the cause of a failure, by its kind. */
export function failureExplanation(transfer: Transfer, units: SizeUnits = 'decimal'): string {
  const sent = formatSize(transfer.transferredBytes, units);
  const total = formatSize(transfer.sizeBytes, units);
  const attempts = transfer.attempts === 1 ? 'once' : `${transfer.attempts} times`;
  switch (transfer.failureKind) {
    case 'connectionLost':
      return `The connection dropped after ${sent} of ${total}. It was tried ${attempts}.`;
    case 'unreachable':
      return 'The server could not be reached: the name did not resolve, the connection was refused or it timed out.';
    case 'authenticationFailed':
      return 'The server refused the sign-in. Check the password or key of the connection.';
    case 'expiredCredentials':
      return 'The temporary credentials ran out. Sign in again (for SSO: aws sso login) and resume.';
    case 'permissionDenied':
      return 'The server refused the operation: the account may not write here. Retrying will not help until the permissions change.';
    case 'noSpace':
      return 'The disk or the quota is full. Free some space, then retry.';
    case 'notFound':
      return 'The file is gone: it was moved or deleted before the transfer could start.';
    case 'verificationFailed':
      return 'The file stored differs from the one sent. It may have changed while it was being transferred.';
    case 'tooManyConnections':
      return 'The server refused another connection. Transfers to it now run one at a time.';
    case 'certificateUntrusted':
      return 'The certificate of the server was not trusted.';
    case 'hostKeyChanged':
      return 'The host key of the server changed. Check it before connecting again.';
    case 'notSupported':
      return 'The server or the provider cannot do this operation.';
    case 'invalidInput':
      return 'The transfer cannot be done as asked.';
    case 'canceled':
      return 'The transfer was canceled.';
    default:
      return transfer.failureMessage || 'The transfer failed.';
  }
}

/** What a failed transfer left behind, when it can resume. */
export function keptExplanation(transfer: Transfer, units: SizeUnits = 'decimal'): string {
  if (!transfer.canResume || transfer.transferredBytes <= 0) {
    return '';
  }
  const kept = formatSize(transfer.transferredBytes, units);
  return `The ${kept} already moved are kept, so Resume continues from there instead of starting over.`;
}

/** The text copied by "Copy the details". */
export function failureReport(transfer: Transfer): string {
  return [
    `${transferName(transfer)} (${transfer.direction}, ${transfer.connectionName})`,
    `From: ${transfer.direction === 'download' ? transfer.remotePath : transfer.localPath}`,
    `To: ${transfer.direction === 'download' ? transfer.localPath : transfer.remotePath}`,
    `Failure: ${transfer.failureKind} ${transfer.failureMessage}`,
    `Attempts: ${transfer.attempts}`,
    transfer.failureDetail ? `\n${transfer.failureDetail}` : '',
  ]
    .join('\n')
    .trim();
}

/** Seconds between two Go times, or undefined when either is unset. */
export function durationSeconds(startedAt: string, finishedAt: string): number | undefined {
  const start = new Date(startedAt).getTime();
  const end = new Date(finishedAt).getTime();
  if (!Number.isFinite(start) || !Number.isFinite(end) || new Date(startedAt).getFullYear() <= 1) {
    return undefined;
  }
  return Math.max(0, (end - start) / 1000);
}

/** "12.4 / 48.0 MB": done and total, the unit of the total. */
export function progressText(done: number, total: number, units: SizeUnits = 'decimal'): string {
  const totalText = formatSize(total, units);
  const [, unit] = totalText.split(' ');
  const doneText = formatSize(done, units);
  const [doneValue, doneUnit] = doneText.split(' ');
  return doneUnit === unit ? `${doneValue} / ${totalText}` : `${doneText} / ${totalText}`;
}
