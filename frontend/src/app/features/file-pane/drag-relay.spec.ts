import { afterEach, describe, expect, it } from 'vitest';
import { DragRelay } from './drag-relay';
import { ENTRIES_DRAG_TYPE, carriesEntries, readDragged, type DraggedEntries } from './pane-drag';

const dragged: DraggedEntries = {
  sessionId: 'session',
  side: 'remote',
  folder: '/data',
  targets: [{ path: '/data/a.csv', isFolder: false }],
};

/** Two drop targets side by side, recording the events they receive. */
function setup() {
  const left = document.createElement('div');
  const right = document.createElement('div');
  document.body.append(left, right);
  const received: { target: string; type: string; event: DragEvent }[] = [];
  for (const [name, element] of [
    ['left', left],
    ['right', right],
  ] as const) {
    for (const type of ['dragenter', 'dragover', 'dragleave', 'drop']) {
      element.addEventListener(type, (event) =>
        received.push({ target: name, type, event: event as DragEvent }),
      );
    }
  }
  const locate = (x: number) => (x < 100 ? left : x < 200 ? right : null);
  return { left, right, received, relay: new DragRelay(dragged, locate) };
}

afterEach(() => document.body.replaceChildren());

describe('DragRelay', () => {
  it('sends dragover with the entries a page drag carries', () => {
    const { received, relay } = setup();
    relay.over(10, 10, true);
    const over = received.find((item) => item.type === 'dragover');
    expect(over?.target).toBe('left');
    expect(carriesEntries(over!.event)).toBe(true);
    expect(readDragged(over!.event)).toEqual(dragged);
    expect(over!.event.dataTransfer?.types).toContain(ENTRIES_DRAG_TYPE);
  });

  it('leaves the old target when the pointer moves to another', () => {
    const { received, relay, right } = setup();
    relay.over(10, 10, true);
    relay.over(150, 10, true);
    const leave = received.find((item) => item.type === 'dragleave');
    expect(leave?.target).toBe('left');
    expect(leave?.event.relatedTarget).toBe(right);
    expect(received.at(-1)).toMatchObject({ target: 'right', type: 'dragover' });
  });

  it('leaves the window target when the pointer goes outside', () => {
    const { received, relay } = setup();
    relay.over(10, 10, true);
    relay.over(10, 10, false);
    expect(received.at(-1)).toMatchObject({ target: 'left', type: 'dragleave' });
  });

  it('drops on the element under the pointer, with Option as copy', () => {
    const { received, relay } = setup();
    relay.over(10, 10, true);
    relay.drop(150, 10, true);
    const types = received.map((item) => `${item.target}:${item.type}`);
    expect(types.slice(-2)).toEqual(['left:dragleave', 'right:drop']);
    expect(received.at(-1)!.event.altKey).toBe(true);
    expect(readDragged(received.at(-1)!.event)).toEqual(dragged);
  });

  it('cancels by leaving the last target and nothing more', () => {
    const { received, relay } = setup();
    relay.over(150, 10, true);
    relay.cancel();
    relay.cancel();
    expect(received.filter((item) => item.type === 'dragleave')).toHaveLength(1);
    expect(received.some((item) => item.type === 'drop')).toBe(false);
  });
});
