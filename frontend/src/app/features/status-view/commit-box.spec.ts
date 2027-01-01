import { signal, type WritableSignal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { vi } from 'vitest';
import { SettingsStore } from '@core/settings/settings-store';
import { RepositorySession } from '@core/workspace/repository-session';
import { CommitBox } from './commit-box';

/** The bound methods the tests answer, by the numbers of the bindings. */
const STAGED = 1049594075;
const GENERATE = 950288322;

const REQUEST_DELAY = 1200;

describe('CommitBox', () => {
  let staged: string;
  let generated: number;
  let fixture: ComponentFixture<CommitBox>;
  let session: RepositorySession;

  /** Reports the working copy the way the backend does after staging. */
  async function stage(contents: string): Promise<void> {
    staged = contents;
    session.workingCopy.update((workingCopy) => ({ ...workingCopy }));
    await settle(10);
  }

  async function settle(milliseconds: number): Promise<void> {
    fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(milliseconds);
    fixture.detectChanges();
  }

  const writing = () => !!fixture.nativeElement.querySelector('.writing-label');

  beforeEach(async () => {
    vi.useFakeTimers();
    staged = '';
    generated = 0;
    vi.stubGlobal('fetch', async (_url: unknown, options: { body: string }) => {
      const method = JSON.parse(options.body).args?.methodID;
      if (method === GENERATE) {
        generated++;
        return new Promise<Response>(() => {});
      }
      return Response.json(method === STAGED ? staged : null);
    });
    const values: Record<string, string> = {
      'assistant.model': 'model',
      'commit.autoGenerateMessage': 'true',
      'commit.scanForSecrets': 'false',
    };
    const get = (key: string) => values[key] ?? '';
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SettingsStore,
          useValue: {
            values: signal(values),
            get,
            bool: (key: string) => get(key) === 'true',
            number: () => 0,
          },
        },
      ],
    });
    session = new RepositorySession('repository');
    fixture = TestBed.createComponent(CommitBox);
    fixture.componentRef.setInput('session', session);
    await settle(10);
  });

  afterEach(() => {
    fixture.destroy();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('shows writing at once, and asks the model when staging pauses', async () => {
    expect(writing()).toBe(false);
    await stage('one file');
    expect(writing()).toBe(true);
    expect(generated).toBe(0);

    await settle(REQUEST_DELAY - 100);
    await stage('two files');
    await settle(REQUEST_DELAY - 100);
    expect(writing()).toBe(true);
    expect(generated).toBe(0);

    await settle(100);
    expect(generated).toBe(1);
    expect(writing()).toBe(true);
  });

  it('keeps waiting when the same staged changes are reported again', async () => {
    await stage('one file');
    await settle(REQUEST_DELAY - 100);
    await stage('one file');
    await settle(100);
    expect(generated).toBe(1);
  });

  it('stops before asking the model when everything is unstaged or Stop is pressed', async () => {
    await stage('one file');
    await stage('');
    expect(writing()).toBe(false);

    await stage('another file');
    fixture.nativeElement.querySelector('button.generate').click();
    await settle(REQUEST_DELAY * 2);
    expect(writing()).toBe(false);
    expect(generated).toBe(0);
  });

  it('keeps Amend and the other boxes with the repository they were ticked for', async () => {
    const box = fixture.componentInstance as unknown as {
      amend: WritableSignal<boolean>;
      skipHooks: WritableSignal<boolean>;
      message: WritableSignal<string>;
      edit(value: string): void;
    };
    box.edit('for the first');
    box.amend.set(true);
    box.skipHooks.set(true);

    fixture.componentRef.setInput('session', new RepositorySession('other'));
    await settle(10);
    expect(box.amend()).toBe(false);
    expect(box.skipHooks()).toBe(false);
    expect(box.message()).toBe('');

    fixture.componentRef.setInput('session', session);
    await settle(10);
    expect(box.amend()).toBe(true);
    expect(box.message()).toBe('for the first');
  });
});
