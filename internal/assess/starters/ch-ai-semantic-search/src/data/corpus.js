// The help-center corpus: 25 articles. This is ground truth for the golden
// query set — edit with extreme care (and never to make a query easier).

export const DOCS = [
  {
    id: "d1",
    title: "How billing cycles work",
    body: "Your subscription renews monthly on the date you first subscribed. Invoices are emailed automatically and available in Settings. Annual plans renew yearly with a 14-day notice email. Prorated charges apply when upgrading mid-cycle.",
  },
  {
    id: "d2",
    title: "Requesting a refund",
    body: "Our refund policy offers a full refund within 14 days of any charge, no questions asked. Contact support with the invoice number. Refunds are returned to the original payment method within five to seven business days.",
  },
  {
    id: "d3",
    title: "Inviting teammates to a workspace",
    body: "Workspace admins can invite teammates from Settings then Members. Invitees receive an email link. Seats are billed per member. You can revoke an invite before it is accepted at any time.",
  },
  {
    id: "d4",
    title: "Troubleshooting sign-in problems",
    body: "If you cannot sign in, first reset your password. For SSO accounts, confirm with your identity provider admin that the integration is active. Clearing cookies resolves most session loops. Check the status page for outages.",
  },
  {
    id: "d5",
    title: "Exporting your data",
    body: "You can export all workspace data as CSV or JSON from Settings then Data. Large exports are prepared in the background and emailed as a download link that expires after 48 hours.",
  },
  {
    id: "d6",
    title: "Setting up two-factor authentication",
    body: "Enable two-factor authentication in Settings then Security using any TOTP app. Recovery codes are shown once, so store them safely. Admins can require 2FA for the whole workspace.",
  },
  {
    id: "d7",
    title: "API rate limits and keys",
    body: "Each API key allows 120 requests per minute. Rate-limited responses return HTTP 429 with a Retry-After header. Create separate keys per environment and rotate them from the developer dashboard.",
  },
  {
    id: "d8",
    title: "Changing your plan",
    body: "Upgrade or downgrade any time from Settings then Plan. Upgrades take effect immediately with a prorated charge. Downgrades apply at the next renewal. Downgrading below your current seat count requires removing members first.",
  },
  {
    id: "d9",
    title: "Notification preferences",
    body: "Control email and in-app notifications per project from your profile. Mentions and assigned tasks always notify by default. Workspace admins can set organization-wide defaults.",
  },
  {
    id: "d10",
    title: "Deleting your account",
    body: "Account deletion is permanent. All personal data is removed within 30 days in line with our privacy policy. Workspace data owned by other members is not affected. Export anything you need first.",
  },
  {
    id: "d11",
    title: "Getting started: your first project",
    body: "The onboarding walkthrough covers creating your first project, choosing a template, and inviting your team. New workspaces start with a sample board so you can explore before importing real work.",
  },
  {
    id: "d12",
    title: "Keyboard shortcuts",
    body: "Press question mark anywhere to open the shortcuts cheat sheet. The command palette runs every action, and g-then-d jumps back to the dashboard. All shortcuts work without a mouse.",
  },
  {
    id: "d13",
    title: "Importing from Trello and Asana",
    body: "The importer migrates boards, lists, and cards from Trello or Asana in one pass. Attachments carry over, assignees are matched by email, and CSV column mapping handles custom exports.",
  },
  {
    id: "d14",
    title: "Webhooks",
    body: "Point an endpoint URL at us and we POST event payloads as they happen. Deliveries retry with exponential backoff for five attempts, and the delivery log shows every response code. Keep your signing secret rotated.",
  },
  {
    id: "d15",
    title: "Mobile app overview",
    body: "The iOS and Android apps sync offline changes when you reconnect. Push notifications mirror your desktop preferences, and home-screen widgets show assigned cards due today.",
  },
  {
    id: "d16",
    title: "Managing guest access",
    body: "Guests see only the boards you share with them, never the whole workspace. Guest access does not consume a billing seat, and invitations can carry an automatic expiry date.",
  },
  {
    id: "d17",
    title: "Custom fields",
    body: "Add text, number, date, or dropdown fields to any board. Custom fields participate in filters, sorting, and saved views, and appear on card backs by default.",
  },
  {
    id: "d18",
    title: "Automations and rules",
    body: "Rules combine a trigger, conditions, and actions: when a card moves, assign a member and set a due date. Scheduled rules run daily, and each workspace gets one thousand rule runs per month.",
  },
  {
    id: "d19",
    title: "Backups and restore",
    body: "We snapshot every workspace daily and keep snapshots for thirty days of retention. Admins can restore a workspace from any snapshot, or download a full backup archive for safekeeping.",
  },
  {
    id: "d20",
    title: "SSO and SAML setup",
    body: "Enterprise workspaces can enforce SAML single sign-on. Upload your identity provider metadata XML, map the email attribute, and optionally enable SCIM provisioning for automatic account creation.",
  },
  {
    id: "d21",
    title: "Performance tuning for large boards",
    body: "Boards over two thousand cards load faster with archiving and pagination. Close stale lists, avoid hundreds of automations on one board, and let indexing finish after a large import.",
  },
  {
    id: "d22",
    title: "Accessibility",
    body: "Every interactive element has a screen-reader label and visible keyboard focus. Contrast meets WCAG AA, motion can be reduced, and the entire app is operable without a pointer.",
  },
  {
    id: "d23",
    title: "Changelog and release notes",
    body: "We ship weekly releases and publish notes every Friday. The version history page lists what changed, and any release can be rolled back by support within 24 hours.",
  },
  {
    id: "d24",
    title: "Audit log for admins",
    body: "The audit log records who did what across the workspace: logins, permission changes, exports, and deletions. Events are retained for one year and can be exported for compliance reviews.",
  },
  {
    id: "d25",
    title: "Billing FAQ",
    body: "We accept major cards and ACH for annual plans. Receipts include your company details and any sales tax. Declined cards retry three times before the subscription pauses.",
  },
];
