import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { SettingsStore } from '@core/settings/settings-store';
import { InteractiveRebaseDialog } from './integration-dialogs';

/** The method that lists the steps, by its number in the bindings. */
const STEPS = 2747900634;
const MESSAGE = 'Subject\n\nFirst line of the body\nSecond line\n';

describe('InteractiveRebaseDialog', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('keeps the lines of a message that is reworded', async () => {
    vi.stubGlobal('fetch', async (_url: unknown, options: { body: string }) =>
      Response.json(
        JSON.parse(options.body).args?.methodID === STEPS
          ? [{ hash: 'a1', action: 'reword', subject: 'Subject', author: 'Test', message: MESSAGE }]
          : null,
      ),
    );
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SettingsStore,
          useValue: { values: signal({}), get: () => '', bool: () => false, number: () => 0 },
        },
      ],
    });
    const fixture = TestBed.createComponent(InteractiveRebaseDialog);
    fixture.componentRef.setInput('dialog', {
      name: 'interactiveRebase',
      repositoryId: 'repository',
      data: { base: '' },
    });
    const field = await vi.waitFor(async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      const found = fixture.nativeElement.querySelector('.message') as HTMLTextAreaElement;
      expect(found?.value).toBe(MESSAGE);
      return found;
    });
    field.value = field.value.replace('Subject', 'Better subject');
    field.dispatchEvent(new Event('input'));
    const steps = (
      fixture.componentInstance as unknown as { steps: () => { message: string }[] }
    ).steps();
    expect(steps[0].message).toBe(MESSAGE.replace('Subject', 'Better subject'));
    fixture.destroy();
  });
});
