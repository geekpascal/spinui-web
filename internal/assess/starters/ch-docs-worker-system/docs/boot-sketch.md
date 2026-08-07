# Boot sketch (live path only)

```
src/worker/start.js
  -> queue.js          createQueue / enqueue / claim
  -> runner.js         runOnce / supportedTypes
       -> retry.js     nextDelay
       -> handlers/email.js
       -> handlers/webhook.js
```

Nothing under `src/legacy/` appears on this graph.
