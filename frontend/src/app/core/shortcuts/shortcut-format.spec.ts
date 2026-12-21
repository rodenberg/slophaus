import { describe, expect, it } from 'vitest';
import { matchesShortcut, shortcutOf } from './shortcut-format';

function press(key: string, modifiers: Partial<KeyboardEvent> = {}): KeyboardEvent {
  return {
    key,
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    ...modifiers,
  } as KeyboardEvent;
}

describe('shortcutOf', () => {
  it('writes a shortcut the same keys match again', () => {
    const event = press('b', { ctrlKey: true, altKey: true });
    const shortcut = shortcutOf(event);
    expect(shortcut).toBe('Mod+Alt+B');
    expect(matchesShortcut(event, shortcut!)).toBe(true);
    expect(matchesShortcut(press('b', { ctrlKey: true }), shortcut!)).toBe(false);
  });

  it('waits for a key other than a modifier, and refuses the plus', () => {
    expect(shortcutOf(press('Control', { ctrlKey: true }))).toBeUndefined();
    expect(shortcutOf(press('+', { ctrlKey: true }))).toBeUndefined();
  });
});
