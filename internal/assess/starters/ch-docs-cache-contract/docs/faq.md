# FAQ — questions support keeps getting

Answers here were written from memory by whoever picked up the ticket. Treat
them the way you would treat any undated FAQ: as a claim to check, not a
source. `tests/contract.js` is the authority.

**Q: Does `get` refresh the TTL?**
A: I believe so — that was the intent, so hot keys stay warm.

**Q: Can I `del("user:")` to clear a prefix?**
A: I don't think that works, but I've seen it in older code.

**Q: Is the shared backend Redis?**
A: It's called "shared", so I've always assumed it survives a restart.

**Q: What happens if I omit `ttlMs`?**
A: There's a default somewhere. Five minutes, I want to say.
