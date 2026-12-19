import { describe, expect, it } from 'vitest';
import {
  conflictChoices,
  conflictSides,
  conflictTitle,
  gap,
  keepBothName,
  lastElement,
  newerChips,
  sizeAndDate,
} from './prompt-text';

describe('conflict prompt text', () => {
  it('names the sides of a conflict by direction', () => {
    expect(conflictSides('upload')).toEqual({
      source: 'Yours (local)',
      destination: 'On the server',
    });
    expect(conflictSides('download')).toEqual({
      source: 'On the server',
      destination: 'Yours (local)',
    });
    expect(conflictSides('copy').source).toBe('The copy');
  });

  it('titles the prompt with the file and where it already is', () => {
    expect(conflictTitle('/var/www/index.html', 'prod-web-01', 'upload')).toBe(
      'index.html is already on prod-web-01',
    );
    expect(conflictTitle('/Users/ron/index.html', 'prod-web-01', 'download')).toBe(
      'index.html is already on this computer',
    );
    expect(conflictTitle('/a/b.txt', '', 'upload')).toBe('b.txt already exists');
  });

  it('marks the newer side with the gap and the other as older', () => {
    const chips = newerChips('source', '2026-12-18T09:12:00Z', '2026-12-17T18:04:00Z');

    expect(chips).toEqual({ source: 'Newer by 15 h', destination: 'Older' });
    expect(newerChips('destination', '2026-12-18T09:00:00Z', '2026-12-18T09:20:00Z')).toEqual({
      source: 'Older',
      destination: 'Newer by 20 min',
    });
  });

  it('says same date when neither side is newer', () => {
    expect(newerChips('same', '2026-12-18T09:00:00Z', '2026-12-18T09:00:01Z')).toEqual({
      source: 'Same date',
      destination: 'Same date',
    });
  });

  it('counts large gaps in days', () => {
    expect(gap('2026-12-18T00:00:00Z', '2026-12-11T00:00:00Z')).toBe('7 days');
    expect(gap('not a date', '2026-12-11T00:00:00Z')).toBe('');
  });

  it('names the kept copy name (2).ext', () => {
    expect(keepBothName('/var/www/index.html')).toBe('index (2).html');
    expect(keepBothName('README')).toBe('README (2)');
    expect(keepBothName('.htaccess')).toBe('.htaccess (2)');
    expect(lastElement('/var/www/')).toBe('www');
  });

  it('lists only the conflict choices the backend offers, in its order', () => {
    const choices = conflictChoices(
      ['overwrite', 'resume', 'keepBoth', 'skip', 'cancel'],
      '/a/index.html',
      'upload',
    );

    expect(choices.map((choice) => choice.value)).toEqual([
      'overwrite',
      'resume',
      'keepBoth',
      'skip',
    ]);
    expect(choices[2].hint).toBe('Save as index (2).html');
    expect(choices[0].hint).toBe('Replace the file on the server');
    expect(conflictChoices(['skip'], 'a', 'download')[0].hint).toBe(
      'Leave the file on this computer alone',
    );
  });

  it('writes the size and date of a side', () => {
    expect(sizeAndDate('4200', '', 'decimal')).toBe('4.2 KB · --');
    expect(sizeAndDate('nonsense', '', 'decimal')).toBe('0 B · --');
  });
});
