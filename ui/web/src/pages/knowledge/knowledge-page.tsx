import { useSearchParams } from "react-router";
import { useTranslation } from "react-i18next";
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs";
import { PageHeader } from "@/components/shared/page-header";
import { PageShell } from "@/components/shared/page-shell";
import { MemoryPage } from "@/pages/memory/memory-page";
import { VaultPage } from "@/pages/vault/vault-page";
import { KnowledgeGraphPage } from "@/pages/knowledge-graph/knowledge-graph-page";

export function KnowledgePage() {
  const { t } = useTranslation("sidebar");
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") ?? "memory";

  const setTab = (value: string) => {
    const next = new URLSearchParams(params);
    next.set("tab", value);
    setParams(next, { replace: true });
  };

  return (
    <PageShell contentClassName="space-y-6">
      <PageHeader
        title={t("nav.knowledge", "知识")}
        description={t("nav.knowledgeDesc", "统一管理记忆、知识库与知识图谱。")}
      />

      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="memory">{t("nav.memory")}</TabsTrigger>
          <TabsTrigger value="vault">{t("nav.vault")}</TabsTrigger>
          <TabsTrigger value="graph">{t("nav.knowledgeGraph")}</TabsTrigger>
        </TabsList>

        <TabsContent value="memory" className="mt-4">
          <MemoryPage embedded />
        </TabsContent>
        <TabsContent value="vault" className="mt-4">
          <VaultPage embedded />
        </TabsContent>
        <TabsContent value="graph" className="mt-4">
          <KnowledgeGraphPage embedded />
        </TabsContent>
      </Tabs>
    </PageShell>
  );
}
