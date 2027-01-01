/**
 * Keeps the web view from capitalizing, correcting or completing what is typed.
 * Each text field is set up as it gets focus, so new fields are covered too.
 */
export function keepTextAsTyped(target: Document = document): void {
  target.addEventListener('focusin', (event) => {
    const field = event.target;
    if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) {
      field.setAttribute('autocapitalize', 'off');
      field.setAttribute('autocorrect', 'off');
      field.setAttribute('autocomplete', 'off');
    }
  });
}
