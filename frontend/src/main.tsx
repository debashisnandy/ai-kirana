import React from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app";
import "./design/fonts.css";
import "./design/tokens.css";
import "./design/base.css";
// Legacy styles: imported last so they win until each page is rebuilt.
import "./styles/main.scss";
createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
