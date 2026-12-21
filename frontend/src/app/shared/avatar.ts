import { Component, computed, input } from '@angular/core';

const COLORS = ['#f08c3c', '#3f86e8', '#27a35a', '#8a5cf0', '#e0517a', '#14a3a8', '#c79a1c'];

/** Initials in a colored circle; the color comes from the name. No email
 * hash ever leaves the computer (section 15). */
@Component({
  selector: 'app-avatar',
  template: '{{ initials() }}',
  host: {
    '[style.background]': 'color()',
    '[style.width.px]': 'size()',
    '[style.height.px]': 'size()',
    '[style.font-size.px]': 'size() * 0.42',
  },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      border-radius: 50%;
      color: #fff;
      font-weight: 700;
      letter-spacing: -0.02em;
    }
  `,
})
export class Avatar {
  readonly name = input('');
  readonly size = input(18);
  protected readonly initials = computed(() => initialsOf(this.name()));
  protected readonly color = computed(() => colorOf(this.name()));
}

export function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) {
    return '?';
  }
  if (words.length === 1) {
    return words[0].slice(0, 2).toUpperCase();
  }
  return (words[0][0] + words[words.length - 1][0]).toUpperCase();
}

export function colorOf(name: string): string {
  let hash = 0;
  for (const character of name) {
    hash = (hash * 31 + character.charCodeAt(0)) | 0;
  }
  return COLORS[Math.abs(hash) % COLORS.length];
}
