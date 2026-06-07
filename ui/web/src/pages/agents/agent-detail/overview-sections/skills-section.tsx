import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Pin, X, Zap } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { SearchInput } from "@/components/shared/search-input";
import { TableSkeleton } from "@/components/shared/loading-skeleton";
import { useAgentSkills } from "../../hooks/use-agent-skills";
import type { AgentData } from "@/types/agent";

interface SkillsSectionProps {
  agent: AgentData;
  onPatchOtherConfig: (merge: Record<string, unknown>, remove?: string[]) => Promise<void>;
}

const MAX_PINNED = 10;

const visibilityVariant = (v: string) => {
  switch (v) {
    case "public": return "success";
    case "internal": return "secondary";
    default: return "outline";
  }
};

function readPinnedSkills(agent: AgentData): string[] {
  const bag = (agent.other_config ?? {}) as Record<string, unknown>;
  return (bag.pinned_skills as string[]) || [];
}

export function SkillsSection({ agent, onPatchOtherConfig }: SkillsSectionProps) {
  const { t } = useTranslation("agents");
  const { skills, loading, grantSkill, revokeSkill } = useAgentSkills(agent.id);
  const savedPinned = readPinnedSkills(agent);
  const [search, setSearch] = useState("");
  const [toggling, setToggling] = useState<string | null>(null);
  const [pinned, setPinned] = useState<string[]>(savedPinned);
  const [savingPinned, setSavingPinned] = useState(false);

  useEffect(() => {
    setPinned(readPinnedSkills(agent));
  }, [agent.other_config]);

  const filtered = skills
    .filter((s) =>
      s.name.toLowerCase().includes(search.toLowerCase()) ||
      s.slug.toLowerCase().includes(search.toLowerCase()) ||
      s.description.toLowerCase().includes(search.toLowerCase()),
    )
    .sort((a, b) => {
      const rank = (s: typeof a) => s.granted ? 2 : s.is_system ? 1 : 0;
      return rank(a) - rank(b);
    });

  const pinnedDirty = JSON.stringify(pinned) !== JSON.stringify(savedPinned);

  const availableSkills = useMemo(() => {
    const pinnedSet = new Set(pinned);
    return skills
      .filter((s) => s.granted && !pinnedSet.has(s.slug))
      .sort((a, b) => a.name.localeCompare(b.name));
  }, [skills, pinned]);

  const handleToggle = async (skillId: string, granted: boolean) => {
    setToggling(skillId);
    try {
      if (granted) await revokeSkill(skillId);
      else await grantSkill(skillId);
    } finally {
      setToggling(null);
    }
  };

  const addPinned = (slug: string) => {
    if (slug && !pinned.includes(slug) && pinned.length < MAX_PINNED) {
      setPinned([...pinned, slug]);
    }
  };

  const removePinned = (slug: string) => {
    setPinned(pinned.filter((s) => s !== slug));
  };

  const skillName = (slug: string) => {
    const s = skills.find((sk) => sk.slug === slug);
    return s?.name ?? slug;
  };

  const handleSavePinned = async () => {
    setSavingPinned(true);
    try {
      if (pinned.length > 0) {
        await onPatchOtherConfig({ pinned_skills: pinned });
      } else {
        await onPatchOtherConfig({}, ["pinned_skills"]);
      }
    } finally {
      setSavingPinned(false);
    }
  };

  return (
    <section className="space-y-4 rounded-lg border p-3 sm:p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Zap className="h-4 w-4 text-amber-500" />
          <h3 className="text-sm font-medium">{t("detail.skills")}</h3>
          {!loading && (
            <span className="text-xs text-muted-foreground">
              ({skills.filter((s) => s.granted).length}/{skills.length})
            </span>
          )}
        </div>
        <SearchInput
          value={search}
          onChange={setSearch}
          placeholder={t("skills.filterSkills")}
          className="w-40 sm:w-52"
        />
      </div>

      <div className="space-y-2.5 rounded-md border border-dashed p-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Pin className="h-4 w-4 text-orange-500 shrink-0" />
            <h4 className="text-sm font-medium">{t("detail.prompt.pinnedLabel", "Pinned Skills")}</h4>
            <span className="text-xs text-muted-foreground">({pinned.length}/{MAX_PINNED})</span>
          </div>
          {pinnedDirty && (
            <Button size="xs" onClick={handleSavePinned} disabled={savingPinned}>
              {savingPinned ? t("saving", "Saving...") : t("save", "Save")}
            </Button>
          )}
        </div>

        {pinned.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {pinned.map((slug) => (
              <Badge
                key={slug}
                variant="secondary"
                className="cursor-pointer gap-1 pr-1 text-xs hover:bg-destructive/20"
                onClick={() => removePinned(slug)}
              >
                {skillName(slug)}
                <X className="h-3 w-3" />
              </Badge>
            ))}
          </div>
        )}

        {pinned.length < MAX_PINNED && !loading && availableSkills.length > 0 && (
          <Select value="" onValueChange={addPinned}>
            <SelectTrigger className="w-[220px] h-8 text-base md:text-sm">
              <SelectValue placeholder={t("detail.prompt.pinnedPlaceholder", "Add a skill...")} />
            </SelectTrigger>
            <SelectContent>
              {availableSkills.map((s) => (
                <SelectItem key={s.slug} value={s.slug}>
                  {s.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}

        <p className="text-xs-plus text-muted-foreground">
          {t("detail.prompt.pinnedHint", "Pinned skills are always inlined in the system prompt. Others use skill_search.")}
        </p>
      </div>

      {loading && skills.length === 0 ? (
        <TableSkeleton />
      ) : skills.length === 0 ? (
        <p className="px-1 text-xs italic text-muted-foreground">{t("skills.noSkillsAvailable")}</p>
      ) : (
        <div className="max-h-[300px] divide-y overflow-y-auto overscroll-contain rounded-lg border">
          {filtered.map((skill) => (
            <div key={skill.id} className="flex items-center justify-between gap-3 px-3 py-2.5">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5">
                  <span className="truncate text-sm font-medium">{skill.name}</span>
                  <Badge variant={visibilityVariant(skill.visibility)} className="shrink-0 text-2xs">
                    {skill.visibility}
                  </Badge>
                  {skill.is_system && (
                    <Badge variant="outline" className="shrink-0 border-blue-500 text-2xs text-blue-600">
                      {t("skills.system")}
                    </Badge>
                  )}
                  {pinned.includes(skill.slug) && (
                    <Badge variant="outline" className="shrink-0 border-orange-500 text-2xs text-orange-600">
                      {t("detail.prompt.pinnedLabel", "Pinned Skills")}
                    </Badge>
                  )}
                </div>
                {skill.description && (
                  <p className="mt-0.5 truncate text-xs text-muted-foreground">{skill.description}</p>
                )}
              </div>
              {skill.is_system ? (
                <span className="shrink-0 whitespace-nowrap text-xs text-muted-foreground">
                  {t("skills.alwaysAvailable")}
                </span>
              ) : (
                <Switch
                  checked={skill.granted}
                  disabled={toggling === skill.id}
                  onCheckedChange={() => handleToggle(skill.id, skill.granted)}
                />
              )}
            </div>
          ))}
          {filtered.length === 0 && (
            <div className="px-3 py-6 text-center text-xs text-muted-foreground">
              {t("skills.noSkillsMatch")}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
