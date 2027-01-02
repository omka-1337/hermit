import { useEffect, useState } from "react";
import { errorMessage, isCancelled, MissingRequirement, NexusService } from "../../api";
import { openInBrowser } from "../../screens/BrowserPage";
import { Button, ErrorText } from "../ui";
import { useProfile } from "./ProfileContext";

export type Missing = Record<string, MissingRequirement[]>;

// useMissingRequirements finds the mods that the enabled mods of the profile
// need and it lacks, by the mod in need, again when mods come or go, are
// switched on or off or their warnings are ignored.
export function useMissingRequirements(): Missing {
  const { game, profile } = useProfile();
  const [missing, setMissing] = useState<Missing>({});
  const key = (profile.mods ?? [])
    .filter((m) => !m.separator)
    .map((m) => [m.id, m.enabled, m.source.url, m.version, m.ignoredRequirements].join(" "))
    .sort()
    .join("\n");
  useEffect(() => setMissing({}), [game.id, profile.id]);
  useEffect(() => {
    const call = NexusService.MissingRequirements(game.id, profile.id);
    call.then((found) => setMissing((found ?? {}) as Missing)).catch((err) => !isCancelled(err) && console.error(err));
    return () => {
      call.cancel();
    };
  }, [game.id, profile.id, key]);
  return missing;
}

// shown is how many of the mods one needs are listed before the rest is
// asked for: shops in the game list every mod they sell.
const shown = 5;

// RequirementsNotice warns of mods that need others the profile lacks: those
// with files made for one that is not there, which do not work, are listed at
// once, and those whose authors only say so are when asked for.
export default function RequirementsNotice({ missing }: { missing: Missing }) {
  const { game, profile, applyProfile, setEnabled } = useProfile();
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const [whole, setWhole] = useState<Set<string>>(new Set());

  const inNeed = (profile.mods ?? [])
    .filter((m) => m.enabled && missing[m.id]?.length)
    .map((m) => ({ mod: m, needs: [...missing[m.id]].sort((a, b) => Number(b.certain) - Number(a.certain)) }))
    .sort((a, b) => Number(b.needs[0].certain) - Number(a.needs[0].certain));
  if (inNeed.length === 0) return null;
  const broken = inNeed.filter((n) => n.needs[0].certain);
  const rest = inNeed.length - broken.length;
  const listed = open ? inNeed : broken;

  const attempt = async (action: () => Promise<void>) => {
    setError("");
    try {
      await action();
    } catch (err) {
      setError(errorMessage(err));
    }
  };
  const get = (r: MissingRequirement) =>
    attempt(async () => {
      if (r.disabled) await setEnabled(r.disabled, true);
      else openInBrowser(await NexusService.FilesURL(game.id, r.modId, 0));
    });
  const ignore = (modId: string, needs: MissingRequirement[]) =>
    attempt(async () =>
      applyProfile(
        await NexusService.IgnoreRequirements(
          game.id,
          profile.id,
          modId,
          needs.map((r) => r.modId),
        ),
      ),
    );

  return (
    <div className="mt-3 rounded-md border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-100">
      <div className="flex items-center gap-3">
        <span>
          {broken.length > 0
            ? `${mods(broken.length)} not work without others, which are missing or off in this profile.`
            : `${mods(rest)} not have all the mods their authors list as needed.`}
        </span>
        {rest > 0 && (
          <Button
            variant="ghost"
            className="ml-auto shrink-0"
            aria-expanded={open}
            title={broken.length > 0 ? "Mods whose authors list others as needed; not all of them really are" : undefined}
            onClick={() => setOpen(!open)}
          >
            {open ? "Show less" : broken.length > 0 ? `${rest} more may lack some` : "Show"}
          </Button>
        )}
      </div>
      <ErrorText>{error}</ErrorText>
      {listed.length > 0 && (
        <ul className="mt-1 flex flex-col divide-y divide-amber-500/20">
          {listed.map(({ mod, needs }) => (
            <li key={mod.id} className="flex items-start gap-3 py-2">
              <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                <span className="truncate font-medium">{mod.name}</span>
                <span className="flex flex-wrap items-center gap-1.5">
                  {(whole.has(mod.id) ? needs : needs.slice(0, shown)).map((r) => (
                    <button
                      key={r.modId}
                      title={describe(r)}
                      onClick={() => get(r)}
                      className={`max-w-full truncate rounded border px-2 py-0.5 text-xs ${
                        r.certain
                          ? "border-amber-400 bg-amber-400 font-medium text-zinc-950 hover:bg-amber-300"
                          : "border-amber-500/40 text-amber-200 hover:bg-amber-500/20"
                      }`}
                    >
                      {r.disabled ? `Turn on ${r.name}` : r.name}
                    </button>
                  ))}
                  {needs.length > shown && !whole.has(mod.id) && (
                    <button
                      onClick={() => setWhole(new Set(whole).add(mod.id))}
                      className="px-1 text-xs text-amber-200/80 hover:underline"
                    >
                      and {needs.length - shown} more
                    </button>
                  )}
                </span>
              </div>
              <Button
                variant="ghost"
                className="shrink-0"
                title="Do not warn of these mods for this one again"
                onClick={() => ignore(mod.id, needs)}
              >
                Ignore
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const mods = (n: number) => (n === 1 ? "A mod does" : `${n} mods do`);

function describe(r: MissingRequirement): string {
  const why = r.certain ? "The mod has files made for it and does not work without it." : "The mod's author lists it as needed.";
  return [why, r.notes && `“${r.notes}”`, r.disabled ? "It is installed, but off." : "Opens its files on Nexus Mods."]
    .filter(Boolean)
    .join("\n");
}

// RequirementsMark marks a mod in the list that lacks mods it needs.
export function RequirementsMark({ needs }: { needs?: MissingRequirement[] }) {
  if (!needs?.length) return null;
  const certain = needs.some((r) => r.certain);
  const names = needs.slice(0, 10).map((r) => r.name);
  if (needs.length > names.length) names.push(`${needs.length - names.length} more`);
  const label = `Needs ${names.join(", ")}`;
  return (
    <svg
      viewBox="0 0 24 24"
      role="img"
      aria-label={label}
      className={`h-4 w-4 shrink-0 ${certain ? "text-amber-400" : "text-amber-400/50"}`}
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <title>{label}</title>
      <path d="M12 3 2 20h20L12 3Z" />
      <path d="M12 10v4" />
      <path d="M12 17h.01" />
    </svg>
  );
}
