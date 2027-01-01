'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const L = require('./lib');
const { main } = require('./cli');

const base = { netIncome: 60000, expenses: 4000, taxRate: 25, weeksOff: 6, hoursPerWeek: 40, daysPerWeek: 5, billablePct: 60 };

test('parseInputs applies defaults', () => {
  const p = L.parseInputs({ netIncome: '50,000' });
  assert.equal(p.ok, true);
  assert.equal(p.values.netIncome, 50000);
  assert.equal(p.values.taxRate, 25);
  assert.equal(p.values.hoursPerWeek, 40);
});

test('parseInputs rejects empty, null and non-object input', () => {
  for (const x of [undefined, null, {}, 'abc', 5]) {
    const p = L.parseInputs(x);
    assert.equal(p.ok, false);
    assert.match(p.errors[0], /required/);
  }
});

test('parseInputs rejects bad values', () => {
  const cases = [
    [{ netIncome: 'abc' }, /must be a number/],
    [{ netIncome: -1 }, /at least 0/],
    [{ netIncome: 1, taxRate: 95 }, /at most 90/],
    [{ netIncome: 1, weeksOff: 52 }, /at most 51/],
    [{ netIncome: 1, hoursPerWeek: 0 }, /at least 1/],
    [{ netIncome: 1, billablePct: 0 }, /at least 1/],
    [{ netIncome: 1, billablePct: 101 }, /at most 100/],
    [{ netIncome: Infinity }, /must be a number/],
    [{ netIncome: NaN }, /must be a number/],
    [{ netIncome: {} }, /must be a number/],
  ];
  for (const [inp, re] of cases) {
    const p = L.parseInputs(inp);
    assert.equal(p.ok, false, JSON.stringify(inp));
    assert.match(p.errors.join('|'), re);
  }
});

test('parseInputs collects several errors at once', () => {
  const p = L.parseInputs({ netIncome: 'x', taxRate: 'y' });
  assert.equal(p.errors.length, 2);
});

test('billable hours', () => {
  assert.equal(L.billableHoursPerYear(base), 46 * 40 * 0.6);
});

test('calcRate matches hand calculation', () => {
  const r = L.calcRate(base);
  assert.ok(Math.abs(r.revenue - 84000) < 1e-9); // 60000/.75 + 4000
  assert.ok(Math.abs(r.taxPaid - 20000) < 1e-9);
  assert.ok(Math.abs(r.billableHours - 1104) < 1e-9);
  assert.ok(Math.abs(r.hourly - 84000 / 1104) < 1e-9);
  assert.ok(Math.abs(r.daily - r.hourly * 8 * 0.6) < 1e-9);
});

test('zero tax, zero expenses', () => {
  const r = L.calcRate({ ...base, taxRate: 0, expenses: 0 });
  assert.equal(r.revenue, 60000);
  assert.equal(r.taxPaid, 0);
});

test('zero income wanted still covers expenses', () => {
  const r = L.calcRate({ ...base, netIncome: 0 });
  assert.equal(r.revenue, 4000);
});

test('calcTakeHome round-trips with calcRate', () => {
  const r = L.calcRate(base);
  const t = L.calcTakeHome(base, r.hourly);
  assert.ok(Math.abs(t.net - 60000) < 1e-6);
});

test('calcTakeHome pays no tax on a loss', () => {
  const t = L.calcTakeHome(base, 1);
  assert.equal(t.tax, 0);
  assert.ok(t.net < 0);
});

test('sensitivity: lower billable share needs higher rate', () => {
  const s = L.sensitivity(base);
  for (let i = 1; i < s.length; i++) assert.ok(s[i].hourly < s[i - 1].hourly);
  assert.equal(L.sensitivity(base, [60])[0].hourly, L.calcRate(base).hourly);
});

test('money formatting', () => {
  assert.equal(L.money(1234567.891), '1,234,567.89');
  assert.equal(L.money(0), '0.00');
  assert.equal(L.money(-5.5), '-5.50');
  assert.equal(L.money(NaN), '-');
});

test('report returns errors instead of throwing', () => {
  assert.equal(report0().ok, false);
  function report0() { return L.report({}); }
  assert.equal(L.report(base).ok, true);
});

function run(args) {
  const out = []; const err = [];
  const code = main(args, (s) => out.push(s), (s) => err.push(s));
  return { code, out: out.join('\n'), err: err.join('\n') };
}

test('cli normal use', () => {
  const r = run(['netIncome=60000', 'expenses=4000']);
  assert.equal(r.code, 0);
  assert.match(r.out, /Hourly rate\s+: \d/);
});

test('cli no arguments prints usage and exits 2', () => {
  const r = run([]);
  assert.equal(r.code, 2);
  assert.match(r.err, /usage/);
});

test('cli help exits 0', () => {
  assert.equal(run(['--help']).code, 0);
});

test('cli bad argument, unknown key, invalid value', () => {
  assert.equal(run(['oops']).code, 2);
  assert.match(run(['foo=1']).err, /unknown key/);
  const r = run(['netIncome=abc']);
  assert.equal(r.code, 1);
  assert.match(r.err, /must be a number/);
  assert.equal(run(['taxRate=20']).code, 1); // missing netIncome
});
