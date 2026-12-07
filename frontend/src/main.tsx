import React from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app";
import { redirectLegacyHash } from "./app/legacy-redirect";
import "./design/fonts.css";
import "./design/tokens.css";
import "./design/base.css";

redirectLegacyHash();

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
