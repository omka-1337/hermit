import { useEffect, useState } from "react";
import { isCancelled, NexusService } from "../../api";
import { useProfile } from "./ProfileContext";

// useThumbnails finds the small pictures of the profile's mods on Nexus Mods,
// by the mods' ids, again when mods come or go.
export function useThumbnails(): Record<string, string> {
  const { game, profile } = useProfile();
  const [pictures, setPictures] = useState<Record<string, string>>({});
  const key = (profile.mods ?? [])
    .filter((m) => m.source.type === "nexus")
    .map((m) => `${m.id} ${m.source.url}`)
    .sort()
    .join("\n");
  useEffect(() => {
    const call = NexusService.Thumbnails(game.id, profile.id);
    call
      .then((found) => setPictures((found ?? {}) as Record<string, string>))
      .catch((err) => !isCancelled(err) && console.error(err));
    return () => {
      call.cancel();
    };
  }, [game.id, profile.id, key]);
  return pictures;
}
