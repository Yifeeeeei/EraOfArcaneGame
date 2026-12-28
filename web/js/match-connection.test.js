const { test } = require("node:test");
const assert = require("node:assert/strict");
const { matchTransport } = require("./decision-session.js");

function fixture() {
  const sockets = [], jobs = new Map(), messages = [], attempts = [];
  let counter = 0;
  const clock = {
    setTimeout(fn, delay) { jobs.set(++counter, {fn, delay}); return counter; },
    clearTimeout(id) { jobs.delete(id); },
  };
  const transport = matchTransport({
    open() {
      const socket = {
        close(code = 1006) { this.onclose({code}); },
        emit(type) { this.onmessage({data:JSON.stringify({type})}); },
      };
      sockets.push(socket);
      return socket;
    },
    canResume: () => true,
    disconnected() {},
    retrying(attempt) { attempts.push(attempt); },
    receive(msg) { messages.push(msg.type); return msg.type === "state_sync"; },
  }, clock);
  function step() {
    assert.equal(jobs.size, 1);
    const [id, job] = jobs.entries().next().value;
    jobs.delete(id);
    job.fn();
    return job.delay;
  }
  transport.connect();
  sockets[0].emit("joined");
  sockets[0].emit("state_sync");
  return {sockets, messages, jobs, step, attempts, transport};
}

test("resume requires a snapshot and ignores late events from a stale socket", () => {
  const {sockets, messages, jobs, step, attempts} = fixture();
  sockets[0].close();
  step();
  sockets[1].emit("joined");
  sockets[0].emit("stale");
  sockets[0].close();
  step(); // No snapshot arrived on this connection.
  step();
  sockets[2].emit("joined");
  sockets[2].emit("state_sync");
  assert.deepEqual(messages, ["joined","state_sync","joined","joined","state_sync"]);
  assert.deepEqual(attempts, [1, 2]);
  assert.equal(jobs.size, 0);
  sockets[2].close();
  assert.equal(attempts.at(-1), 1);
});

test("retries are bounded inside the 90s team grace period, even on silent stalls", () => {
  const {sockets, jobs, step, attempts} = fixture();
  sockets[0].close();
  let elapsed = 0;
  while (jobs.size && elapsed <= 90000) elapsed += step();
  assert.equal(jobs.size, 0);
  assert.ok(elapsed < 90000);
  assert.deepEqual(attempts, [1,2,3,4,5,6]);
});

test("no retries on seat takeover, plugin outage, join refusal, normal shutdown or page teardown", () => {
  for (const code of [4001, 4002, 1000]) {
    const {sockets,jobs} = fixture();
    sockets[0].close(code);
    assert.equal(jobs.size, 0);
  }
  const {sockets, step, jobs} = fixture();
  sockets[0].close();
  step();
  sockets[1].emit("error");
  sockets[1].close();
  assert.equal(jobs.size, 0);
  const leaving = fixture();
  leaving.sockets[0].close();
  leaving.transport.stop();
  assert.equal(leaving.jobs.size, 0);
});
