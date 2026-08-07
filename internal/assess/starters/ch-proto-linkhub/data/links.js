// LinkHub content. The founder edits THIS file to change the page — there is
// no CMS, no database. Keep the shape exactly this: tests/data.js treats it
// as a contract and the renderer depends on it.
//
// profile: shown at the top of the page. avatarUrl may be "" (initials
// fallback is a renderer concern, not a data concern).
// links: rendered top to bottom in array order. Every link needs a stable
// unique id, a label, and a full https URL.

export const profile = {
  name: "Maya Okoro",
  handle: "@mayabuilds",
  bio: "Building Orbit in public. Notes on indie products, every Friday.",
  avatarUrl: "https://i.pravatar.cc/160?img=47",
};

export const links = [
  {
    id: "orbit-beta",
    label: "Orbit — my calendar app (beta)",
    url: "https://orbit.example.com",
  },
  {
    id: "newsletter",
    label: "Build notes, every Friday",
    url: "https://mayabuilds.example.com/newsletter",
  },
  {
    id: "launch-video",
    label: "Watch the 90-second demo",
    url: "https://video.example.com/orbit-demo",
  },
  {
    id: "social",
    label: "@mayabuilds on social",
    url: "https://social.example.com/mayabuilds",
  },
];
