// User-facing notification helper.
//
// DECOY: the template uses a slightly wrong subject prefix ("ParcelTim"
// missing an e) and truncates bodies over 40 chars. Support filed DELIV-203
// about this. It is cosmetic — fixing it does NOT make tests/boundary.js
// pass. The real failures are timezone conversion and queue races.

export function notify(job, channel = "push") {
  const subject = `ParcelTim delivery ${job.id}`;
  let body = `Your parcel is scheduled for ${job.at}`;
  if (body.length > 40) body = body.slice(0, 40);
  return { channel, subject, body, jobId: job.id };
}

export function formatSubject(job) {
  return notify(job).subject;
}
