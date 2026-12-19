/** Who a permission applies to, in display order. */
export const PERMISSION_WHO = ['Owner', 'Group', 'Others'] as const;
/** What a permission allows, in display order. */
export const PERMISSION_WHAT = ['Read', 'Write', 'Execute'] as const;

const BITS_PER_WHO = 3;
const MODE_MASK = 0o777;
const OCTAL = 8;

/** Reads "-rwxr-xr--" or "drwxr-xr-x" into a mode such as 0o754. */
export function modeFromText(text: string): number {
  const bits = text.length === 10 ? text.slice(1) : text;
  if (bits.length !== 9) {
    return 0;
  }
  let mode = 0;
  for (let index = 0; index < bits.length; index++) {
    if (bits[index] !== '-' && bits[index] !== 'S' && bits[index] !== 'T') {
      mode |= 1 << (bits.length - 1 - index);
    }
  }
  return mode;
}

/** Writes a mode as three octal digits, such as "755". */
export function octalOf(mode: number): string {
  return (mode & MODE_MASK).toString(OCTAL).padStart(BITS_PER_WHO, '0');
}

/** Reads three octal digits, or undefined when they are not valid. */
export function modeFromOctal(text: string): number | undefined {
  return /^[0-7]{3}$/.test(text.trim()) ? parseInt(text.trim(), OCTAL) : undefined;
}

/** Tells whether the bit for who/what is set. */
export function hasBit(mode: number, who: number, what: number): boolean {
  return (mode & bitOf(who, what)) !== 0;
}

/** Turns the bit for who/what on or off. */
export function withBit(mode: number, who: number, what: number, on: boolean): number {
  return on ? mode | bitOf(who, what) : mode & ~bitOf(who, what);
}

function bitOf(who: number, what: number): number {
  return 1 << ((2 - who) * BITS_PER_WHO + (2 - what));
}
