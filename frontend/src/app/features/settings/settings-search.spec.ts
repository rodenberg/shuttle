import { describe, expect, it } from 'vitest';
import { SETTINGS_INDEX } from './settings-index';
import { searchSettings } from './settings-search';
import { SETTINGS_SECTIONS } from './settings-sections';

describe('searchSettings', () => {
  it('finds nothing without a word', () => {
    expect(searchSettings('   ')).toEqual([]);
  });

  it('finds a page by its name', () => {
    const [first] = searchSettings('network');
    expect(first.section.identifier).toBe('network');
    expect(first.label).toBeUndefined();
  });

  it('finds a setting by its label, on its page', () => {
    const match = searchSettings('temporary name').find((candidate) => candidate.label);
    expect(match?.label).toBe('Upload under a temporary name');
    expect(match?.section.identifier).toBe('transfers');
  });

  it('finds a setting by its hint, after those named so', () => {
    const matches = searchSettings('keychain');
    expect(matches.map((match) => match.label ?? match.section.label)).toContain('Secrets');
    const named = searchSettings('proxy');
    expect(named[0].label).toBe('Proxy');
  });

  it('ignores case and accents', () => {
    expect(searchSettings('SÉCURITY')[0]?.section.identifier).toBe('security');
  });

  it('matches a translated text as well as the English one', () => {
    const translate = (text: string) => (text === 'Network' ? 'Réseau' : text);
    expect(searchSettings('reseau', translate)[0]?.section.identifier).toBe('network');
  });

  it('indexes sections that exist only', () => {
    const identifiers = new Set(SETTINGS_SECTIONS.map((section) => section.identifier));
    for (const section of Object.keys(SETTINGS_INDEX)) {
      expect(identifiers.has(section as never)).toBe(true);
    }
  });
});
