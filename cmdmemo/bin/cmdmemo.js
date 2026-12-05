#!/usr/bin/env node
import { main } from '../src/run.js';

process.exitCode = main(process.argv.slice(2));
