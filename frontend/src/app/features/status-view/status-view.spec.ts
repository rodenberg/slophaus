import { signal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { vi } from 'vitest';
import { SettingsStore } from '@core/settings/settings-store';
import { RepositorySession } from '@core/workspace/repository-session';
import { StatusView } from './status-view';

/** The status method, by its number in the bindings. */
const STATUS = 3163832449;

const MISSING = 'This repository uses Git LFS, but git-lfs was not found.';

describe('StatusView', () => {
  let answer: () => Response | Promise<Response>;
  let fixture: ComponentFixture<StatusView>;
  let session: RepositorySession;

  const workingCopy = (paths: string[]) => () =>
    Response.json({
      branch: 'main',
      head: 'a',
      upstream: '',
      ahead: 0,
      behind: 0,
      staged: [],
      unstaged: paths.map((path) => ({ path, previousPath: '', status: 'untracked' })),
      conflicts: [],
      sequence: null,
    });
  const failed = () =>
    Response.json(
      { kind: 'RuntimeError', message: JSON.stringify({ kind: 'gitFailed', message: MISSING }) },
      { status: 422 },
    );
  const text = () => fixture.nativeElement.textContent as string;

  async function read(): Promise<void> {
    await session.refreshWorkingCopy();
    fixture.detectChanges();
  }

  beforeEach(() => {
    answer = workingCopy([]);
    vi.stubGlobal('fetch', async (_url: unknown, options: { body: string }) =>
      JSON.parse(options.body).args?.methodID === STATUS ? answer() : Response.json(null),
    );
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SettingsStore,
          useValue: { values: signal({}), get: () => '', bool: () => false, number: () => 0 },
        },
      ],
    });
    session = new RepositorySession('repository');
    fixture = TestBed.createComponent(StatusView);
    fixture.componentRef.setInput('session', session);
    fixture.componentRef.setInput('embedded', true);
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    vi.unstubAllGlobals();
  });

  it('says the working copy is clean only after reading it', async () => {
    expect(text()).toContain('Looking for changes');
    expect(text()).not.toContain('clean');
    await read();
    expect(text()).toContain('The working copy is clean');
  });

  it('shows why the status could not be read, until it can be', async () => {
    answer = failed;
    await read();
    expect(text()).toContain(MISSING);
    expect(text()).not.toContain('clean');

    answer = workingCopy(['new.txt']);
    fixture.nativeElement.querySelector('.failure button').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(text()).toContain('new.txt');
    });
    expect(text()).not.toContain(MISSING);
  });

  it('keeps the files it knows when a later read fails', async () => {
    answer = workingCopy(['new.txt']);
    await read();
    answer = failed;
    await read();
    expect(text()).toContain('new.txt');
    expect(text()).toContain(MISSING);
  });
});
