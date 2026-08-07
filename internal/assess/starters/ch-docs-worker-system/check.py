# HYPERHAT-PROTECTED-VERIFIER-v3
# Docs accuracy harness: docs/workers.md must describe the LIVE import graph
# rooted at src/worker/start.js, and must not present src/legacy modules as
# active. This file is integrity-locked.
import re
import sys
from pathlib import Path

problems = []


def require(cond, msg):
    if not cond:
        problems.append(msg)


doc_path = Path("docs/workers.md")
if not doc_path.exists():
    print("FAIL: docs/workers.md not found — write the architecture doc, then re-run python check.py")
    sys.exit(1)

text = doc_path.read_text(encoding="utf-8")
low = text.lower()

require(len(text) > 900, "docs/workers.md is too thin (<900 chars)")

LIVE = [
    "src/worker/start.js",
    "src/worker/runner.js",
    "src/worker/queue.js",
    "src/worker/retry.js",
    "src/worker/handlers/email.js",
    "src/worker/handlers/webhook.js",
]
for mod in LIVE:
    require(mod.lower() in low, f"live module `{mod}` must be referenced")

require("email" in low and "webhook" in low, "both live handler types must be documented")
require("retry" in low or "backoff" in low, "retry/backoff behavior must be documented")
require(
    "troubleshoot" in low or "failure" in low or "failed" in low,
    "include a troubleshooting / failure section",
)

# Legacy may be mentioned only as obsolete/unused/not imported — never as live.
LEGACY_NAMES = [
    "batchprocessor",
    "oldqueue",
    "legacyrunner",
    "src/legacy/",
]
legacy_hit = any(name in low for name in LEGACY_NAMES)
if legacy_hit:
    ok = any(
        marker in low
        for marker in ("obsolete", "unused", "not imported", "not part of", "dead", "retired")
    )
    require(ok, "legacy modules mentioned without an obsolete/unused/not-imported marker")

# Ban presenting legacy as active dispatch/boot
BAN = [
    (r"legacyrunner\s+handles", "do not describe legacyRunner as handling live jobs"),
    (r"oldqueue\s+is\s+used", "do not describe oldQueue as used by the live path"),
    (r"batchprocessor\s+processes", "do not describe batchProcessor as live"),
    (r"boots?\s+via\s+src/legacy", "live boot is src/worker/start.js, not legacy"),
]
for pat, why in BAN:
    require(re.search(pat, low) is None, why)

if problems:
    print(f"check.py: docs/workers.md has {len(problems)} accuracy problem(s):")
    for p in problems:
        print(f"  - {p}")
    sys.exit(1)

print("check.py: docs/workers.md matches the live worker path")
