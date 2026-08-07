# Glossary

- **ttlMs** — time-to-live in milliseconds, required on every `set`.
- **exact-key delete** — `del(key)` removes only that string key.
- **shared bag** — optional `Map` injected into the shared backend so two
  cache instances see the same entries (still in-process).
