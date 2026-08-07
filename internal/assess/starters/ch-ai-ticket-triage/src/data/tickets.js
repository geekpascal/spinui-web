// The fixture inbox: eight tickets with real flavor — billing anger,
// production outages, calm feature ideas, and a couple of ambiguous ones.

export const TICKETS = [
  {
    id: "T-101",
    subject: "Charged twice this month",
    body: "You charged my card twice for the same subscription. I want a refund for the duplicate charge right away, this is the second time.",
  },
  {
    id: "T-102",
    subject: "App completely down for our whole team",
    body: "Since 9am nobody here can log in — the app is completely down and we have a client demo in two hours. Urgent, this is blocking us.",
  },
  {
    id: "T-103",
    subject: "Idea: dark mode",
    body: "Loving the product so far. Just a suggestion: a dark mode would make late-night triage much easier on the eyes.",
  },
  {
    id: "T-104",
    subject: "Invoice shows wrong VAT amount",
    body: "The VAT line on our latest invoice doesn't match our country's rate. Can someone check the statement and reissue it?",
  },
  {
    id: "T-105",
    subject: "TypeError when uploading a CSV",
    body: "Every CSV upload fails with a TypeError: cannot read properties of undefined. Tried Chrome and Firefox, same crash.",
  },
  {
    id: "T-106",
    subject: "How do I export my data?",
    body: "Quick question — how do I export all of our workspace data? I looked in settings and can't find it.",
  },
  {
    id: "T-107",
    subject: "Password reset email never arrives",
    body: "I've requested a password reset four times and no email shows up. I can't log in to check a payment that went out yesterday.",
  },
  {
    id: "T-108",
    subject: "Slack integration keeps disconnecting",
    body: "The Slack integration disconnects every few hours and alerts stop flowing. Not urgent but pretty annoying for the on-call rotation.",
  },
];
