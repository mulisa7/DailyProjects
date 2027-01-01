# freelancerate

## The problem

Freelancers often pick an hourly rate by taking a salary figure and dividing by 2080 hours. That ignores holidays, sick days, business expenses, tax, and the fact that a good share of a working week is admin, sales and unpaid gaps rather than billable work. The rate ends up too low.

## The solution

A small calculator that works backwards from the take-home you want. It adds expenses, grosses up for tax, and divides by the hours you can really bill. It comes as a single-page web app (`index.html`) and as a command line tool (`cli.js`). Both use the same calculation module, `lib.js`.

## Features

- Hourly rate and day rate needed for a yearly take-home target
- Tax treated as a percentage of profit (revenue minus expenses)
- Weeks off, hours per week, days per week and billable share are all inputs
- Table showing how the needed rate moves if your billable share is 40% to 90%
- Reverse calculation in `lib.js` (`calcTakeHome`): take-home for a given rate
- Input validation with readable messages, collected together instead of one at a time

## Install and usage

Needs Node.js 18 or newer. There are no dependencies to install.

Command line:

    cd freelancerate
    node cli.js netIncome=60000 expenses=4000 taxRate=25 weeksOff=6 billablePct=55

Web app: open `index.html` in a browser (it loads `lib.js` from the same folder; no server is needed). Results update as you type.

Exit codes for the CLI: 0 success, 1 invalid values, 2 bad usage.

## Configuration

Inputs (CLI keys are the names in bold):

| Key | Meaning | Default |
|-----|---------|---------|
| **netIncome** | Yearly take-home wanted (required) | none |
| **expenses** | Yearly business expenses | 0 |
| **taxRate** | Tax rate on profit, percent, 0 to 90 | 25 |
| **weeksOff** | Weeks not worked per year, 0 to 51 | 6 |
| **hoursPerWeek** | Working hours per week | 40 |
| **daysPerWeek** | Working days per week | 5 |
| **billablePct** | Share of working hours you can bill, 1 to 100 | 60 |

No environment variables are used.

## Project structure

    lib.js        calculation and validation, no I/O, works in Node and the browser
    cli.js        command line wrapper
    index.html    single-page UI
    test.js       tests (node:test)
    package.json  test script only

## Tests

    cd freelancerate
    node --test test.js

The tests cover defaults, missing and invalid input, boundaries, a hand-checked calculation, a round trip between rate and take-home, money formatting and the CLI exit codes.

## Limitations

- `index.html` was not opened in a browser while building this. Only `lib.js` and the CLI are covered by tests; the page is a thin layer over them.
- Tax is one flat percentage. Real systems have brackets, social contributions, VAT and deductions. Use your own effective rate.
- Only one currency-agnostic number format (comma thousands, dot decimals).
- Expenses are a yearly lump sum; pension, health cover and holiday pay are not modelled separately, so include them in expenses or in the take-home figure.
- A rate is not a price: what clients will pay is a separate question.

## Future improvements

- Tax brackets
- Save and compare scenarios
- Project-based pricing from an estimated number of hours
- Locale-aware number input
