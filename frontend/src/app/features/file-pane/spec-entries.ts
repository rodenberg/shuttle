import type { Entry } from '@backend/domain';

/** Builds an entry for the specs, with only what a test cares about. */
export function testEntry(name: string, partial: Partial<Entry> = {}): Entry {
  return {
    name,
    path: `/folder/${name}`,
    kind: 'file',
    size: 0,
    modifiedAt: '2026-12-01T10:00:00Z',
    permissions: '',
    owner: '',
    group: '',
    linkTarget: '',
    linkToFolder: false,
    storageClass: '',
    etag: '',
    hidden: name.startsWith('.'),
    region: '',
    ...partial,
  };
}
