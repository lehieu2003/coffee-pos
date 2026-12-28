import "@/styles.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { startSession } from "@/platform/session";
import { watchClosing } from "@/platform/unsaved";
import { watchKeyboard } from "@/shared/ui/keyboard";
import { screens } from "./screens";

const root = document.getElementById("root");
if (!root) throw new Error("index.html không có #root");

watchClosing();
watchKeyboard();
await startSession();
createRoot(root).render(
  <StrictMode>
    <App screens={screens} />
  </StrictMode>,
);
