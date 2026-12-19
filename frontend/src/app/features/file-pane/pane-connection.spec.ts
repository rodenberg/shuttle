import { SessionState } from '@backend/domain';
import { describe, expect, it } from 'vitest';
import { notConnectedText, remotePaneAction } from './pane-connection';

describe('remotePaneAction', () => {
  it('offers Connect for a quick tab and Reconnect for a saved one', () => {
    expect(remotePaneAction({ quick: true, state: SessionState.SessionDisconnected }, false)).toBe(
      'connect',
    );
    expect(remotePaneAction({ quick: true, state: SessionState.SessionFailed }, false)).toBe(
      'connect',
    );
    expect(remotePaneAction({ quick: false, state: SessionState.SessionDisconnected }, false)).toBe(
      'reconnect',
    );
    expect(remotePaneAction({ quick: false, state: SessionState.SessionFailed }, true)).toBe(
      'reconnect',
    );
  });

  it('offers Retry when a connected listing failed, and nothing while connecting', () => {
    expect(remotePaneAction({ quick: true, state: SessionState.SessionConnected }, true)).toBe(
      'retry',
    );
    expect(remotePaneAction({ quick: false, state: SessionState.SessionConnected }, false)).toBe(
      '',
    );
    expect(remotePaneAction({ quick: false, state: SessionState.SessionConnecting }, true)).toBe(
      '',
    );
  });
});

describe('notConnectedText', () => {
  it('names the connection and its address', () => {
    expect(notConnectedText({ name: 'data', address: 's3://AKIAEXAMPLE@data' })).toBe(
      'Not connected to data (s3://AKIAEXAMPLE@data).',
    );
    expect(notConnectedText({ name: 'All buckets', address: 's3://' })).toBe(
      'Not connected to All buckets.',
    );
    expect(notConnectedText({ name: 'prod', address: 'prod' })).toBe('Not connected to prod.');
  });
});
