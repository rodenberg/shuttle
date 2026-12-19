import type { Transfer } from '@backend/domain';
import { describe, expect, it } from 'vitest';
import {
  baseName,
  destinationLabel,
  durationSeconds,
  failureExplanation,
  failureReport,
  folderOf,
  keptExplanation,
  progressText,
  shortenHome,
  transferName,
} from './transfer-labels';

const transfer = (partial: Partial<Transfer>): Transfer =>
  ({
    id: 't',
    batchId: 'b',
    connectionId: 'c',
    sessionId: 's',
    connectionName: 'prod-web-01',
    direction: 'upload',
    localPath: '/Users/ron/Sites/acme/dist/app.js',
    remotePath: '/var/www/acme/current/app.js',
    sizeBytes: 92_400_000,
    transferredBytes: 31_000_000,
    status: 'failed',
    attempts: 3,
    verification: '',
    failureKind: '',
    failureMessage: '',
    failureDetail: '',
    canResume: false,
    position: 1,
    queuedAt: '',
    startedAt: '',
    finishedAt: '',
    ...partial,
  }) as Transfer;

describe('paths', () => {
  it('reads the name and folder with either separator', () => {
    expect(baseName('/var/www/app.js')).toBe('app.js');
    expect(baseName('C:\\Users\\ron\\file.txt')).toBe('file.txt');
    expect(baseName('/var/www/')).toBe('www');
    expect(folderOf('/var/www/app.js')).toBe('/var/www');
    expect(folderOf('/app.js')).toBe('/');
    expect(folderOf('app.js')).toBe('');
  });

  it('shortens the home folder to ~ only at a folder boundary', () => {
    expect(shortenHome('/Users/ron/Downloads', '/Users/ron')).toBe('~/Downloads');
    expect(shortenHome('/Users/ron', '/Users/ron')).toBe('~');
    expect(shortenHome('/Users/ronald/Downloads', '/Users/ron')).toBe('/Users/ronald/Downloads');
    expect(shortenHome('/tmp/x', '')).toBe('/tmp/x');
  });
});

describe('destinationLabel', () => {
  it('writes an upload as connection:remote folder', () => {
    expect(destinationLabel(transfer({}), '/Users/ron')).toBe('prod-web-01:/var/www/acme/current');
  });

  it('writes a download as connection → local folder with ~', () => {
    const download = transfer({
      direction: 'download',
      connectionName: 'data-exports',
      localPath: '/Users/ron/Downloads/exports/2026-12-17.parquet',
      remotePath: '/warehouse/2026-12-17.parquet',
    });

    expect(destinationLabel(download, '/Users/ron')).toBe('data-exports → ~/Downloads/exports');
    expect(transferName(download)).toBe('2026-12-17.parquet');
  });

  it('writes a copy like an upload', () => {
    expect(destinationLabel(transfer({ direction: 'copy' }), '')).toBe(
      'prod-web-01:/var/www/acme/current',
    );
  });
});

describe('failureExplanation', () => {
  it('says how far a dropped connection got and how often it was tried', () => {
    expect(failureExplanation(transfer({ failureKind: 'connectionLost' }))).toBe(
      'The connection dropped after 31.0 MB of 92.4 MB. It was tried 3 times.',
    );
    expect(failureExplanation(transfer({ failureKind: 'connectionLost', attempts: 1 }))).toContain(
      'tried once',
    );
  });

  it.each([
    ['permissionDenied', 'refused the operation'],
    ['noSpace', 'full'],
    ['verificationFailed', 'differs'],
    ['expiredCredentials', 'aws sso login'],
    ['tooManyConnections', 'one at a time'],
    ['notFound', 'gone'],
  ])('explains %s in plain words', (kind, expected) => {
    expect(failureExplanation(transfer({ failureKind: kind }))).toContain(expected);
  });

  it('falls back to the message of the backend for an unknown kind', () => {
    expect(
      failureExplanation(transfer({ failureKind: 'strange', failureMessage: 'Odd answer' })),
    ).toBe('Odd answer');
    expect(failureExplanation(transfer({ failureKind: 'strange' }))).toBe('The transfer failed.');
  });

  it('uses binary units when asked', () => {
    expect(
      failureExplanation(
        transfer({ failureKind: 'connectionLost', transferredBytes: 1024, sizeBytes: 2048 }),
        'binary',
      ),
    ).toContain('1.0 KiB of 2.0 KiB');
  });
});

describe('keptExplanation', () => {
  it('says what was kept only when the transfer can resume', () => {
    expect(keptExplanation(transfer({ canResume: true }))).toContain(
      '31.0 MB already moved are kept',
    );
    expect(keptExplanation(transfer({ canResume: false }))).toBe('');
    expect(keptExplanation(transfer({ canResume: true, transferredBytes: 0 }))).toBe('');
  });
});

describe('failureReport', () => {
  it('holds the paths, the failure and the protocol lines', () => {
    const report = failureReport(
      transfer({
        failureKind: 'connectionLost',
        failureMessage: 'dropped',
        failureDetail: '00:58:14 STOR app.js',
      }),
    );

    expect(report).toContain('From: /Users/ron/Sites/acme/dist/app.js');
    expect(report).toContain('To: /var/www/acme/current/app.js');
    expect(report).toContain('Failure: connectionLost dropped');
    expect(report.endsWith('00:58:14 STOR app.js')).toBe(true);
  });
});

describe('durationSeconds', () => {
  it('measures between two times', () => {
    expect(durationSeconds('2026-12-18T10:00:00Z', '2026-12-18T10:01:30Z')).toBe(90);
  });

  it('is undefined for an unset Go time', () => {
    expect(durationSeconds('0001-01-01T00:00:00Z', '2026-12-18T10:01:30Z')).toBeUndefined();
    expect(durationSeconds('', '')).toBeUndefined();
  });
});

describe('progressText', () => {
  it('drops the unit of the done part when it is the unit of the total', () => {
    expect(progressText(12_400_000, 48_000_000)).toBe('12.4 / 48.0 MB');
  });

  it('keeps both units when they differ', () => {
    expect(progressText(500_000, 48_000_000)).toBe('500 KB / 48.0 MB');
  });
});
