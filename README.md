# DailyProjects

One small project at a time, each one aimed at a real annoyance. Every project lives in its own folder with its own README and tests. `projects.json` is the running log.

| # | Project | What it does | Stack |
|---|---------|--------------|-------|
| 001 | [envcheck](envcheck) | Finds missing env vars by comparing `.env`, `.env.example` and your code | Python |
| 002 | [csv2xlsx](csv2xlsx) | Converts CSV to .xlsx, detecting encoding and delimiter so Excel stops guessing | Python |
| 003 | [sound-timer](sound-timer) | Practice timer that only counts the time you are actually making sound | JavaScript |
| 004 | [bankcsv](bankcsv) | Normalises bank CSV exports, tags spending by your rules, monthly summary | Python |
| 005 | [logfold](logfold) | Folds log lines that differ only by timestamps, ids and numbers into counted patterns | Go |
| 006 | [tzquick](tzquick) | Converts a typed phrase like "friday 5pm London in PT, Tokyo" between time zones, DST aware | JavaScript |
| 007 | [dirdiff](dirdiff) | Compares two folders by content and reports changed, moved and missing files | Rust |
| 008 | [drivecat](drivecat) | Catalogs unplugged drives so you can search and browse them without plugging them in | Python |
| 009 | [srtfix](srtfix) | Shifts, stretches or two-point syncs SRT subtitle timings and checks for overlaps | JavaScript |
| 010 | [awscron](awscron) | Validates AWS EventBridge cron and rate expressions and lists the next run times | JavaScript |
| 011 | [cidrplan](cidrplan) | Checks a list of IPv4 CIDR allocations for overlaps and finds free space and the next free block | Go |
| 012 | [rangespec](rangespec) | Turns phrases like "last quarter" or "4 weeks ago to 2 weeks from now" into exact start and end dates | Python |
| 013 | [permcheck](permcheck) | Finds ssh keys, .env files and cloud credentials that other users can read, and can tighten them | Rust |
| 014 | [portname](portname) | Finds file names that break on Windows, macOS or OneDrive: reserved names, bad characters, case clashes, long paths | TypeScript |
| 015 | [jsonshape](jsonshape) | Summarises the structure of a JSON or NDJSON file: types, optional keys, ranges, examples | Python |
| 016 | [hexfind](hexfind) | Searches binary files for a structure: literal bytes plus integer fields with value constraints | Python |
| 017 | [seqgap](seqgap) | Finds missing, duplicate and out-of-order numbers in invoice or cheque series | Go |
| 018 | [headlinecheck](headlinecheck) | Rule-based clickbait headline scorer: browser extension that dims flagged headlines, plus a CLI | JavaScript |
| 019 | [branchsweep](branchsweep) | Finds local git branches that are merged, squash-merged, orphaned or stale and deletes them only on request | Python |
| 020 | [csv2ics](csv2ics) | Converts a CSV event list or class timetable, with weekly repeats and time zones, into an .ics file for any calendar app | JavaScript |
| 021 | [cronlint](cronlint) | Lints crontab files for schedule errors and the PATH, percent-sign and output pitfalls that make jobs fail silently | Go |
| 022 | [invoiceage](invoiceage) | Aging report and reminder drafts for unpaid invoices from a plain CSV | Python |
| 023 | [contrastfix](contrastfix) | Checks WCAG contrast for many colour pairs and suggests the nearest passing foreground colour | Rust |
| 024 | [settleup](settleup) | Works out who owes whom from a text list of shared expenses, with the fewest payments | JavaScript |
| 025 | [spflint](spflint) | Lints SPF and DMARC DNS records offline: syntax, the 10-lookup limit, risky policies | Python |
| 026 | [linesets](linesets) | Set operations (common, only, diff, at-least-k) on lines across many files, no sorting needed | Go |
| 027 | [todoage](todoage) | Lists TODO/FIXME comments oldest first using git blame, with age filters and a CI exit code | Rust |
| 028 | [gradeneed](gradeneed) | Works out the score needed on pending coursework to reach a target grade, with weights and drop-lowest rules | JavaScript |
| 029 | [mdrefs](mdrefs) | Checks relative links and heading anchors in Markdown files, offline | Python |
| 030 | [datename](datename) | Renames photos and downloads to a date-based name using EXIF, then the file name, then modified time | Go |
| 031 | [robotscheck](robotscheck) | Checks URLs against a robots.txt file using RFC 9309 rules and shows which rule decided each one | Rust |
| 032 | [plainwrite](plainwrite) | Offline readability checker: reading ease, grade level, long, passive and filler-word flags | JavaScript |
| 033 | [loanplan](loanplan) | Loan schedule with extra payments and lump sums, plus refinance break-even month | Python |
| 034 | [harscrub](harscrub) | Redacts cookies, tokens and passwords from HAR files before you share them, offline | Go |
| 035 | [a11yscan](a11yscan) | Offline accessibility checker for static HTML: alt text, labels, headings, link names, lang | Python |
| 036 | [subscan](subscan) | Finds recurring charges and forgotten subscriptions in a bank CSV, with yearly cost and price changes | Rust |
| 037 | [chaptermark](chaptermark) | Turns marker files and rough timestamp lists into YouTube chapter lines and checks the chapter rules | JavaScript |
| 038 | [boilersync](boilersync) | Finds and fixes drift in boilerplate files (CI, editorconfig, lint config) shared across repos | Python |
| 039 | [linkdoctor](linkdoctor) | Finds broken, looping and move-fragile absolute symlinks in a tree and can rewrite them as relative | Go |
| 040 | [bigblobs](bigblobs) | Lists the biggest files in a git repo's whole history, deleted ones included, with who added them | Python |
| 041 | [exitwhy](exitwhy) | Explains exit codes like 137, 127 or 255: signals, shell rules, sysexits and common tools, offline | Rust |
| 042 | [cmdmemo](cmdmemo) | Runs a slow command once and replays its output, exit code included, until a time limit passes | JavaScript |
| 043 | [freeslots](freeslots) | Finds common free time across several .ics calendar exports, with recurring events and time zones | Go |
| 044 | [recipescale](recipescale) | Scales recipe ingredient lists by factor or servings and prints measurable fractions, with optional ml conversion | Python |
| 045 | [hoursum](hoursum) | Adds up time ranges in a plain text time log, per project and per day, with rounding, filters and CSV | Rust |
| 046 | [bookmerge](bookmerge) | Merges bookmark exports from several browsers and removes duplicate URLs, ignoring www, http/https and tracking parameters | JavaScript |
| 047 | [keyaudit](keyaudit) | Audits SSH authorized_keys offline: weak or DSA keys, duplicates, from="*", unrestricted keys | Go |
| 048 | [chartsvg](chartsvg) | Turns a CSV into a standalone SVG line or bar chart with round-number axes, no dependencies | Python |
| 049 | [audiohash](audiohash) | Hashes or compares the audio data inside MP3, FLAC, WAV and M4A files, ignoring tags, and finds duplicates | JavaScript |
| 050 | [pathcheck](pathcheck) | Audits PATH: missing, duplicate, relative and world-writable entries, and commands hidden by an earlier directory | Rust |
| 051 | [sheetdiff](sheetdiff) | Compares two CSV or XLSX files by key column and lists added, removed and changed rows and cells | Python |
| 052 | [aliasbook](aliasbook) | Lists, searches and checks shell aliases and functions across bash, zsh and fish config files, flagging duplicates, shadowed programs and dead targets | Go |
| 053 | [longnames](longnames) | Scans a folder for names and paths that break on Windows, zips or sync: long paths, reserved names, bad characters, trailing dots, case clashes | JavaScript |
| 054 | [portwho](portwho) | Shows which process and project folder is listening on which port, from /proc | Rust |
| 055 | [lockscan](lockscan) | Audits package-lock.json offline for install scripts, git and plain-http sources and missing integrity hashes | Python |
| 056 | [leitner](leitner) | Terminal flashcards from a plain text deck with Leitner box scheduling and saved progress | JavaScript |
| 057 | [hostslint](hostslint) | Checks hosts files for bad IPs, invalid names, duplicates, conflicting mappings and missing localhost | Go |
| 058 | [sshcfglint](sshcfglint) | Lints OpenSSH client configs offline: options shadowed by an earlier Host *, duplicates, unknown keywords, bad identity files, ProxyJump loops | Python |
| 059 | [unseen](unseen) | Finds bidi overrides, zero-width characters, tag characters and other invisible Unicode hidden in source files | Rust |
| 060 | [csvcheck](csvcheck) | Checks CSV files for ragged rows, broken quotes, duplicate headers, bad encoding and mixed line endings, with line numbers | JavaScript |
| 061 | [revplan](revplan) | Builds a day by day revision plan from exams and topic times, with days off and spaced reviews, as text, Markdown or .ics | Go |
| 062 | [cmdfill](cmdfill) | Named shell command templates with defaults, filled from name=value arguments with every value safely quoted | Python |
| 063 | [dupkeys](dupkeys) | Finds duplicate keys in JSON and NDJSON files that parsers silently overwrite, with line, column and path | Rust |
| 064 | [jwtlook](jwtlook) | Decodes JWTs offline and flags alg none, expiry, missing claims, key-injection headers and millisecond timestamps | JavaScript |
| 065 | [vercheck](vercheck) | Checks that the version in package.json, Cargo.toml, pyproject.toml, VERSION, Chart.yaml and `__version__` all agree, optionally against a git tag | Go |
| 066 | [csvstack](csvstack) | Stacks CSV files by column name, filling gaps, with delimiter and encoding detection and an optional source-file column | Python |
| 067 | [freelancerate](freelancerate) | Works out the hourly and day rate a freelancer needs for a take-home target, after tax, expenses, time off and unbillable hours | JavaScript |
| 068 | [archeck](archeck) | Lists a zip, tar or tar.gz without extracting and flags path traversal, escaping links, duplicates, case clashes and missing root folders | Go |
