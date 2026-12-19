/** Which side of a session a pane shows. */
export type PaneSide = 'local' | 'remote';

/** The session identifier of the local disk in the backend. */
export const LOCAL_SESSION = 'local';

/** One clickable part of a breadcrumb path. */
export interface PathPart {
  label: string;
  path: string;
}

/** The separator a path uses: a backslash for Windows paths, else a slash. */
export function separatorOf(path: string): string {
  return path.includes('\\') && !path.includes('/') ? '\\' : '/';
}

/** Joins a folder and a name with the separator of the folder. */
export function joinPath(folder: string, name: string): string {
  const separator = separatorOf(folder);
  return folder.endsWith(separator) ? `${folder}${name}` : `${folder}${separator}${name}`;
}

/** The folder holding a path; the root stays the root. */
export function parentPath(path: string): string {
  const separator = separatorOf(path);
  const trimmed = path.length > 1 ? path.replace(/[\\/]+$/, '') : path;
  const index = trimmed.lastIndexOf(separator);
  if (index <= 0) {
    return separator === '\\' && /^[A-Za-z]:/.test(trimmed) ? `${trimmed.slice(0, 2)}\\` : '/';
  }
  const parent = trimmed.slice(0, index);
  return /^[A-Za-z]:$/.test(parent) ? `${parent}\\` : parent;
}

/** The last element of a path. */
export function baseName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, '');
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  return index < 0 ? trimmed : trimmed.slice(index + 1);
}

/**
 * Splits a path into breadcrumb parts. A home folder shows as "~" for the
 * local disk.
 */
export function pathParts(path: string, home = ''): PathPart[] {
  const separator = separatorOf(path);
  const parts: PathPart[] = [];
  let base = '';
  let rest = path;
  if (home && (path === home || path.startsWith(home + separator))) {
    parts.push({ label: '~', path: home });
    base = home;
    rest = path.slice(home.length);
  } else if (separator === '/') {
    parts.push({ label: '/', path: '/' });
  }
  for (const element of rest.split(separator).filter((value) => value !== '')) {
    if (base === '') {
      base =
        separator === '/' ? `/${element}` : /^[A-Za-z]:$/.test(element) ? `${element}\\` : element;
    } else {
      base = `${base.replace(/[\\/]$/, '')}${separator}${element}`;
    }
    parts.push({ label: element, path: base });
  }
  return parts;
}

/** Turns a typed path into an absolute one, relative to the current folder. */
export function resolveTypedPath(typed: string, current: string, home: string): string {
  const value = typed.trim();
  if (value === '') {
    return current;
  }
  if (value === '~' || value.startsWith('~/')) {
    return home ? `${home}${value.slice(1)}` : value;
  }
  if (value.startsWith('/') || /^[A-Za-z]:[\\/]/.test(value)) {
    return value.length > 1 ? value.replace(/[\\/]+$/, '') : value;
  }
  return joinPath(current, value.replace(/[\\/]+$/, ''));
}
