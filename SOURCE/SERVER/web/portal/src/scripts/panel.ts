import { checkReceipt, commandCopy } from './command-status';

export type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;
export type Explain = (error: unknown) => string;

/** A refusal that the panel service explains with a code. */
export class APIError extends Error {
  constructor(public status: number, public code: string) { super(code); }
}

export const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
export const text = (id: string, value: string) => { el(id).textContent = value; };
export const waiting = 'Aguardando a confirmação do servidor…';

/** Runs one request at a time. A reset drops the reply that is still in flight. */
export function oneRequest(controls: () => void) {
  let busy = false;
  let generation = 0;
  return {
    get busy() { return busy; },
    async run<T>(work: () => Promise<T>, done: (value: T) => void, failed: (error: unknown) => void) {
      if (busy) return;
      const current = generation;
      busy = true; controls();
      try {
        const value = await work();
        if (current === generation) done(value);
      } catch (error) {
        if (current === generation) failed(error);
      } finally {
        if (current === generation) { busy = false; controls(); }
      }
    },
    reset() { generation++; busy = false; },
  };
}

type Receipt<Status> = { operationId: string; code: string; replayed: boolean; status: Status };

interface ConfirmedCommands<Status, Command> {
  status?: Status;
  pending?: Command;
  readonly busy: boolean;
  readonly locked: boolean;
  refresh(): Promise<void>;
  send(command?: Command): Promise<void>;
  reset(): void;
}

/** Keeps one command until the server confirms it. A retry sends the same command. */
export function confirmedCommands<Status, Command extends { operationId: string }>(options: {
  api: API; explain: Explain; path: string; prefix: string; messages: Record<string, string>;
  loaded: string; replayed: string; controls: () => void; show: (value: Status) => void; unavailable?: () => void;
}) {
  const { api, explain, path, messages, show } = options;
  const message = (value: string) => text(`${options.prefix}-message`, value);
  const { retry } = commandCopy();
  const request = oneRequest(options.controls);
  const panel: ConfirmedCommands<Status, Command> = {
    get busy() { return request.busy; },
    get locked() { return request.busy || !!panel.pending; },
    refresh: () => request.run(() => api<Status>(path), value => {
      show(value);
      if (!panel.pending) message(options.loaded);
    }, error => {
      panel.status = undefined;
      options.unavailable?.();
      message(panel.pending ? retry : explain(error));
    }),
    async send(command = panel.pending) {
      if (!command || request.busy) return;
      panel.pending = command;
      message(waiting);
      await request.run(() => api<Receipt<Status>>(path, 'POST', command), result => {
        checkReceipt(result, command.operationId, messages);
        if (typeof result.replayed !== 'boolean') throw new Error('Invalid replay flag');
        show(result.status);
        panel.pending = undefined;
        message(`${messages[result.code]}${result.replayed ? ` ${options.replayed}` : ''}`);
      }, error => message(error instanceof APIError ? `${explain(error)} ${retry}` : retry));
    },
    reset() { request.reset(); panel.status = undefined; panel.pending = undefined; message(''); },
  };
  return panel;
}
