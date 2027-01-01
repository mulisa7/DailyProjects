'use strict';

// Pure calculation module for freelancerate. No DOM, no I/O.

const FIELDS = {
  netIncome: { label: 'Yearly take-home wanted', min: 0, required: true },
  expenses: { label: 'Yearly business expenses', min: 0, def: 0 },
  taxRate: { label: 'Tax rate (%)', min: 0, max: 90, def: 25 },
  weeksOff: { label: 'Weeks off per year', min: 0, max: 51, def: 6 },
  hoursPerWeek: { label: 'Working hours per week', min: 1, max: 100, def: 40 },
  daysPerWeek: { label: 'Working days per week', min: 1, max: 7, def: 5 },
  billablePct: { label: 'Billable share of working hours (%)', min: 1, max: 100, def: 60 },
};

function toNumber(v) {
  if (typeof v === 'number') return v;
  if (typeof v !== 'string') return NaN;
  const s = v.trim().replace(/,/g, '');
  if (s === '') return NaN;
  return Number(s);
}

// Validates raw input (numbers or strings), applies defaults, returns
// { ok, errors: [..], values }.
function parseInputs(raw) {
  const errors = [];
  const values = {};
  const src = raw && typeof raw === 'object' ? raw : {};
  for (const [key, spec] of Object.entries(FIELDS)) {
    const given = src[key];
    const missing = given === undefined || given === null || (typeof given === 'string' && given.trim() === '');
    if (missing) {
      if (spec.required) errors.push(`${spec.label} is required`);
      else values[key] = spec.def;
      continue;
    }
    const n = toNumber(given);
    if (!Number.isFinite(n)) { errors.push(`${spec.label} must be a number`); continue; }
    if (n < spec.min) { errors.push(`${spec.label} must be at least ${spec.min}`); continue; }
    if (spec.max !== undefined && n > spec.max) { errors.push(`${spec.label} must be at most ${spec.max}`); continue; }
    values[key] = n;
  }
  return { ok: errors.length === 0, errors, values };
}

function billableHoursPerYear(v) {
  return (52 - v.weeksOff) * v.hoursPerWeek * (v.billablePct / 100);
}

// Rate needed to reach the wanted take-home.
// Tax is applied to profit (revenue - expenses).
function calcRate(v) {
  const hours = billableHoursPerYear(v);
  const revenue = v.netIncome / (1 - v.taxRate / 100) + v.expenses;
  const hourly = revenue / hours;
  const billableHoursPerDay = (v.hoursPerWeek / v.daysPerWeek) * (v.billablePct / 100);
  return {
    revenue,
    taxPaid: (revenue - v.expenses) - v.netIncome,
    billableHours: hours,
    hourly,
    daily: hourly * billableHoursPerDay,
    monthlyRevenue: revenue / 12,
  };
}

// Reverse direction: what take-home does a given hourly rate produce?
function calcTakeHome(v, hourlyRate) {
  const revenue = hourlyRate * billableHoursPerYear(v);
  const profit = revenue - v.expenses;
  const tax = profit > 0 ? profit * (v.taxRate / 100) : 0;
  return { revenue, profit, tax, net: profit - tax };
}

// How the needed rate changes with the billable share.
function sensitivity(v, pcts) {
  return (pcts || [40, 50, 60, 70, 80, 90]).map((p) => ({
    billablePct: p,
    hourly: calcRate({ ...v, billablePct: p }).hourly,
  }));
}

function money(n) {
  if (!Number.isFinite(n)) return '-';
  const neg = n < 0;
  const [i, d] = Math.abs(n).toFixed(2).split('.');
  return (neg ? '-' : '') + i.replace(/\B(?=(\d{3})+(?!\d))/g, ',') + '.' + d;
}

function report(raw) {
  const p = parseInputs(raw);
  if (!p.ok) return { ok: false, errors: p.errors };
  const r = calcRate(p.values);
  return { ok: true, values: p.values, result: r, sensitivity: sensitivity(p.values) };
}

const api = { FIELDS, parseInputs, calcRate, calcTakeHome, sensitivity, billableHoursPerYear, money, report, toNumber };
if (typeof module !== 'undefined' && module.exports) module.exports = api;
else globalThis.FreelanceRate = api;
