/** Plan + feature fixture. Source of truth for the comparison page. */

export const FEATURES = [
  "Seats",
  "Storage",
  "Support",
  "SSO",
  "Audit log",
  "API access",
  "Custom roles",
  "SLA",
];

export const PLANS = [
  {
    name: "Starter",
    price: 9,
    values: {
      Seats: "1",
      Storage: "5 GB",
      Support: "Email",
      SSO: "—",
      "Audit log": "—",
      "API access": "Read-only",
      "Custom roles": "—",
      SLA: "—",
    },
  },
  {
    name: "Pro",
    price: 29,
    values: {
      Seats: "10",
      Storage: "100 GB",
      Support: "Priority",
      SSO: "SAML",
      "Audit log": "30 days",
      "API access": "Full",
      "Custom roles": "3",
      SLA: "99.9%",
    },
  },
  {
    name: "Enterprise",
    price: 99,
    values: {
      Seats: "Unlimited",
      Storage: "1 TB",
      Support: "Dedicated",
      SSO: "SAML + SCIM",
      "Audit log": "1 year",
      "API access": "Full + webhooks",
      "Custom roles": "Unlimited",
      SLA: "99.99%",
    },
  },
];
