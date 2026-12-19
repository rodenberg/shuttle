import { TestBed } from '@angular/core/testing';
import type { Listing } from '@backend/domain';
import type { ListRequest } from '@backend/features/sessions';
import { beforeEach, describe, expect, it } from 'vitest';
import { FIXTURE_SESSION } from '@core/runtime/fixtures';
import { PaneStore } from './pane-store';
import { testEntry } from './spec-entries';

function createStore(side: 'local' | 'remote' = 'remote'): PaneStore {
  TestBed.configureTestingModule({ providers: [PaneStore] });
  const store = TestBed.inject(PaneStore);
  store.configure(FIXTURE_SESSION, side);
  return store;
}

const listing = (path: string, names: string[], nextToken = ''): Listing => ({
  path,
  entries: names.map((name) => testEntry(name, { path: `${path}/${name}` })),
  nextToken,
  freeSpace: -1,
});

describe('PaneStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.resetTestingModule();
  });

  it('lists the fixtures outside the desktop window', async () => {
    const store = createStore();
    await store.load('/var/www');
    expect(store.path()).toBe('/var/www');
    expect(store.entries().length).toBeGreaterThan(0);
    expect(store.visible().some((entry) => entry.hidden)).toBe(false);
    expect(store.visible()[0].kind).toBe('folder');
    expect(store.loaded()).toBe(true);
    expect(store.loading()).toBe(false);
  });

  it('asks the local disk as "local" and the remote side by session', async () => {
    const requests: ListRequest[] = [];
    const remote = createStore('remote');
    remote.listPage = async (request) => (requests.push(request), listing(request.path, []));
    await remote.load('/a');
    expect(requests[0].sessionId).toBe(FIXTURE_SESSION.id);
    TestBed.resetTestingModule();
    const local = createStore('local');
    local.listPage = async (request) => (requests.push(request), listing(request.path, []));
    await local.load('/b', { fresh: true });
    expect(requests[1]).toEqual({ sessionId: 'local', path: '/b', token: '', fresh: true });
  });

  it('drops the answer of a load overtaken by a newer one', async () => {
    const store = createStore();
    let releaseSlow: () => void = () => undefined;
    store.listPage = (request) =>
      request.path === '/slow'
        ? new Promise((resolve) => (releaseSlow = () => resolve(listing('/slow', ['old']))))
        : Promise.resolve(listing(request.path, ['new']));
    const slow = store.load('/slow');
    await store.load('/fast');
    releaseSlow();
    await slow;
    expect(store.path()).toBe('/fast');
    expect(store.entries().map((entry) => entry.name)).toEqual(['new']);
  });

  it('keeps the selection of entries still listed after a refresh, and clears it in another folder', async () => {
    const store = createStore();
    let names = ['a', 'b', 'c'];
    store.listPage = async (request) =>
      listing(request.path, request.path === '/x' ? names : ['other']);
    await store.load('/x');
    store.setSelection({ paths: new Set(['/x/a', '/x/b']), anchor: '/x/a', cursor: '/x/b' });
    names = ['b', 'c'];
    await store.refresh();
    expect([...store.selection().paths]).toEqual(['/x/b']);
    await store.load('/y');
    expect(store.selection().paths.size).toBe(0);
  });

  it('appends the next page and counts the requests', async () => {
    const store = createStore();
    const tokens: string[] = [];
    store.listPage = async (request) => {
      tokens.push(request.token);
      return request.token === ''
        ? listing('/big', ['a', 'b'], 'page-2')
        : listing('/big', ['c'], '');
    };
    await store.load('/big');
    expect(store.nextToken()).toBe('page-2');
    await store.loadMore();
    expect(tokens).toEqual(['', 'page-2']);
    expect(store.entries().map((entry) => entry.name)).toEqual(['a', 'b', 'c']);
    expect(store.nextToken()).toBe('');
    expect(store.requests()).toBe(2);
    await store.loadMore();
    expect(tokens.length).toBe(2);
  });

  it('reloads on listing:changed for its own session and folder only', async () => {
    const store = createStore();
    let calls = 0;
    store.listPage = async (request) => (calls++, listing(request.path, ['a']));
    await store.load('/var/www');
    store.listingChanged({ sessionId: 'another', path: '/var/www' });
    store.listingChanged({ sessionId: FIXTURE_SESSION.id, path: '/var' });
    expect(calls).toBe(1);
    store.listingChanged({ sessionId: FIXTURE_SESSION.id, path: '/var/www/' });
    await Promise.resolve();
    expect(calls).toBe(2);
  });

  it('shows the error of the first listing, and keeps a loaded listing on a quiet failure', async () => {
    const store = createStore();
    store.listPage = async () => {
      throw new Error(
        JSON.stringify({ kind: 'permissionDenied', message: 'Permission denied for /root' }),
      );
    };
    await store.load('/root');
    expect(store.error()?.kind).toBe('permissionDenied');
    expect(store.loaded()).toBe(false);

    store.listPage = async (request) => listing(request.path, ['a']);
    await store.load('/home');
    expect(store.error()).toBeUndefined();
    store.listPage = async () => {
      throw new Error('connection reset');
    };
    await store.load('/home', { quiet: true });
    expect(store.error()).toBeUndefined();
    expect(store.entries().map((entry) => entry.name)).toEqual(['a']);
  });

  it('filters by name and clears the filter in another folder', async () => {
    const store = createStore();
    store.listPage = async (request) => listing(request.path, ['index.html', 'robots.txt']);
    await store.load('/site');
    store.filter.set('robots');
    expect(store.visible().map((entry) => entry.name)).toEqual(['robots.txt']);
    await store.load('/other');
    expect(store.filter()).toBe('');
  });

  it('lists buckets at the root of an S3 connection without a bucket', () => {
    TestBed.configureTestingModule({ providers: [PaneStore] });
    const store = TestBed.inject(PaneStore);
    store.configure(
      {
        ...FIXTURE_SESSION,
        protocol: 's3' as never,
        capabilities: { ...FIXTURE_SESSION.capabilities, buckets: true },
      },
      'remote',
    );
    store.path.set('/');
    expect(store.listsBuckets()).toBe(true);
    store.path.set('/logs');
    expect(store.listsBuckets()).toBe(false);
  });
});
