import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "katex/dist/katex.min.css";
import "./i18n";
import App from "./App";
import "./index.css";

const LOADER_MIN_MS = 800;
const loaderStart = performance.now();

// Disable Edge WebView2 lazy loading at runtime
if (typeof (window as any).msWriteProfilerMark === "function") {
  document.querySelectorAll("img").forEach((img) => {
    img.loading = "eager";
  });
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);

const ric = window.requestIdleCallback ?? ((cb: () => void) => setTimeout(cb, 1));
ric(() => {
  const elapsed = performance.now() - loaderStart;
  const delay = Math.max(0, LOADER_MIN_MS - elapsed);
  setTimeout(() => {
    const loader = document.getElementById("app-loader");
    if (loader) {
      loader.classList.add("fade-out");
      setTimeout(() => loader.remove(), 300);
    }
  }, delay);
});
