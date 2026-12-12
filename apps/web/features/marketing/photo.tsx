import Image from "next/image";
import { cn } from "@/lib/utils";

/**
 * A self-hosted Unsplash photo (DESIGN.md §4.4), graded to match the palette. Until a photo is chosen
 * (`photo` is null) it renders a brand-tinted gradient placeholder of the same shape.
 */
export function Photo({
  photo,
  sizes,
  preload = false,
  className,
}: {
  photo: { src: string; alt: string } | null;
  sizes: string;
  preload?: boolean;
  className?: string;
}) {
  if (!photo) {
    return (
      <div
        aria-hidden
        className={cn(
          "absolute inset-0 bg-[radial-gradient(120%_80%_at_20%_10%,color-mix(in_oklch,var(--color-brand)_35%,transparent),transparent_60%),radial-gradient(90%_70%_at_90%_90%,color-mix(in_oklch,var(--color-success)_20%,transparent),transparent_60%)] bg-muted",
          className,
        )}
      />
    );
  }
  return (
    <Image
      src={photo.src}
      alt={photo.alt}
      fill
      sizes={sizes}
      preload={preload}
      className={cn("object-cover saturate-[.85] contrast-[1.05]", className)}
    />
  );
}
