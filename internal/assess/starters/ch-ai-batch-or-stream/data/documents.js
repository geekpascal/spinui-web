// The fixture corpus: 15 documents of wildly varying size. doc-13 is the
// monster (~80KB, far over any per-call token limit). doc-07 is... unlucky
// (the provider knows why). Labels follow obvious content rules.

const big = (
  "This archive export contains the full quarterly operational history of the workspace. " +
  "It covers billing ledgers, incident timelines, and general announcements in exhaustive detail. "
).repeat(435); // ~80KB => ~20000 tokens: unlabelable in one provider call

export const DOCUMENTS = [
  {
    id: "doc-01",
    text: "Quarterly invoice summary for the workspace plan. The invoice total reflects the annual subscription plus two prorated seat upgrades charged in March.",
  },
  {
    id: "doc-02",
    text: "Postmortem for the April outage: the API gateway was down for 42 minutes after a bad deploy. The incident was declared at 14:05 and resolved by rollback. Customers saw elevated error rates during the window.",
  },
  {
    id: "doc-03",
    text: "Team offsite notes: brainstorm on onboarding improvements, a workshop on writing better help docs, and a planning session for the next two quarters of roadmap work.",
  },
  {
    id: "doc-04",
    text: "Refund request thread: the customer was charged after cancelling inside the trial window and would like the payment returned to the original card.",
  },
  {
    id: "doc-05",
    text: "Status page copy for the degraded performance event on the EU cluster. Errors are elevated for a subset of workspaces; engineers are investigating the root cause.",
  },
  {
    id: "doc-06",
    text: "Community newsletter draft: highlights from the user conference, a spotlight on community-built templates, and a preview of features shipping next month.",
  },
  {
    id: "doc-07",
    text: "Billing dispute escalation: the customer claims a duplicate charge on their corporate card and wants the second payment reversed. The invoice IDs differ by one digit, which suggests a double submission.",
  },
  {
    id: "doc-08",
    text: "Incident review notes for the login outage: SSO callbacks were failing with a config error after a certificate rotation. The incident affected enterprise sign-in for about an hour.",
  },
  {
    id: "doc-09",
    text: "Hiring plan for the support team: three new advocates in Q3, updated rubric for the practical exercise, and a revamped onboarding checklist for the first two weeks.",
  },
  {
    id: "doc-10",
    text: "Payment methods policy update: we now accept ACH for annual plans over a certain size, and receipts will itemize sales tax separately going forward.",
  },
  {
    id: "doc-11",
    text: "Error budget report: last month's availability came in at 99.91%, consuming most of the budget. Two small error spikes and one brief outage accounted for the burn.",
  },
  {
    id: "doc-12",
    text: "Marketing site refresh: new homepage copy, updated customer logos, and a reworked comparison page. Launch is coordinated with the brand team for early next quarter.",
  },
  {
    id: "doc-13",
    text: big,
  },
  {
    id: "doc-14",
    text: "Chargeback playbook: how to respond when a customer disputes a payment with their bank, what evidence the invoice trail provides, and when to escalate to the payments team.",
  },
  {
    id: "doc-15",
    text: "Internal handbook section on remote work: core hours, meeting norms, equipment stipends, and guidance for timezone-heavy collaboration across the company.",
  },
];
