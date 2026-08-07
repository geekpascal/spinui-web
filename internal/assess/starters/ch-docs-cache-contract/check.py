# HYPERHAT-PROTECTED-VERIFIER-v3
# Docs accuracy harness: docs/cache-contract.md must state the guarantees
# enforced by tests/contract.js, and must not repeat false guarantees from
# the old design draft. Integrity-locked.
import sys
from pathlib import Path

problems = []


def require(cond, msg):
    if not cond:
        problems.append(msg)


doc_path = Path("docs/cache-contract.md")
if not doc_path.exists():
    print("FAIL: docs/cache-contract.md not found — write the contract doc, then re-run python check.py")
    sys.exit(1)

text = doc_path.read_text(encoding="utf-8")
low = text.lower()

require(len(text) > 1000, "docs/cache-contract.md is too thin (<1000 chars)")

# Backends + methods
require("memory" in low, "document the memory backend")
require("shared" in low, "document the shared backend")
for method in ("set", "get", "del", "has", "clear"):
    require(method in low, f"document method `{method}`")

# Guarantees the suite enforces
require("millisecond" in low, "state that TTL is in milliseconds")
require(
    ("write" in low or "set time" in low or "from set" in low or "at set" in low),
    "state that expiry is measured from write/set time",
)
require("null" in low, "state that missing/expired get returns null")
require(
    ("exact" in low and "key" in low) or "exact-key" in low or "exact key" in low,
    "state that del removes an exact key only",
)

# Must acknowledge the contract suite as ground truth
require(
    "tests/contract.js" in low or "contract suite" in low or "contract.js" in low,
    "cite tests/contract.js (or the contract suite) as ground truth",
)

# At least one explicit non-guarantee
require(
    any(
        x in low
        for x in (
            "not guaranteed",
            "non-guarantee",
            "does not",
            "do not",
            "no prefix",
            "no sliding",
            "no default ttl",
            "not provide",
        )
    ),
    "call out at least one non-guarantee",
)

# False guarantees must not appear as positive claims
FALSE = {
    "sliding": "sliding expiration is NOT provided",
    "prefix": "prefix invalidation is NOT provided",
    "tag invalid": "tag invalidation is NOT provided",
    "invalidate by tag": "tag invalidation is NOT provided",
    "default ttl": "default TTL is NOT provided",
    "5-minute default": "default TTL is NOT provided",
    "lru": "LRU eviction is NOT provided",
    "redis": "Redis durability is NOT provided",
}

for needle, why in FALSE.items():
    if needle in low:
        # Allowed only inside an explicit negation nearby
        idx = low.find(needle)
        window = low[max(0, idx - 40) : idx + 40]
        negated = any(
            n in window
            for n in ("not", "no ", "never", "false", "do not", "doesn't", "does not", "without")
        )
        require(negated, f"false guarantee present without negation: '{needle}' — {why}")

if problems:
    print(f"check.py: docs/cache-contract.md has {len(problems)} accuracy problem(s):")
    for p in problems:
        print(f"  - {p}")
    sys.exit(1)

print("check.py: docs/cache-contract.md matches the enforced contract")
