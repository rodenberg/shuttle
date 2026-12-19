import { describe, expect, it } from 'vitest';
import {
  baseName,
  joinPath,
  parentPath,
  pathParts,
  resolveTypedPath,
  separatorOf,
} from './pane-paths';

describe('pathParts', () => {
  it('splits a remote path into a root and its folders', () => {
    expect(pathParts('/var/www/acme')).toEqual([
      { label: '/', path: '/' },
      { label: 'var', path: '/var' },
      { label: 'www', path: '/var/www' },
      { label: 'acme', path: '/var/www/acme' },
    ]);
    expect(pathParts('/')).toEqual([{ label: '/', path: '/' }]);
  });

  it('shows the home folder as ~', () => {
    expect(pathParts('/Users/you/Sites/dist', '/Users/you')).toEqual([
      { label: '~', path: '/Users/you' },
      { label: 'Sites', path: '/Users/you/Sites' },
      { label: 'dist', path: '/Users/you/Sites/dist' },
    ]);
    expect(pathParts('/Users/you', '/Users/you')).toEqual([{ label: '~', path: '/Users/you' }]);
  });

  it('does not take a folder with the home as prefix for the home', () => {
    expect(pathParts('/Users/younger', '/Users/you')[0]).toEqual({ label: '/', path: '/' });
  });

  it('splits a Windows path with its drive', () => {
    expect(pathParts('C:\\Users\\you')).toEqual([
      { label: 'C:', path: 'C:\\' },
      { label: 'Users', path: 'C:\\Users' },
      { label: 'you', path: 'C:\\Users\\you' },
    ]);
  });
});

describe('joinPath, parentPath and baseName', () => {
  it('join with the separator of the folder', () => {
    expect(separatorOf('C:\\Users')).toBe('\\');
    expect(joinPath('/var/www', 'index.html')).toBe('/var/www/index.html');
    expect(joinPath('/', 'etc')).toBe('/etc');
    expect(joinPath('C:\\Users', 'you')).toBe('C:\\Users\\you');
  });

  it('the parent of the root is the root', () => {
    expect(parentPath('/var/www')).toBe('/var');
    expect(parentPath('/var')).toBe('/');
    expect(parentPath('/')).toBe('/');
    expect(parentPath('/var/www/')).toBe('/var');
    expect(parentPath('C:\\Users\\you')).toBe('C:\\Users');
    expect(parentPath('C:\\Users')).toBe('C:\\');
  });

  it('takes the last element', () => {
    expect(baseName('/var/www/index.html')).toBe('index.html');
    expect(baseName('/warehouse/exports/')).toBe('exports');
    expect(baseName('C:\\Users\\you')).toBe('you');
  });
});

describe('resolveTypedPath', () => {
  it('resolves ~, absolute and relative typed paths', () => {
    expect(resolveTypedPath('~/Sites', '/tmp', '/Users/you')).toBe('/Users/you/Sites');
    expect(resolveTypedPath('~', '/tmp', '/Users/you')).toBe('/Users/you');
    expect(resolveTypedPath('/etc/', '/tmp', '')).toBe('/etc');
    expect(resolveTypedPath('logs/', '/var', '')).toBe('/var/logs');
    expect(resolveTypedPath('D:\\Data', 'C:\\', '')).toBe('D:\\Data');
  });

  it('keeps the current folder for an empty text', () => {
    expect(resolveTypedPath('  ', '/var', '')).toBe('/var');
  });
});
