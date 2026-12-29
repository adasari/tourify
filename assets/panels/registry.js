import { DEFAULT_PANEL_BY_TYPE } from "../shared/shared.js";
import { HeroPanel } from "./shared/HeroPanel.js";
import { GalleryPanel } from "./shared/GalleryPanel.js";
import { FaqPanel } from "./shared/FaqPanel.js";
import { InfoPanel } from "./shared/InfoPanel.js";
import { ContactPanel } from "./shared/ContactPanel.js";
import { BoatPackagesPanel } from "./boat/PackagesPanel.js";
import { BoatBookingPanel } from "./boat/BookingPanel.js";
import { EventsPackagesPanel } from "./events/PackagesPanel.js";
import { EventsBookingPanel } from "./events/BookingPanel.js";

export const PANEL_REGISTRY = Object.freeze({
  "shared/hero": HeroPanel,
  "shared/gallery": GalleryPanel,
  "shared/faq": FaqPanel,
  "shared/info": InfoPanel,
  "shared/contact": ContactPanel,
  "boat/packages": BoatPackagesPanel,
  "boat/booking": BoatBookingPanel,
  "events/packages": EventsPackagesPanel,
  "events/booking": EventsBookingPanel
});

export function resolvePanelComponent(section) {
  if (!section || typeof section !== "object") return null;
  const key = String(section.panel || "").trim().toLowerCase();
  if (key && PANEL_REGISTRY[key]) return PANEL_REGISTRY[key];
  const fallbackKey = DEFAULT_PANEL_BY_TYPE[section.type];
  return fallbackKey ? (PANEL_REGISTRY[fallbackKey] || null) : null;
}
