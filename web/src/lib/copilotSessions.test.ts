import { describe, expect, it } from 'vitest';
import {
  MAX_STORED_SESSIONS,
  MAX_STORED_TURNS,
  appendTurn,
  copilotScopeKey,
  createSession,
  deleteSession,
  isDraftScope,
  loadBucket,
  newBucket,
  sanitizeForStorage,
  saveBucket,
  type ChatTurn,
  type CopilotSession,
  type SessionBucket,
  type SessionStorage,
} from './copilotSessions';

function memoryStorage(quotaChars = Infinity): SessionStorage & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => {
      if (v.length > quotaChars) throw new Error('QuotaExceededError');
      data.set(k, v);
    },
    removeItem: (k) => void data.delete(k),
  };
}

function turn(id: string, extra: Partial<ChatTurn> = {}): ChatTurn {
  return { id, role: 'user', text: id, timestamp: 1, status: 'done', ...extra };
}

function session(id: string, turns: ChatTurn[] = []): CopilotSession {
  return { id, title: id, createdAt: 1, updatedAt: 1, turns };
}

describe('sanitizeForStorage', () => {
  it('bounds sessions and turns, keeping the newest turns', () => {
    const turns = Array.from({ length: MAX_STORED_TURNS + 5 }, (_, i) => turn(`t${i}`));
    const sessions = Array.from({ length: MAX_STORED_SESSIONS + 3 }, (_, i) => session(`s${i}`, i === 0 ? turns : []));
    const out = sanitizeForStorage({ sessions, activeId: 's0' });
    expect(out.sessions).toHaveLength(MAX_STORED_SESSIONS);
    expect(out.sessions[0].turns).toHaveLength(MAX_STORED_TURNS);
    expect(out.sessions[0].turns[0].id).toBe('t5');
  });

  it('keeps image and page preview thumbnails only and ends live turns as aborted', () => {
    const live: ChatTurn = turn('a', {
      role: 'assistant',
      text: '',
      status: 'streaming',
      blocks: [
        {
          id: 'p',
          kind: 'process',
          item: {
            id: 'call_v',
            kind: 'tool',
            title: '查看页面',
            status: 'running',
            previews: [{ page: 1, dataUrl: 'data:image/png;base64,BIG', thumbUrl: 'data:image/jpeg;base64,T' }, { page: 2, dataUrl: 'data:image/png;base64,BIG2' }],
          },
        },
      ],
    });
    const user = turn('u', { images: [{ thumbUrl: 'thumb', dataUrl: 'data:image/jpeg;base64,FULL' }] });
    const out = sanitizeForStorage({ sessions: [session('s', [user, live])], activeId: 's' }, 5000);
    const [u, a] = out.sessions[0].turns;
    expect(u.images).toEqual([{ thumbUrl: 'thumb' }]);
    expect(a.status).toBe('aborted');
    expect(a.text).not.toBe('');
    const row = a.blocks![0];
    expect(row.kind === 'process' && row.item).toMatchObject({
      status: 'done',
      previews: [{ page: 1, thumbUrl: 'data:image/jpeg;base64,T' }, { page: 2 }],
    });
    expect(JSON.stringify(out)).not.toContain('BIG');
  });
});

describe('loadBucket / saveBucket', () => {
  it('round-trips and repairs a dangling active id', () => {
    const storage = memoryStorage();
    saveBucket(storage, 'k', { sessions: [session('s1', [turn('t')]), session('s2')], activeId: 's2' });
    expect(loadBucket(storage, 'k')).toMatchObject({ activeId: 's2', sessions: [{ id: 's1' }, { id: 's2' }] });

    storage.data.set('ig_copilot_sessions_v1:k', JSON.stringify({ sessions: [session('s1'), { bogus: true }], activeId: 'gone' }));
    const repaired = loadBucket(storage, 'k');
    expect(repaired.sessions.map((s) => s.id)).toEqual(['s1']);
    expect(repaired.activeId).toBe('s1');
  });

  it('starts fresh on unreadable data', () => {
    const storage = memoryStorage();
    storage.data.set('ig_copilot_sessions_v1:k', '{not json');
    const b = loadBucket(storage, 'k');
    expect(b.sessions).toHaveLength(1);
    expect(b.sessions[0].turns).toEqual([]);
  });

  it('drops older sessions until the bucket fits the quota, keeping the active one', () => {
    const big = 'x'.repeat(400);
    const sessions = Array.from({ length: 8 }, (_, i) => session(`s${i}`, [turn(`t${i}`, { text: big })]));
    const storage = memoryStorage(1500);
    saveBucket(storage, 'k', { sessions, activeId: 's7' });
    const saved = JSON.parse(storage.data.get('ig_copilot_sessions_v1:k')!) as SessionBucket;
    expect(saved.sessions.length).toBeLessThan(8);
    expect(saved.sessions.some((s) => s.id === 's7')).toBe(true);
    expect(saved.activeId).toBe('s7');
  });
});

describe('session operations', () => {
  it('titles a conversation from its first user message', () => {
    const b = newBucket();
    const id = b.activeId;
    const next = appendTurn(appendTurn(b, id, turn('q1', { text: '新建一张采购订单报表，表头含订单号和供应商' })), id, turn('q2', { text: '再加合计' }));
    expect(next.sessions[0].title).toBe('新建一张采购订单报表，表头含订单号和…');
  });

  it('reuses an empty conversation and always keeps one after deleting the last', () => {
    const b = newBucket();
    expect(createSession(b)).toBe(b);
    const withTurn = appendTurn(b, b.activeId, turn('q'));
    const two = createSession(withTurn);
    expect(two.sessions).toHaveLength(2);
    expect(two.activeId).not.toBe(b.activeId);
    const one = deleteSession(two, two.activeId);
    expect(one.activeId).toBe(b.activeId);
    const fresh = deleteSession(one, one.activeId);
    expect(fresh.sessions).toHaveLength(1);
    expect(fresh.sessions[0].turns).toEqual([]);
  });

  it('marks unsaved templates as draft scopes', () => {
    expect(isDraftScope(copilotScopeKey('ws1', ''))).toBe(true);
    expect(isDraftScope(copilotScopeKey('ws1', 'tpl_1'))).toBe(false);
    expect(copilotScopeKey('', 'tpl_1')).toBe('local:tpl_1');
  });
});
