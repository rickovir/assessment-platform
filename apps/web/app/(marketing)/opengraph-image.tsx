import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";
import { HERO, LANGUAGES, SITE } from "@/features/marketing/content";

// The share card for links to the landing page (also used for Twitter/X via summary_large_image).
// Built at build time with next/og's bundled Geist; the hero photo is read once and inlined.
export const alt = `${SITE.name}: ${HERO.title}`;
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const photo = await readFile(join(process.cwd(), "public/marketing/photos/hero.jpg"));
const photoSrc = `data:image/jpeg;base64,${photo.toString("base64")}`;

const ROWS = [
  { name: "Rina Wijaya", score: "92%", pass: true },
  { name: "Budi Santoso", score: "84%", pass: true },
  { name: "Dimas Pratama", score: "61%", pass: false },
];

export default function Image() {
  return new ImageResponse(
    (
      <div style={{ position: "relative", display: "flex", width: "100%", height: "100%", background: "#0a0a0a", color: "#fafafa" }}>
        {/* eslint-disable-next-line @next/next/no-img-element -- next/og renders plain <img> */}
        <img src={photoSrc} alt="" width={1200} height={675} style={{ position: "absolute", inset: 0, objectFit: "cover", opacity: 0.55 }} />
        <div
          style={{
            position: "absolute",
            inset: 0,
            display: "flex",
            background: "linear-gradient(90deg, rgba(10,10,10,0.96) 0%, rgba(10,10,10,0.85) 55%, rgba(10,10,10,0.35) 100%)",
          }}
        />
        <div style={{ position: "relative", display: "flex", flexDirection: "column", justifyContent: "space-between", padding: 72, width: "100%" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 16, fontSize: 30 }}>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "center", width: 44, height: 44, borderRadius: 10, background: "#fafafa" }}>
              <div style={{ width: 18, height: 18, borderRadius: 5, background: "#6366f1" }} />
            </div>
            {SITE.name}
          </div>

          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-end", gap: 48 }}>
            <div style={{ display: "flex", flexDirection: "column", gap: 28, maxWidth: 640 }}>
              <div style={{ fontSize: 66, lineHeight: 1.05, letterSpacing: -2 }}>{HERO.title}</div>
              <div style={{ display: "flex", gap: 12, fontSize: 22, color: "#a1a1aa" }}>
                Graded in
                {LANGUAGES.map((l) => (
                  <div key={l} style={{ display: "flex", padding: "2px 14px", border: "1px solid #3f3f46", borderRadius: 999, color: "#e4e4e7" }}>
                    {l}
                  </div>
                ))}
              </div>
            </div>

            <div
              style={{
                display: "flex",
                flexDirection: "column",
                width: 360,
                padding: 20,
                gap: 14,
                borderRadius: 16,
                border: "1px solid #3f3f46",
                background: "rgba(24,24,27,0.92)",
                fontSize: 20,
              }}
            >
              <div style={{ display: "flex", color: "#a1a1aa", fontSize: 17 }}>Backend Engineer – Go · results</div>
              {ROWS.map((r) => (
                <div key={r.name} style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <div style={{ display: "flex" }}>{r.name}</div>
                  <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                    {r.score}
                    <div
                      style={{
                        display: "flex",
                        padding: "2px 10px",
                        borderRadius: 6,
                        fontSize: 16,
                        background: r.pass ? "#16a34a" : "#dc2626",
                        color: "#fff",
                      }}
                    >
                      {r.pass ? "Pass" : "Fail"}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    ),
    size,
  );
}
