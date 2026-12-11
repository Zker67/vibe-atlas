import { useAtlas } from "@/state/atlas";
import { wallpaperShown } from "@/lib/look";

/**
 * The user's picture behind the main window, placed, blurred and faded as
 * they set. The frosted glass and the other CSS effects key on
 * html[data-wallpaper], which the main window sets while it shows.
 */
export default function WallpaperLayer() {
  const wallpaper = useAtlas((s) => s.settings?.wallpaper);
  if (!wallpaper || !wallpaperShown(wallpaper)) return null;
  const { blur, opacity, scale, x, y } = wallpaper.look;
  return (
    <div
      aria-hidden
      data-wallpaper-layer=""
      className="pointer-events-none fixed inset-0 -z-10 bg-no-repeat"
      style={{
        backgroundImage: `url("${wallpaper.url}")`,
        backgroundSize: scale === 0 ? "cover" : `${scale}%`,
        backgroundPosition: `${x}% ${y}%`,
        opacity: opacity / 100,
        filter: blur ? `blur(${blur}px)` : undefined,
        // A blur fades the edges in: grow a little to hide them.
        transform: blur ? "scale(1.05)" : undefined,
      }}
    />
  );
}
