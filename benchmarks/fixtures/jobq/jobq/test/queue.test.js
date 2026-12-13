'use strict';
const test = require('node:test');
const assert = require('node:assert');
const { JobQueue } = require('../lib');

test('runs every job', async () => {
  const q = new JobQueue();
  q.add({ id: 1, payload: 2 }).add({ id: 2, payload: 3 });
  const r = await q.run(async (p) => p * 10);
  assert.deepStrictEqual(r.map((x) => x.value).sort(), [20, 30]);
});

test('captures errors', async () => {
  const q = new JobQueue();
  q.add({ id: 'x', payload: null });
  const [r] = await q.run(async () => { throw new Error('boom'); });
  assert.deepStrictEqual(r, { id: 'x', ok: false, error: 'boom' });
});
