import "@/styles.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "@/app";
import { startSession } from "@/lib/session";
import { watchClosing } from "@/lib/unsaved";
import { screens } from "@/screens";

const root = document.getElementById("root");
if (!root) throw new Error("index.html không có #root");

watchClosing();
await startSession();
createRoot(root).render(
  <StrictMode>
    <App screens={screens} />
  </StrictMode>,
);
