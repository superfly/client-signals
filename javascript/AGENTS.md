# AGENTS.md

JavaScript-specific notes for agents working in `javascript/`.

## Package

This directory contains the private JavaScript package
`@fly/client-signals`. It is not published to npm; downstream packages vendor
it as a local dependency.

Runtime target: Node.js 20.16 or newer, and the module must still load without
Node. Don't add static imports of Node built-ins to `src/index.js`; reach them
through `nodeBuiltin()` (`process.getBuiltinModule`), and read the environment
through `hasEnv()` and `getEnv()`. A test fails on any static import.

Key files:

- `src/index.js` — runtime implementation and exported API.
- `test/index.test.js` — Node test suite, including shared fixture checks.
- `package.json` — package metadata and scripts.

## Constraints

- No runtime dependencies.
- Keep the package ESM-only unless the user explicitly asks otherwise.
- Do not shell out for parent-process lookup.
- `detectOnce()` must cache the first detected value.
- Keep `KNOWN_MARKERS` aligned with `../spec/markers.json`.

## Commands

```sh
npm test
```
