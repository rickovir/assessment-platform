// The integrity notice candidates read before they start (M8), shared with the marketing page's
// "Fair to candidates" section so the two can never say different things. Change the wording
// only together with the integrity logger (integrity-logger.tsx) and the M8 spec.

export const INTEGRITY_NOTICE_TITLE = "What we record while you answer";

export const INTEGRITY_RECORDED = [
  "When this page is hidden, for example when you switch to another tab or minimise the window.",
  "When the window loses focus while the page stays open, for example when you click another app.",
  "When you paste text: only the number of characters, never the text itself.",
  "The time of each event and the question that was on screen.",
] as const;

export const INTEGRITY_ASSURANCE =
  "We do not use your camera or record your screen. The recruiter for this test sees these events next to your answers. They are signals to review, never an automatic fail. We process this data under Indonesia's Personal Data Protection Law (UU PDP) only to assess this application.";
