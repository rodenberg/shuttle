import { computed, Injectable, signal } from '@angular/core';
import type { Connection, Folder, Provider } from '@backend/domain';
import { Service as ConnectionsService } from '@backend/features/connections';
import type { Profile } from '@backend/shared/awsconfiguration';
import { inDesktopHost } from '@core/runtime/desktop-host';
import { FIXTURE_CONNECTIONS, FIXTURE_FOLDERS, FIXTURE_PROVIDERS } from '@core/runtime/fixtures';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** A folder card of the sidebar with its connections. */
export interface FolderGroup {
  folder: Folder | undefined;
  connections: Connection[];
}

/** Holds the saved connections and their folders. */
@Injectable({ providedIn: 'root' })
export class ConnectionsStore {
  readonly connections = signal<Connection[]>([]);
  readonly folders = signal<Folder[]>([]);
  readonly filter = signal('');
  readonly providers = signal<Provider[]>([]);
  readonly awsProfiles = signal<Profile[]>([]);
  readonly sshHosts = signal<string[]>([]);
  readonly loaded = signal(false);

  /** The folder cards, filtered by name, host and folder; ungrouped last. */
  readonly groups = computed<FolderGroup[]>(() => {
    const filter = this.filter().trim().toLowerCase();
    const folders = this.folders();
    const matches = (connection: Connection) => {
      if (!filter) {
        return true;
      }
      const folderName = folders.find((folder) => folder.id === connection.folderId)?.name ?? '';
      return [
        connection.name,
        connection.host,
        connection.user,
        folderName,
        connection.s3?.bucket ?? '',
      ].some((text) => text.toLowerCase().includes(filter));
    };
    const visible = this.connections().filter(matches);
    const groups: FolderGroup[] = folders.map((folder) => ({
      folder,
      connections: visible.filter((connection) => connection.folderId === folder.id),
    }));
    const loose = visible.filter(
      (connection) => !folders.some((folder) => folder.id === connection.folderId),
    );
    if (loose.length > 0) {
      groups.push({ folder: undefined, connections: loose });
    }
    return filter ? groups.filter((group) => group.connections.length > 0) : groups;
  });

  /** The starred connections, by name. */
  readonly starred = computed(() =>
    this.connections()
      .filter((connection) => connection.starred)
      .sort((first, second) => first.name.localeCompare(second.name)),
  );

  constructor() {
    void this.refresh();
    onRuntimeEvent('connections:changed', () => void this.refresh());
  }

  async refresh(): Promise<void> {
    if (!inDesktopHost()) {
      this.connections.set(FIXTURE_CONNECTIONS);
      this.folders.set(FIXTURE_FOLDERS);
      this.loaded.set(true);
      return;
    }
    const [connections, folders] = await Promise.all([
      ConnectionsService.Connections(),
      ConnectionsService.Folders(),
    ]);
    this.connections.set(connections ?? []);
    this.folders.set(folders ?? []);
    this.loaded.set(true);
  }

  /** Loads the provider presets, AWS profiles and ssh hosts for the editor. */
  async loadEditorData(): Promise<void> {
    if (!inDesktopHost()) {
      this.providers.set(FIXTURE_PROVIDERS);
      return;
    }
    const [providers, profiles, hosts] = await Promise.all([
      ConnectionsService.Providers(),
      ConnectionsService.AWSProfiles(),
      ConnectionsService.SSHHosts(),
    ]);
    this.providers.set(providers ?? []);
    this.awsProfiles.set(profiles ?? []);
    this.sshHosts.set(hosts ?? []);
  }

  byId(identifier: string): Connection | undefined {
    return this.connections().find((connection) => connection.id === identifier);
  }

  async setCollapsed(folder: Folder, collapsed: boolean): Promise<void> {
    this.folders.update((folders) =>
      folders.map((candidate) =>
        candidate.id === folder.id ? { ...candidate, collapsed } : candidate,
      ),
    );
    if (inDesktopHost()) {
      await ConnectionsService.SetFolderCollapsed(folder.id, collapsed);
    }
  }

  /** Shows the star at once; a failure puts back what is stored. */
  async setStarred(connectionId: string, starred: boolean): Promise<void> {
    this.connections.update((connections) =>
      connections.map((candidate) =>
        candidate.id === connectionId ? { ...candidate, starred } : candidate,
      ),
    );
    if (!inDesktopHost()) {
      return;
    }
    try {
      await ConnectionsService.SetStarred(connectionId, starred);
    } catch (error) {
      await this.refresh();
      throw error;
    }
  }

  async move(connectionId: string, folderId: string, position: number): Promise<void> {
    if (inDesktopHost()) {
      await ConnectionsService.MoveConnection(connectionId, folderId, position);
    }
  }
}

/** The second line of a connection row: user and host, or region and profile. */
export function connectionDetail(connection: Connection): string {
  if (connection.protocol === 's3') {
    const parts = [connection.s3?.region || 'auto'];
    if (connection.s3?.profile) {
      parts.push(`profile ${connection.s3.profile}`);
    } else if (connection.s3?.bucket) {
      parts.push(connection.s3.bucket);
    }
    return parts.join(' · ');
  }
  const user = connection.user ? `${connection.user}@` : '';
  const port = connection.port ? `:${connection.port}` : connection.protocol === 'ftp' ? ':21' : '';
  return `${user}${connection.host}${port}`;
}

/** True for an FTP connection without encryption. */
export function isPlainFTP(connection: Connection): boolean {
  return connection.protocol === 'ftp' && connection.ftp?.encryption === 'none';
}
