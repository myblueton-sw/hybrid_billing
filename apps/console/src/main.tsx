import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./app/App";
import { ServiceRoot, serviceMode } from "./service/Service";
import { installFocusKeeper } from "./shared/focus-keeper";
import "@fontsource/ibm-plex-sans/400.css";
import "@fontsource/ibm-plex-sans/600.css";
import "@fontsource/ibm-plex-sans/700.css";
import "@fontsource/ibm-plex-sans-kr/400.css";
import "@fontsource/ibm-plex-sans-kr/600.css";
import "@fontsource/ibm-plex-sans-kr/700.css";
import "@fontsource/ibm-plex-sans-arabic/400.css";
import "@fontsource/ibm-plex-sans-arabic/600.css";
import "@fontsource/ibm-plex-sans-arabic/700.css";
import "@fontsource/ibm-plex-mono/400.css";
import "../../../packages/design-system/styles/tokens.css";
import "../../../packages/design-system/styles/console.css";
import "../../../packages/design-system/styles/semantic.css";
import "../../../packages/design-system/styles/visual.css";
import "./shared/styles.css";
import "./shared/controls/controls.css";
import "./shared/table/table.css";
import "./shared/boxes.css";
import "./shared/screen-layout.css";
import "./app/header.css";
import "./app/entry.css";
import "./modules/operations/pages/overview/commercial.css";
import "./shared/visual.css";
import "./shared/workspace.css";
import "./shared/workflows.css";
import "./app/task-surfaces.css";
import "./app/studio.css";
import "./app/console-surfaces.css";
import "./app/operations.css";
import "./shared/print.css";
installFocusKeeper(document);
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {serviceMode(location) ? <ServiceRoot app={<App />} /> : <App />}
  </StrictMode>,
);
