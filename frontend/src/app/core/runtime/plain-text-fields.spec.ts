import { keepTextAsTyped } from './plain-text-fields';

describe('keepTextAsTyped', () => {
  it('turns off capitalizing and correcting on a focused field', () => {
    keepTextAsTyped();
    const field = document.body.appendChild(document.createElement('textarea'));

    field.focus();

    expect(field.getAttribute('autocapitalize')).toBe('off');
    expect(field.getAttribute('autocorrect')).toBe('off');
    expect(field.getAttribute('autocomplete')).toBe('off');
    field.remove();
  });
});
