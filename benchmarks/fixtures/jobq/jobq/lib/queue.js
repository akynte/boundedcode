'use strict';

/**
 * JobQueue runs async jobs with a concurrency limit.
 *
 *   const q = new JobQueue({ concurrency: 2 });
 *   q.add({ id: 'a', payload: 1 });
 *   const results = await q.run(async (payload) => payload * 2);
 *
 * run() resolves with one result per job, in the order the jobs were added:
 *   { id, ok: true, value }  or  { id, ok: false, error }   (error is the message string)
 */
class JobQueue {
  constructor({ concurrency = 1 } = {}) {
    if (!Number.isInteger(concurrency) || concurrency < 1) {
      throw new RangeError('concurrency must be a positive integer');
    }
    this.concurrency = concurrency;
    this.pending = [];
    this.running = 0;
    this.maxRunning = 0;
  }

  add(job) {
    if (!job || job.id === undefined) throw new TypeError('job needs an id');
    this.pending.push(job);
    return this;
  }

  async run(handler) {
    const results = [];
    const worker = async () => {
      while (this.pending.length) {
        const job = this.pending.shift();
        this.running++;
        this.maxRunning = Math.max(this.maxRunning, this.running);
        try {
          const value = await handler(job.payload, job);
          results.push({ id: job.id, ok: true, value });
        } catch (e) {
          results.push({ id: job.id, ok: false, error: String(e && e.message) });
        }
        this.running--;
      }
    };
    const workers = Array.from({ length: this.concurrency + 1 }, worker);
    await Promise.all(workers);
    return results;
  }
}

module.exports = { JobQueue };
