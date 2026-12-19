import type { Entry } from '@backend/domain';
import type { IconName } from '@shared/icon';

const ARCHIVE_EXTENSIONS = new Set(['zip', 'gz', 'tgz', 'bz2', 'xz', 'zst', '7z', 'rar', 'tar']);
const IMAGE_EXTENSIONS = new Set([
  'png',
  'jpg',
  'jpeg',
  'gif',
  'webp',
  'svg',
  'ico',
  'bmp',
  'tif',
  'tiff',
  'heic',
]);
const CODE_EXTENSIONS = new Set([
  'js',
  'mjs',
  'ts',
  'css',
  'scss',
  'html',
  'htm',
  'json',
  'map',
  'go',
  'py',
  'rb',
  'php',
  'sh',
  'java',
  'c',
  'h',
  'rs',
  'xml',
  'yml',
  'yaml',
  'toml',
  'sql',
]);
const TEXT_EXTENSIONS = new Set(['txt', 'md', 'csv', 'log', 'ini', 'conf', 'htaccess']);
const DATA_EXTENSIONS = new Set(['parquet', 'avro', 'orc', 'db', 'sqlite', 'arrow']);

/** The icon of an entry, by kind and extension. */
export function iconOf(entry: Entry): IconName {
  if (entry.kind === 'bucket') {
    return 'database';
  }
  if (entry.kind === 'folder' || (entry.kind === 'link' && entry.linkToFolder)) {
    return 'folder';
  }
  const name = entry.name.toLowerCase();
  const extension = name.includes('.') ? name.slice(name.lastIndexOf('.') + 1) : '';
  if (ARCHIVE_EXTENSIONS.has(extension)) {
    return 'fileZip';
  }
  if (IMAGE_EXTENSIONS.has(extension)) {
    return 'fileImage';
  }
  if (CODE_EXTENSIONS.has(extension)) {
    return 'fileCode';
  }
  if (DATA_EXTENSIONS.has(extension)) {
    return 'database';
  }
  if (TEXT_EXTENSIONS.has(extension)) {
    return 'fileText';
  }
  return 'file';
}

const ARCHIVE_CLASSES = new Set(['GLACIER', 'DEEP_ARCHIVE']);

/** True for an S3 object that must be restored before a download. */
export function isArchived(entry: Entry): boolean {
  return ARCHIVE_CLASSES.has(entry.storageClass);
}

/** Readable storage class names, such as "Standard-IA". */
export function storageClassLabel(storageClass: string): string {
  const labels: Record<string, string> = {
    STANDARD: 'Standard',
    STANDARD_IA: 'Standard-IA',
    ONEZONE_IA: 'One Zone-IA',
    INTELLIGENT_TIERING: 'Intelligent-Tiering',
    GLACIER: 'Glacier Flexible',
    GLACIER_IR: 'Glacier Instant',
    DEEP_ARCHIVE: 'Glacier Deep Archive',
    REDUCED_REDUNDANCY: 'Reduced Redundancy',
  };
  return labels[storageClass] ?? storageClass;
}
