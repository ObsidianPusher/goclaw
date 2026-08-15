import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { MemoryRouter, Route, Routes } from "react-router";
import { I18nextProvider } from "react-i18next";

import i18n from "@/i18n";
import { ChannelsPage } from "./channels-page";

const deleteInstance = vi.fn();

vi.mock("./hooks/use-channels", () => ({
  useChannels: () => ({
    channels: {},
    loading: false,
    refresh: vi.fn(),
  }),
}));

vi.mock("./hooks/use-channel-instances", () => ({
  useChannelInstances: () => ({
    instances: [
      {
        id: "inst-1",
        name: "telegram-sales",
        display_name: "Sales Bot",
        channel_type: "telegram",
        agent_id: "agent-1",
        credentials: {},
        config: {},
        enabled: true,
        is_default: true,
        created_by: "u1",
        created_at: "2026-08-12T00:00:00Z",
        updated_at: "2026-08-12T00:00:00Z",
      },
    ],
    total: 1,
    loading: false,
    refresh: vi.fn(),
    createInstance: vi.fn(),
    updateInstance: vi.fn(),
    deleteInstance,
  }),
}));

vi.mock("@/pages/agents/hooks/use-agents", () => ({
  useAgents: () => ({
    agents: [{ id: "agent-1", display_name: "Support Agent", agent_key: "support-agent" }],
  }),
}));

vi.mock("./hooks/use-channels", () => ({
  useChannels: () => ({
    channels: {},
    loading: false,
    refresh: vi.fn(),
  }),
}));

vi.mock("./channel-wizard-registry", () => ({
  channelsWithAuth: new Set<string>(),
  reauthDialogs: {},
}));

vi.mock("./channel-list-row", () => ({
  ChannelListRow: ({ instance, onDelete }: { instance: { display_name: string }; onDelete?: () => void }) => (
    <div>
      <span>{instance.display_name}</span>
      {onDelete ? <button onClick={onDelete}>open-delete</button> : null}
    </div>
  ),
}));

vi.mock("@/components/shared/page-shell", () => ({
  PageShell: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

vi.mock("@/components/shared/page-header", () => ({
  PageHeader: ({ title, actions }: { title: string; actions?: React.ReactNode }) => (
    <div>
      <h1>{title}</h1>
      {actions}
    </div>
  ),
}));

vi.mock("@/components/shared/empty-state", () => ({
  EmptyState: ({ title }: { title: string }) => <div>{title}</div>,
}));

vi.mock("@/components/shared/loading-skeleton", () => ({
  TableSkeleton: () => <div>loading</div>,
}));

vi.mock("@/components/shared/search-input", () => ({
  SearchInput: ({ value, onChange }: { value: string; onChange: (value: string) => void }) => (
    <input value={value} onChange={(e) => onChange(e.target.value)} />
  ),
}));

vi.mock("@/components/shared/pagination", () => ({
  Pagination: () => null,
}));

vi.mock("@/components/shared/confirm-delete-dialog", () => ({
  ConfirmDeleteDialog: ({
    open,
    onConfirm,
    onOpenChange,
  }: {
    open: boolean;
    onConfirm: () => void;
    onOpenChange: (open: boolean) => void;
  }) =>
    open ? (
      <div>
        <button onClick={() => onOpenChange(false)}>close-delete</button>
        <button onClick={onConfirm}>confirm-delete</button>
      </div>
    ) : null,
}));

vi.mock("./channel-instance-form-dialog", () => ({
  ChannelInstanceFormDialog: () => null,
}));

vi.mock("./channel-detail/channel-detail-page", () => ({
  ChannelDetailPage: () => null,
}));

vi.mock("@/hooks/use-min-loading", () => ({
  useMinLoading: () => false,
}));

vi.mock("@/hooks/use-deferred-loading", () => ({
  useDeferredLoading: () => false,
}));

vi.mock("@/hooks/use-debounced-callback", () => ({
  useDebouncedCallback: (fn: () => void) => fn,
}));

vi.mock("./channels-status-view", () => ({
  getChannelAttentionPriority: () => 0,
  getRenderableChannelStatus: () => null,
}));

describe("ChannelsPage", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    vi.clearAllMocks();
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
  });

  afterEach(() => {
    root.unmount();
    container.remove();
  });

  it("deletes a channel from the list after confirmation", async () => {
    deleteInstance.mockResolvedValue(undefined);

    await act(async () => {
      root.render(
        <I18nextProvider i18n={i18n}>
          <MemoryRouter initialEntries={["/channels"]}>
            <Routes>
              <Route path="/channels" element={<ChannelsPage />} />
            </Routes>
          </MemoryRouter>
        </I18nextProvider>,
      );
    });

    const openDelete = Array.from(container.querySelectorAll("button")).find(
      (button) => button.textContent === "open-delete",
    );
    expect(openDelete).toBeTruthy();

    await act(async () => {
      openDelete?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });

    const confirmDelete = Array.from(container.querySelectorAll("button")).find(
      (button) => button.textContent === "confirm-delete",
    );
    expect(confirmDelete).toBeTruthy();

    await act(async () => {
      confirmDelete?.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });

    expect(deleteInstance).toHaveBeenCalledWith("inst-1");
  });
});
