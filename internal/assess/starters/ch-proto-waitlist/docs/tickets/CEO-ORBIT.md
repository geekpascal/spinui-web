# CEO-ORBIT — Waitlist must convert tonight

**From:** CEO  
**Due:** Before Product Hunt goes live (morning)

> We announce Orbit tomorrow. I need a waitlist page tonight that actually
> validates emails, doesn't double-count the same person, shows how many
> people are in, and tells them it worked. Silent form clears are not OK.

## Acceptance

1. `validateEmail` rejects empty / `foo@` / `a@@b.com` / spaces; accepts `a@b.co`
2. `store.add` persists under `orbit.waitlist.v1`, skips duplicates
3. Success UI replaces the form (thank / success / confirm copy)
4. Live signup count updates from the store

`node tests/run.js` stays green. `node tests/waitlist.js` goes green.
