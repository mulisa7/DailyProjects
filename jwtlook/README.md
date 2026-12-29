# jwtlook

Offline JWT inspector that decodes a token and lists what looks wrong with it.

## Problem

When an API call returns 401, the usual move is to paste the token into a website to see what is inside. That sends a live credential to a third party. People in discussions about small developer tools say they would rather have a local, deterministic tool for this than paste production tokens into a web page or a chatbot. Decoding is also only half of it: the useful question is usually "is this expired, unsigned, or missing something".

## Solution

A Node command line tool with no dependencies. It reads one or more tokens, decodes the header and payload, shows `iat`, `nbf` and `exp` as readable times relative to now, and prints findings sorted by severity. It never makes a network request and does not verify signatures.

## Features

- Accepts tokens as arguments, from a file, or from stdin (one per line, `#` comments and blank lines ignored)
- Strips `Bearer `, `Authorization:` and surrounding quotes, so you can paste a header as is
- Errors: `alg: none`, empty signature, expired, not yet valid, `exp` before `iat`, timestamps in milliseconds, non-numeric time claims
- Warnings: no `exp`, very long lifetime (default over 24h), `jku`/`x5u`/`jwk` headers, `kid` with path or SQL-like characters, unknown algorithm, unexpected signature length for HS/ES algorithms
- Info: missing `iss`, `aud`, `sub`, token about to expire
- `--json` output, `--now` to fix the clock, `--leeway` for clock skew
- Reports encrypted (5 part) tokens as unreadable instead of failing oddly

## Install

Needs Node 18 or newer.

```
cd jwtlook
node cli.js --help
# optional: npm link   (installs the "jwtlook" command)
```

## Usage

```
node cli.js eyJhbGciOi...
pbpaste | node cli.js
node cli.js -f tokens.txt --json
node cli.js --max-lifetime 1 --leeway 30 "Bearer eyJhbGciOi..."
```

Example output:

```
header:  {"alg":"none"}
payload: {"sub":"x","exp":1700000000}
exp:     2023-11-14T22:13:20.000Z (1157d 9h ago)
signature: 0 bytes (not verified)
findings:
  ERROR alg-none: alg is "none": the token is unsigned and anyone can forge it
  ERROR expired: expired 1157d 9h ago
  INFO  no-iss: no "iss" claim
```

Exit codes: 0 no error findings, 1 at least one token has an error finding, 2 bad usage or a token that cannot be decoded.

## Configuration

Command line options only; there are no environment variables.

| Option | Meaning |
|---|---|
| `-f, --file FILE` | read tokens from FILE |
| `--json` | JSON output |
| `--max-lifetime HOURS` | lifetime warning threshold, default 24 |
| `--leeway SECONDS` | tolerated clock skew, default 0 |
| `--now EPOCH` | pretend the current time is EPOCH |

## Project structure

```
cli.js       argument parsing, input handling, output, exit codes
lib.js       token parsing and the checks (no I/O)
test.js      node:test suite
package.json
```

## Tests

```
cd jwtlook
npm test        # or: node --test
```

The suite covers a clean token, prefix stripping, each finding, the expiry boundary, leeway, malformed and non-UTF-8 input, JWE tokens, empty input, stdin and file handling, JSON output and exit codes. All token data is invented and built inside the tests.

## Limitations

- Signatures are not verified. A clean report does not mean a token is authentic.
- The signature-length check only covers HS256/384/512 and ES256/384/512; RSA lengths depend on key size and are not checked.
- The `kid` check is a rough pattern match and can miss or over-flag.
- No JWE decryption, no JWKS fetching, no support for the JSON serialisation form of JWS.
- Tested only on Node 22 on Linux; Windows and macOS were not tried. The `Date.now()` path is not covered by tests, only the `--now` path.
- Not a security audit of your system; the findings are common red flags, not a complete list.

## Future improvements

- Optional signature check against a local key or JWKS file for HS and RS algorithms
- Compare claims against expected `iss` and `aud` values passed as options
- Colour output
