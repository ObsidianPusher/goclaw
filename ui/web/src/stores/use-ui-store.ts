import { create } from "zustand";
import { persist } from "zustand/middleware";
import i18n from "@/i18n";
import { type Language } from "@/lib/constants";

export type Theme = "light" | "dark" | "system";
export const DEFAULT_PAGE_SCALE = 100;
export const MIN_PAGE_SCALE = 80;
export const MAX_PAGE_SCALE = 125;
export const PAGE_SCALE_STEP = 5;

export function clampPageScale(scale: number): number {
  if (!Number.isFinite(scale)) {
    return DEFAULT_PAGE_SCALE;
  }
  return Math.min(MAX_PAGE_SCALE, Math.max(MIN_PAGE_SCALE, Math.round(scale)));
}

interface UiState {
  theme: Theme;
  language: Language;
  timezone: string; // IANA timezone or "auto"
  sidebarCollapsed: boolean;
  mobileSidebarOpen: boolean;
  mobileChatSidebarOpen: boolean;
  pageSize: number; // global pagination page size preference
  pageScale: number; // global UI scale percentage

  setTheme: (theme: Theme) => void;
  setLanguage: (language: Language) => void;
  setTimezone: (tz: string) => void;
  toggleSidebar: () => void;
  setSidebarCollapsed: (collapsed: boolean) => void;
  setMobileSidebarOpen: (open: boolean) => void;
  setMobileChatSidebarOpen: (open: boolean) => void;
  setPageSize: (size: number) => void;
  setPageScale: (scale: number) => void;
}

export const useUiStore = create<UiState>()(
  persist(
    (set, get) => ({
      theme: "dark" as Theme,
      language: (i18n.language as Language) ?? "en",
      timezone: "auto",
      sidebarCollapsed: false,
      mobileSidebarOpen: false,
      mobileChatSidebarOpen: false,
      pageSize: 20,
      pageScale: DEFAULT_PAGE_SCALE,

      setTheme: (theme) => {
        set({ theme });
      },

      setLanguage: (language) => {
        i18n.changeLanguage(language);
        set({ language });
      },

      setTimezone: (tz) => {
        set({ timezone: tz });
      },

      toggleSidebar: () => {
        set({ sidebarCollapsed: !get().sidebarCollapsed });
      },

      setSidebarCollapsed: (collapsed) => {
        set({ sidebarCollapsed: collapsed });
      },

      setMobileSidebarOpen: (open) =>
        set((state) => ({
          mobileSidebarOpen: open,
          // Keep only one mobile drawer active to prevent stacked backdrops.
          mobileChatSidebarOpen: open ? false : state.mobileChatSidebarOpen,
        })),
      setMobileChatSidebarOpen: (open) =>
        set((state) => ({
          mobileChatSidebarOpen: open,
          // Keep only one mobile drawer active to prevent stacked backdrops.
          mobileSidebarOpen: open ? false : state.mobileSidebarOpen,
        })),

      setPageSize: (size) => set({ pageSize: size }),

      setPageScale: (scale) => set({ pageScale: clampPageScale(scale) }),
    }),
    {
      name: "goclaw:ui", // localStorage key
      merge: (persistedState, currentState) => {
        const merged = {
          ...currentState,
          ...(persistedState as Partial<UiState> | undefined),
        };

        return {
          ...merged,
          pageScale: clampPageScale(merged.pageScale ?? DEFAULT_PAGE_SCALE),
        };
      },
      partialize: (state) => ({
        // Persist user preferences — not transient UI state
        theme: state.theme,
        language: state.language,
        timezone: state.timezone,
        sidebarCollapsed: state.sidebarCollapsed,
        pageSize: state.pageSize,
        pageScale: state.pageScale,
      }),
    }
  )
);
