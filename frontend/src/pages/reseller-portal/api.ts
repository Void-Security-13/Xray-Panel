import type { InboundOption } from '@/schemas/client';

export interface Reply<T> {
  success: boolean;
  msg?: string;
  obj?: T;
  status: number;
}

const base = () => window.X_UI_BASE_PATH || '/';

export const resellerURL = () => new URL(`${base()}reseller/`, window.location.origin).href;

// Plain fetch on purpose: the panel's axios setup sends a 401 to the admin login.
export async function call<T = unknown>(path: string, body?: unknown): Promise<Reply<T>> {
  try {
    const headers: Record<string, string> = {};
    const post = body !== undefined;
    if (post) {
      // Fetched each time: signing in replaces the session and its token.
      const token = await (await fetch(`${base()}csrf-token`, { cache: 'no-store' })).json();
      headers['X-CSRF-Token'] = token.obj;
      headers['Content-Type'] = 'application/json';
    }
    const res = await fetch(`${base()}reseller/${path}`, {
      method: post ? 'POST' : 'GET',
      cache: 'no-store',
      headers,
      body: post ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) return { success: false, status: res.status, msg: `HTTP ${res.status}` };
    return { ...(await res.json()), status: res.status };
  } catch (error) {
    return { success: false, status: 0, msg: String(error) };
  }
}

export const GB = 1024 ** 3;

export interface Account {
  username: string;
  quotaBytes: number;
  usedBytes: number;
  expiryMs: number;
}

export interface Me {
  account: Account;
  active: boolean;
  hasToken: boolean;
  calendar?: 'gregorian' | 'jalalian';
  inbounds: InboundOption[];
}

export interface Client {
  id: number;
  email: string;
  enable: boolean;
  totalBytes: number;
  expiryMs: number;
  usedBytes: number;
  up: number;
  down: number;
  comment: string;
  subId: string;
  uuid: string;
  password: string;
  auth: string;
  flow: string;
  security: string;
  group: string;
  reset: number;
  inboundIds: number[] | null;
  online: boolean;
}
