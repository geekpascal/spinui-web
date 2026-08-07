// OBSOLETE. Former batch fan-out processor. Zero imports from src/worker/.
// Looks maintained on purpose — documenting it as live fails check.py.

export function processBatch(jobs) {
  return jobs.map((j) => ({ ...j, status: "batched-legacy" }));
}

export const LEGACY_BATCH_SIZE = 500;
