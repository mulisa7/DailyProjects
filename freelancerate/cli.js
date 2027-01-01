#!/usr/bin/env node
'use strict';
const { report, money, FIELDS } = require('./lib');

const USAGE = `usage: node cli.js key=value [key=value ...]
keys: ${Object.keys(FIELDS).join(', ')}
example: node cli.js netIncome=60000 expenses=4000 taxRate=25 billablePct=55`;

function main(argv, out, err) {
  if (argv.length === 0 || argv.includes('-h') || argv.includes('--help')) {
    (argv.length ? out : err)(USAGE);
    return argv.length ? 0 : 2;
  }
  const raw = {};
  for (const a of argv) {
    const i = a.indexOf('=');
    if (i < 1) { err(`bad argument "${a}", expected key=value`); return 2; }
    const k = a.slice(0, i);
    if (!(k in FIELDS)) { err(`unknown key "${k}"`); return 2; }
    raw[k] = a.slice(i + 1);
  }
  const rep = report(raw);
  if (!rep.ok) { rep.errors.forEach((e) => err('error: ' + e)); return 1; }
  const r = rep.result;
  out(`Revenue needed per year : ${money(r.revenue)}`);
  out(`Tax on profit           : ${money(r.taxPaid)}`);
  out(`Billable hours per year : ${Math.round(r.billableHours)}`);
  out(`Hourly rate             : ${money(r.hourly)}`);
  out(`Day rate                : ${money(r.daily)}`);
  out('If billable share were:');
  rep.sensitivity.forEach((s) => out(`  ${String(s.billablePct).padStart(3)}%  ${money(s.hourly)}/h`));
  return 0;
}

if (require.main === module) {
  process.exitCode = main(process.argv.slice(2), console.log, console.error);
}
module.exports = { main };
