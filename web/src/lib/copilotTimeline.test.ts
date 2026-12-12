import { describe, expect, it } from 'vitest';
import {
  blocksText,
  finalizeBlocks,
  initialRunState,
  reduceRunEvent,
  setPreviewThumb,
  type ProcessItem,
  type RunEffect,
  type RunState,
} from './copilotTimeline';

type Ev = [event: string, data: unknown];

function fold(events: Ev[], state: RunState = initialRunState()): { state: RunState; effects: RunEffect[] } {
  let s = state;
  const effects: RunEffect[] = [];
  events.forEach(([event, data], i) => {
    const r = reduceRunEvent(s, { event, data: typeof data === 'string' ? data : JSON.stringify(data) }, 1000 + i * 100);
    s = r.state;
    effects.push(...r.effects);
  });
  return { state: s, effects };
}

function items(s: RunState): ProcessItem[] {
  return s.blocks.flatMap((b) => (b.kind === 'process' ? [b.item] : []));
}

function item(s: RunState, id: string): ProcessItem {
  const found = items(s).find((i) => i.id === id);
  if (!found) throw new Error(`no row ${id}`);
  return found;
}

describe('reduceRunEvent', () => {
  it('streams reasoning into a thinking row that the first reply text closes', () => {
    const { state } = fold([
      ['ai.reasoning', { turn: 1, text: '  先看' }],
      ['ai.reasoning', { turn: 1, text: '模板' }],
      ['ai.delta', { text: '我来' }],
      ['ai.delta', { text: '修改。' }],
    ]);
    const think = item(state, 'think_1');
    expect(think).toMatchObject({ kind: 'thinking', status: 'done', bodyText: '先看模板', durationMs: 200 });
    expect(state.blocks.map((b) => b.kind)).toEqual(['process', 'text']);
    expect(blocksText(state.blocks)).toBe('我来修改。');
  });

  it('keeps text and tool rows in event order and attaches ai.delta to the current turn', () => {
    const { state } = fold([
      ['ai.delta', { text: '先读取模板。' }],
      ['ai.tool_delta', { turn: 1, toolCallId: 'c1', tool: 'template_read', title: '读取模板', kind: 'read', detail: 'cells' }],
      ['ai.tool_start', { turn: 1, toolCallId: 'c1', tool: 'template_read', title: '读取模板', kind: 'read' }],
      ['ai.tool_end', { turn: 1, toolCallId: 'c1', tool: 'template_read', title: '读取模板', kind: 'read', detail: '12 个单元格', durationMs: 40 }],
      ['ai.delta', { text: '已读取。' }],
    ]);
    expect(state.blocks.map((b) => b.kind)).toEqual(['text', 'process', 'text']);
    expect(item(state, 'call_c1')).toMatchObject({
      kind: 'tool',
      toolKind: 'read',
      title: '读取模板',
      subtitle: '12 个单元格',
      status: 'done',
      durationMs: 40,
    });
    expect(blocksText(state.blocks)).toBe('先读取模板。\n\n已读取。');
  });

  it('turns an edit call into a template step with its check and emits the template to apply', () => {
    const template = { schemaVersion: '1.0', mode: 'grid', name: '采购单' };
    const { state, effects } = fold([
      ['ai.tool_start', { turn: 2, toolCallId: 'e1', tool: 'template_edit', title: '修改模板', kind: 'edit' }],
      [
        'ai.template_step',
        {
          stepIndex: 1,
          turn: 2,
          toolCallId: 'e1',
          tool: 'template_edit',
          stageLabel: '加明细表',
          template,
          check: { valid: true, score: 72, passed: false, pages: 2, findings: [{ severity: 'warning', code: 'grid.width_overflow', message: '列宽超出纸张', refs: ['F'] }] },
        },
      ],
      ['ai.tool_end', { turn: 2, toolCallId: 'e1', tool: 'template_edit', title: '修改模板', kind: 'edit', detail: '修改模板完成', durationMs: 90 }],
    ]);
    expect(effects).toEqual([
      expect.objectContaining({ type: 'template_step', stepIndex: 1, toolCallId: 'e1', stageLabel: '加明细表', template }),
    ]);
    expect(item(state, 'call_e1')).toMatchObject({
      kind: 'template_step',
      title: '加明细表',
      subtitle: undefined,
      status: 'done',
      score: 72,
      passed: false,
      pages: 2,
      findings: [{ severity: 'warning', code: 'grid.width_overflow', message: '列宽超出纸张', refs: ['F'] }],
    });
  });

  it('collects the stage labels when one script commits several steps', () => {
    const step = (i: number, label: string): Ev => [
      'ai.template_step',
      { stepIndex: i, toolCallId: 's1', stageLabel: label, template: { name: 't' }, check: { score: 90, passed: true, pages: 1 } },
    ];
    const { state, effects } = fold([
      ['ai.tool_start', { toolCallId: 's1', tool: 'run_script', title: '运行脚本', kind: 'script' }],
      step(1, '调整列宽'),
      step(2, '加合计行'),
    ]);
    expect(effects.filter((e) => e.type === 'template_step')).toHaveLength(2);
    expect(item(state, 'call_s1')).toMatchObject({ title: '加合计行', chips: ['调整列宽', '加合计行'], status: 'running' });
  });

  it('merges a check call and its react_verify result into one row', () => {
    const { state } = fold([
      ['ai.tool_start', { toolCallId: 'k1', tool: 'template_check', title: '模板自检', kind: 'check' }],
      ['ai.step', { stage: 'react_verify', toolCallId: 'k1', score: 60, passed: false, issues: ['公式引用了不存在的字段 qty'], pages: 1 }],
      ['ai.tool_end', { toolCallId: 'k1', tool: 'template_check', title: '模板自检', kind: 'check', detail: '模板自检完成' }],
    ]);
    expect(items(state)).toHaveLength(1);
    expect(item(state, 'call_k1')).toMatchObject({
      kind: 'verify',
      title: '自检未通过 · 1 项问题',
      status: 'warning',
      score: 60,
      issues: ['公式引用了不存在的字段 qty'],
    });
  });

  it('on ai.retry drops the text the broken attempt streamed and restarts its thinking', () => {
    const { state } = fold([
      ['ai.delta', { text: '第一轮回答。' }],
      ['ai.reasoning', { turn: 2, text: '想法' }],
      ['ai.delta', { text: '半截' }],
      ['ai.retry', { turn: 2, message: '模型连接中断，正在重新请求...' }],
      ['ai.delta', { text: '完整回答' }],
    ]);
    expect(blocksText(state.blocks)).toBe('第一轮回答。\n\n完整回答');
    expect(item(state, 'think_2')).toMatchObject({ status: 'done', bodyText: '' });
    expect(state.blocks.map((b) => b.kind)).toEqual(['text', 'process', 'text']);
  });

  it('attaches page previews to their call and reports them for thumbnailing', () => {
    const { state, effects } = fold([
      ['ai.tool_start', { toolCallId: 'v1', tool: 'template_preview', title: '查看页面', kind: 'view' }],
      ['ai.preview', { toolCallId: 'v1', page: 2, dataUrl: 'data:image/png;base64,AAA' }],
    ]);
    expect(effects).toEqual([{ type: 'preview', rowId: 'call_v1', page: 2, dataUrl: 'data:image/png;base64,AAA' }]);
    const blocks = setPreviewThumb(state.blocks, 'call_v1', 2, 'data:image/jpeg;base64,T')!;
    expect(blocks.flatMap((b) => (b.kind === 'process' ? b.item.previews ?? [] : []))).toEqual([
      { page: 2, dataUrl: 'data:image/png;base64,AAA', thumbUrl: 'data:image/jpeg;base64,T' },
    ]);
  });

  it('reports done and stream errors as effects', () => {
    const { state, effects } = fold([
      ['ai.reasoning', { turn: 1, text: '思考' }],
      ['ai.done', { summary: '完成', changed: true, check: { score: 95, passed: true, pages: 1 }, usage: { totalTokens: 10, model: 'm' }, steps: [] }],
      ['error', { code: 'INSUFFICIENT_CREDITS', message: '余额不足' }],
      ['error', 'plain text failure'],
    ]);
    expect(item(state, 'think_1').status).toBe('done');
    expect(effects).toEqual([
      {
        type: 'done',
        payload: { summary: '完成', changed: true, check: { score: 95, passed: true, pages: 1 }, usage: { totalTokens: 10, model: 'm' } },
      },
      { type: 'error', code: 'INSUFFICIENT_CREDITS', message: '余额不足' },
      { type: 'error', message: 'plain text failure' },
    ]);
  });
});

describe('finalizeBlocks', () => {
  it('closes running rows, timing a running thinking row', () => {
    const { state } = fold([
      ['ai.reasoning', { turn: 1, text: '想' }],
      ['ai.tool_start', { turn: 1, toolCallId: 'x', title: '查询数据', kind: 'data' }],
      ['ai.reasoning', { turn: 2, text: '再想' }],
    ]);
    const done = finalizeBlocks(state.blocks, 'error', 5000)!;
    const byId = Object.fromEntries(done.flatMap((b) => (b.kind === 'process' ? [[b.item.id, b.item]] : [])));
    expect(byId.call_x.status).toBe('error');
    expect(byId.think_2).toMatchObject({ status: 'done', durationMs: 5000 - 1200 });
  });
});
