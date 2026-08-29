# Configuration, DeepSeek, and SQLite Cleanup Design

## Goal

Make database-backed system settings independent of config files, keep DeepSeek request histories valid, and complete the SQLite-only transition.

## Boundaries

- `system_configs` owns settings exposed by System Settings. Config-file apply and patch operations must preserve those values in memory and on disk.
- A DeepSeek tool-call history without provider-issued reasoning must be converted to valid ordinary conversation history before it reaches the wire serializer. Both direct and adapter streaming paths accept `reasoning_content` and `reasoning`.
- The repository ships and tests SQLite only. SQLite stores, migrations, deployment options, dependencies, product-specific text, and stale PG references are removed. Generic secret scrubbing continues to recognize SQLite connection strings.

## Verification

Each code behavior starts with a focused failing Go test. The final checks cover targeted Go tests, SQLite integration tests, formatting, both build tags, vet, and a residual-reference scan.
