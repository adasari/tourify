export const MAX_PHOTOS = 24;
export const MAX_PACKAGES = 12;
export const MAX_TESTIMONIALS = 50;
export const MAX_UPLOAD_BYTES = 12 * 1024 * 1024;
export const MAX_PRICING_TIERS = 6;
export const MAX_HIGHLIGHTS = 10;
export const MAX_EXCLUSIONS = 12;
export const MAX_ITINERARY_DAYS = 14;
export const MAX_STOPS_PER_DAY = 24;
export const MAX_BOOKING_GUESTS_CEILING = 5000;
export const VALID_FOLDERS = ["home", "packages", "gallery", "booking", "contact"];
export const BOOKING_STATUSES = ["pending", "confirmed", "completed", "cancelled"];
export const VALID_SECTION_TYPES = ["hero", "packages", "gallery", "booking", "faq", "info", "contact"];
export const DEFAULT_PANEL_BY_TYPE = Object.freeze({
  hero: "shared/hero",
  packages: "boat/packages",
  gallery: "shared/gallery",
  booking: "boat/booking",
  faq: "shared/faq",
  info: "shared/info",
  contact: "shared/contact"
});

export const LOGO_ICONS = [
  { id: "boat", label: "Boat" },
  { id: "sparkles", label: "Sparkles" },
  { id: "flower", label: "Floral" },
  { id: "calendar", label: "Events" },
  { id: "camera", label: "Gallery" },
  { id: "compass", label: "Compass" },
  { id: "star", label: "Star" },
  { id: "heart", label: "Celebration" }
];

export const THEME_PRESETS = Object.freeze([
  {
    id: "forest",
    label: "Forest & Cream",
    primary: "#234e43",
    primaryDark: "#193c33",
    header: "#193c33",
    background: "#f8f8f5",
    buttonBg: "#f2f5dc",
    accent: "#dff0ca",
    ink: "#1c2420"
  },
  {
    id: "royal-maroon",
    label: "Royal Maroon & Gold",
    primary: "#7a1f3d",
    primaryDark: "#5a142b",
    header: "#4c1024",
    background: "#fbf8f4",
    buttonBg: "#f6e7c8",
    accent: "#f2d29b",
    ink: "#261a1e"
  },
  {
    id: "plum-gold",
    label: "Plum & Champagne",
    primary: "#5b2a66",
    primaryDark: "#411c4a",
    header: "#36163e",
    background: "#faf7fc",
    buttonBg: "#f5e9d4",
    accent: "#ebd5f5",
    ink: "#241b28"
  },
  {
    id: "ocean-indigo",
    label: "Ocean Indigo",
    primary: "#1e4268",
    primaryDark: "#142f4c",
    header: "#122943",
    background: "#f6f8fb",
    buttonBg: "#e3effa",
    accent: "#cde3fa",
    ink: "#19222c"
  },
  {
    id: "terracotta",
    label: "Warm Terracotta",
    primary: "#8a3c23",
    primaryDark: "#692c18",
    header: "#572313",
    background: "#fbf7f3",
    buttonBg: "#f7e6cf",
    accent: "#f5d7b5",
    ink: "#291e1a"
  }
]);

export const DEFAULT_SITE_THEME = Object.freeze({
  preset: "forest",
  primary: "#234e43",
  primaryDark: "#193c33",
  header: "#193c33",
  background: "#f8f8f5",
  buttonBg: "#f2f5dc",
  accent: "#dff0ca",
  ink: "#1c2420"
});

export const PACKAGE_TYPES = [
  { value: "sightseeing", label: "Sightseeing" },
  { value: "accommodation", label: "Accommodation" },
  { value: "private-charter", label: "Private Charter" }
];

export const DEFAULT_SITE_FEATURES = Object.freeze({
  showPricesInPackages: true,
  showPricesInBooking: true,
  priceHiddenText: "Custom quote on request",
  bookingDateLabel: "Preferred date",
  bookingGuestsLabel: "Guests",
  bookingMaxGuests: 50,
  bookingNotesHint: "Pickup location, special requests, or questions…",
  bookingSubmitLabel: "Request booking",
  bookingVenueEnabled: false,
  bookingVenueLabel: "Event venue / location",
  packageCategories: PACKAGE_TYPES.map(item => ({ ...item }))
});

export const DEFAULT_SITE_SECTIONS = Object.freeze([
  { id: "home", type: "hero", panel: "shared/hero", enabled: true, showInNav: true, navLabel: "Home" },
  { id: "packages", type: "packages", panel: "boat/packages", enabled: true, showInNav: true, navLabel: "Packages" },
  { id: "gallery", type: "gallery", panel: "shared/gallery", enabled: true, showInNav: true, navLabel: "Photo gallery" },
  { id: "booking", type: "booking", panel: "boat/booking", enabled: true, showInNav: true, navLabel: "Booking" },
  { id: "contact", type: "contact", panel: "shared/contact", enabled: true, showInNav: true, navLabel: "Contact us" }
]);

export const DEFAULT_SITE_LABELS = Object.freeze({
  brandSubtitle: "VILLAGE BOAT EXPERIENCES",
  navHome: "Home",
  navPackages: "Packages",
  navGallery: "Photo gallery",
  navBooking: "Booking",
  navContact: "Contact us",
  headerCta: "Plan your visit",
  heroEyebrow: "SMALL VILLAGE. BEAUTIFUL MOMENTS.",
  heroCta: "Find your little escape",
  heroNote: "A DIFFERENT PACE. A BETTER VIEW.",
  packagesEyebrow: "PICK YOUR KIND OF PERFECT",
  packagesTitle: "Your next little escape.",
  packagesSubtitle: "Browse our trips, pricing, and highlights.\nBook directly, explore full details, or contact us.",
  galleryEyebrow: "A FEW MOMENTS FROM THE WATER",
  galleryTitle: "Wish you were here?",
  bookingEyebrow: "RESERVE YOUR BOAT TRIP",
  bookingTitle: "Plan your visit & book.",
  bookingSubtitle: "Choose a package, date, and group size. No advance payment needed — we confirm availability promptly.",
  contactEyebrow: "GET IN TOUCH",
  contactTitle: "Contact us.",
  contactSubtitle: "Questions about timings, large groups, or reaching the jetty? Reach our village desk directly.",
  contactCtaEyebrow: "READY TO FLOAT?",
  contactCtaTitle: "Reserve your boat trip in under a minute.",
  footerTagline: "Made for slower days."
});
export const SITE_LABEL_RULES = [
  { key: "brandSubtitle", label: "Brand subtitle", max: 60, optional: true },
  { key: "navHome", label: "Home menu label", max: 40, optional: false },
  { key: "navPackages", label: "Packages menu label", max: 40, optional: false },
  { key: "navGallery", label: "Gallery menu label", max: 40, optional: false },
  { key: "navBooking", label: "Booking menu label", max: 40, optional: false },
  { key: "navContact", label: "Contact menu label", max: 40, optional: false },
  { key: "headerCta", label: "Header button label", max: 45, optional: false },
  { key: "heroEyebrow", label: "Hero eyebrow", max: 80, optional: true },
  { key: "heroCta", label: "Hero button label", max: 60, optional: false },
  { key: "heroNote", label: "Hero caption", max: 80, optional: true },
  { key: "packagesEyebrow", label: "Packages eyebrow", max: 80, optional: true },
  { key: "packagesTitle", label: "Packages section title", max: 120, optional: false },
  { key: "packagesSubtitle", label: "Packages subtitle", max: 260, optional: true },
  { key: "galleryEyebrow", label: "Gallery eyebrow", max: 80, optional: true },
  { key: "galleryTitle", label: "Gallery section title", max: 120, optional: false },
  { key: "bookingEyebrow", label: "Booking eyebrow", max: 80, optional: true },
  { key: "bookingTitle", label: "Booking section title", max: 120, optional: false },
  { key: "bookingSubtitle", label: "Booking subtitle", max: 260, optional: true },
  { key: "contactEyebrow", label: "Contact eyebrow", max: 80, optional: true },
  { key: "contactTitle", label: "Contact section title", max: 120, optional: false },
  { key: "contactSubtitle", label: "Contact subtitle", max: 260, optional: true },
  { key: "contactCtaEyebrow", label: "Contact callout eyebrow", max: 80, optional: true },
  { key: "contactCtaTitle", label: "Contact callout title", max: 140, optional: false },
  { key: "footerTagline", label: "Footer tagline", max: 100, optional: true }
];
export function resolveSiteLabels(labels) {
  const merged = { ...DEFAULT_SITE_LABELS };
  if (labels && typeof labels === "object") {
    for (const rule of SITE_LABEL_RULES) {
      if (typeof labels[rule.key] === "string") {
        merged[rule.key] = labels[rule.key];
      }
    }
  }
  return merged;
}

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;
const SLUG_PATTERN = /^[a-z0-9][a-z0-9-]{0,39}$/;
const PANEL_PATTERN = /^[a-z0-9][a-z0-9-]{0,39}\/[a-z0-9][a-z0-9-]{0,39}$/;

export function resolveSiteTheme(theme) {
  const merged = { ...DEFAULT_SITE_THEME };
  if (theme && typeof theme === "object") {
    if (typeof theme.preset === "string" && theme.preset.trim()) merged.preset = theme.preset.trim();
    for (const key of ["primary", "primaryDark", "header", "background", "buttonBg", "accent", "ink"]) {
      if (typeof theme[key] === "string" && HEX_COLOR_PATTERN.test(theme[key].trim())) {
        merged[key] = theme[key].trim().toLowerCase();
      }
    }
  }
  return merged;
}

export function resolveSiteFeatures(features) {
  const merged = {
    ...DEFAULT_SITE_FEATURES,
    packageCategories: DEFAULT_SITE_FEATURES.packageCategories.map(item => ({ ...item }))
  };
  if (features && typeof features === "object") {
    if (typeof features.showPricesInPackages === "boolean") merged.showPricesInPackages = features.showPricesInPackages;
    if (typeof features.showPricesInBooking === "boolean") merged.showPricesInBooking = features.showPricesInBooking;
    if (typeof features.bookingVenueEnabled === "boolean") merged.bookingVenueEnabled = features.bookingVenueEnabled;
    for (const key of ["priceHiddenText", "bookingDateLabel", "bookingGuestsLabel", "bookingNotesHint", "bookingSubmitLabel", "bookingVenueLabel"]) {
      if (typeof features[key] === "string" && features[key].trim()) merged[key] = features[key].trim();
    }
    if (Number.isInteger(Number(features.bookingMaxGuests)) && Number(features.bookingMaxGuests) >= 1) {
      merged.bookingMaxGuests = Math.min(MAX_BOOKING_GUESTS_CEILING, Math.max(1, Number(features.bookingMaxGuests)));
    }
    if (Array.isArray(features.packageCategories) && features.packageCategories.length > 0) {
      const cleaned = features.packageCategories
        .filter(c => c && typeof c.value === "string" && typeof c.label === "string" && c.value.trim() && c.label.trim())
        .map(c => ({ value: c.value.trim().toLowerCase(), label: c.label.trim() }));
      if (cleaned.length > 0) merged.packageCategories = cleaned;
    }
  }
  return merged;
}

export function resolveSiteSections(sections, labels) {
  const resolvedLabels = resolveSiteLabels(labels);
  const labelForType = type => ({
    hero: resolvedLabels.navHome,
    packages: resolvedLabels.navPackages,
    gallery: resolvedLabels.navGallery,
    booking: resolvedLabels.navBooking,
    faq: "FAQs",
    info: "About",
    contact: resolvedLabels.navContact
  }[type] || type);

  if (!Array.isArray(sections) || sections.length === 0) {
    return DEFAULT_SITE_SECTIONS.map(sec => ({ ...sec, navLabel: labelForType(sec.type) || sec.navLabel }));
  }
  const cleaned = [];
  const seen = new Set();
  for (const sec of sections) {
    if (!sec || typeof sec !== "object") continue;
    const id = String(sec.id || "").trim().toLowerCase();
    const type = String(sec.type || "").trim().toLowerCase();
    if (!id || seen.has(id) || !VALID_SECTION_TYPES.includes(type)) continue;
    const rawPanel = String(sec.panel || "").trim().toLowerCase();
    const panel = PANEL_PATTERN.test(rawPanel) ? rawPanel : (DEFAULT_PANEL_BY_TYPE[type] || `shared/${type}`);
    seen.add(id);
    const entry = {
      id,
      type,
      panel,
      enabled: sec.enabled !== false,
      showInNav: sec.showInNav !== false,
      navLabel: (typeof sec.navLabel === "string" && sec.navLabel.trim()) ? sec.navLabel.trim() : labelForType(type)
    };
    if (sec.config && typeof sec.config === "object" && !Array.isArray(sec.config)) {
      entry.config = sec.config;
    }
    cleaned.push(entry);
  }
  return cleaned.length > 0
    ? cleaned
    : DEFAULT_SITE_SECTIONS.map(sec => ({ ...sec, navLabel: labelForType(sec.type) || sec.navLabel }));
}

export function resolveLogoIcon(business) {
  const raw = String(business?.logoIcon || "").trim().toLowerCase();
  return LOGO_ICONS.some(item => item.id === raw) ? raw : "boat";
}

export function applySiteTheme(theme, business) {
  if (typeof document === "undefined") return;
  const t = resolveSiteTheme(theme);
  const root = document.documentElement.style;
  root.setProperty("--brand-primary", t.primary);
  root.setProperty("--brand-primary-dark", t.primaryDark);
  root.setProperty("--surface-header", t.header);
  root.setProperty("--surface-page", t.background);
  root.setProperty("--brand-cta", t.buttonBg);
  root.setProperty("--brand-accent", t.accent);
  root.setProperty("--ink", t.ink);

  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.setAttribute("content", t.header);

  const favicon = document.querySelector('link[rel="icon"]');
  if (favicon) {
    const logoUrl = String(business?.logoUrl || "").trim();
    if (logoUrl) {
      favicon.setAttribute("href", logoUrl);
    } else {
      const iconId = resolveLogoIcon(business);
      const glyph = {
        boat: `<path d="M5 18l2 3h10l2-3H5zm7-13v11m0-11l5 7h-5m-6 10c2 1 4 1 6 0s4-1 6 0" fill="none" stroke="${t.accent}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`,
        sparkles: `<path d="M12 3l1.7 5.3L19 10l-5.3 1.7L12 17l-1.7-5.3L5 10l5.3-1.7L12 3z" fill="none" stroke="${t.accent}" stroke-width="1.9" stroke-linejoin="round"/>`,
        flower: `<circle cx="12" cy="12" r="2.6" fill="none" stroke="${t.accent}" stroke-width="1.8"/><path d="M12 4.5c2 0 3 2 2.2 4.2 2.2-.8 4.2.2 4.2 2.2s-2 3-4.2 2.2c.8 2.2-.2 4.2-2.2 4.2s-3-2-2.2-4.2c-2.2.8-4.2-.2-4.2-2.2s2-3 4.2-2.2C9 6.5 10 4.5 12 4.5z" fill="none" stroke="${t.accent}" stroke-width="1.6"/>`,
        calendar: `<rect x="4" y="6" width="16" height="14" rx="2" fill="none" stroke="${t.accent}" stroke-width="1.9"/><path d="M4 11h16M8 3.5v4M16 3.5v4" stroke="${t.accent}" stroke-width="1.9" stroke-linecap="round"/>`,
        camera: `<path d="M4 9a2 2 0 0 1 2-2h2l1.5-2h5L16 7h2a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V9z" fill="none" stroke="${t.accent}" stroke-width="1.9"/><circle cx="12" cy="13" r="3" fill="none" stroke="${t.accent}" stroke-width="1.9"/>`,
        compass: `<circle cx="12" cy="12" r="8" fill="none" stroke="${t.accent}" stroke-width="1.9"/><path d="M15.2 8.8l-1.9 4.5-4.5 1.9 1.9-4.5 4.5-1.9z" fill="none" stroke="${t.accent}" stroke-width="1.8"/>`,
        star: `<path d="M12 3.5l2.5 5.2 5.7.8-4.1 4 1 5.7L12 16.5l-5.1 2.7 1-5.7-4.1-4 5.7-.8L12 3.5z" fill="none" stroke="${t.accent}" stroke-width="1.9" stroke-linejoin="round"/>`,
        heart: `<path d="M12 19.5s-6.5-4.1-8.2-7.8C2.6 8.9 4.3 5.5 7.4 5.5c1.9 0 3.3 1.1 4.6 2.7 1.3-1.6 2.7-2.7 4.6-2.7 3.1 0 4.8 3.4 3.6 6.2-1.7 3.7-8.2 7.8-8.2 7.8z" fill="none" stroke="${t.accent}" stroke-width="1.9" stroke-linejoin="round"/>`
      }[iconId];
      const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" rx="5" fill="${t.header}"/>${glyph}</svg>`;
      favicon.setAttribute("href", `data:image/svg+xml,${encodeURIComponent(svg)}`);
    }
  }
}

export function formatPackageType(type, categories) {
  const list = Array.isArray(categories) && categories.length ? categories : PACKAGE_TYPES;
  const found = list.find(item => item.value === type);
  if (found) return found.label;
  if (typeof type === "string" && type.trim()) {
    return type.replace(/-/g, " ").replace(/\b\w/g, c => c.toUpperCase());
  }
  return list[0]?.label || "Package";
}

export function formatPersonsLabel(persons) {
  const count = Number(persons) > 0 ? Math.floor(Number(persons)) : 1;
  return `Capacity: ${count.toLocaleString("en-IN")}`;
}
const SHORT_MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const MONTH_LOOKUP = Object.fromEntries(SHORT_MONTHS.map((m, i) => [m.toLowerCase(), i + 1]));

function formatIsoDateLabel(iso, includeYear = true) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(iso || "").trim());
  if (!match) return "";
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  if (month < 1 || month > 12 || day < 1 || day > 31) return "";
  const monthName = SHORT_MONTHS[month - 1];
  return includeYear ? `${monthName} ${day}, ${year}` : `${monthName} ${day}`;
}

function parseDateLabelToIso(monthStr, dayStr, yearStr) {
  const month = MONTH_LOOKUP[String(monthStr || "").slice(0, 3).toLowerCase()];
  const day = Number(dayStr);
  const year = Number(yearStr);
  if (!month || !Number.isInteger(day) || day < 1 || day > 31 || !Number.isInteger(year) || year < 1900 || year > 2999) {
    return "";
  }
  return `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
}

export const PACKAGE_TIME_STEP_MINUTES = 30;

export function formatTime24To12(value) {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(String(value || "").trim());
  if (!match) return "";
  const hour24 = Number(match[1]);
  const minute = match[2];
  const period = hour24 >= 12 ? "PM" : "AM";
  const hour12 = hour24 % 12 || 12;
  return `${hour12}:${minute} ${period}`;
}

export function buildTimeOptions(stepMinutes = PACKAGE_TIME_STEP_MINUTES) {
  const step = Number.isInteger(stepMinutes) && stepMinutes > 0 && 1440 % stepMinutes === 0 ? stepMinutes : PACKAGE_TIME_STEP_MINUTES;
  const options = [];
  for (let mins = 0; mins < 1440; mins += step) {
    const hh = String(Math.floor(mins / 60)).padStart(2, "0");
    const mm = String(mins % 60).padStart(2, "0");
    const value = `${hh}:${mm}`;
    options.push({ value, label: formatTime24To12(value) });
  }
  return options;
}

function parseTime12To24(value) {
  const match = /^(\d{1,2}):([0-5]\d)\s*(AM|PM)$/i.exec(String(value || "").trim());
  if (!match) return "";
  let hour = Number(match[1]);
  const minute = match[2];
  const period = match[3].toUpperCase();
  if (hour < 1 || hour > 12) return "";
  if (period === "AM") hour = hour === 12 ? 0 : hour;
  else hour = hour === 12 ? 12 : hour + 12;
  return `${String(hour).padStart(2, "0")}:${minute}`;
}

export function formatPackageTiming({ startDate = "", endDate = "", startTime = "", endTime = "", nextDay = false } = {}) {
  const sDate = String(startDate || "").trim();
  const eDate = String(endDate || "").trim();
  const sTime = formatTime24To12(startTime);
  const eTime = formatTime24To12(endTime);

  let datePart = "";
  if (sDate && eDate && eDate !== sDate) {
    const sameYear = sDate.slice(0, 4) === eDate.slice(0, 4);
    const startLabel = formatIsoDateLabel(sDate, !sameYear);
    const endLabel = formatIsoDateLabel(eDate, true);
    if (startLabel && endLabel) datePart = `${startLabel} – ${endLabel}`;
  } else if (sDate) {
    datePart = formatIsoDateLabel(sDate, true);
  } else if (eDate) {
    datePart = formatIsoDateLabel(eDate, true);
  }

  let timePart = "";
  if (sTime && eTime) {
    timePart = `${sTime} – ${eTime}${nextDay && !eDate ? " Next Day" : ""}`;
  } else if (sTime) {
    timePart = sTime;
  } else if (eTime) {
    timePart = `Until ${eTime}`;
  }

  if (datePart && timePart) return `${datePart} · ${timePart}`;
  return datePart || timePart;
}

export function parsePackageTiming(text) {
  const result = { startDate: "", endDate: "", startTime: "", endTime: "", nextDay: false };
  const raw = String(text || "").trim();
  if (!raw) return result;

  const segments = raw.split(/\s*·\s*/);
  for (const seg of segments) {
    const part = seg.trim();
    if (!part) continue;

    // Cross-year or full-year date range: "Dec 20, 2026 – Jan 5, 2027"
    const fullRange = /^([A-Za-z]{3,9})\s+(\d{1,2}),\s*(\d{4})\s*[–-]\s*([A-Za-z]{3,9})\s+(\d{1,2}),\s*(\d{4})$/.exec(part);
    if (fullRange) {
      result.startDate = parseDateLabelToIso(fullRange[1], fullRange[2], fullRange[3]);
      result.endDate = parseDateLabelToIso(fullRange[4], fullRange[5], fullRange[6]);
      continue;
    }

    // Same-year date range: "Dec 20 – Dec 22, 2026"
    const sameYearRange = /^([A-Za-z]{3,9})\s+(\d{1,2})\s*[–-]\s*([A-Za-z]{3,9})\s+(\d{1,2}),\s*(\d{4})$/.exec(part);
    if (sameYearRange) {
      result.startDate = parseDateLabelToIso(sameYearRange[1], sameYearRange[2], sameYearRange[5]);
      result.endDate = parseDateLabelToIso(sameYearRange[3], sameYearRange[4], sameYearRange[5]);
      continue;
    }

    // Single date: "Dec 20, 2026"
    const singleDate = /^([A-Za-z]{3,9})\s+(\d{1,2}),\s*(\d{4})$/.exec(part);
    if (singleDate) {
      result.startDate = parseDateLabelToIso(singleDate[1], singleDate[2], singleDate[3]);
      continue;
    }

    // Time range with optional "Next Day": "7:30 AM – 6:30 PM Next Day"
    const timeRange = /^(\d{1,2}:[0-5]\d\s*(?:AM|PM))\s*[–-]\s*(\d{1,2}:[0-5]\d\s*(?:AM|PM))(?:\s+(Next Day))?$/i.exec(part);
    if (timeRange) {
      result.startTime = parseTime12To24(timeRange[1]);
      result.endTime = parseTime12To24(timeRange[2]);
      result.nextDay = Boolean(timeRange[3]);
      continue;
    }

    // Single start time: "7:30 AM"
    const singleTime = /^(\d{1,2}:[0-5]\d\s*(?:AM|PM))$/i.exec(part);
    if (singleTime) {
      result.startTime = parseTime12To24(singleTime[1]);
      continue;
    }

    // Single end time: "Until 6:30 PM"
    const untilTime = /^Until\s+(\d{1,2}:[0-5]\d\s*(?:AM|PM))$/i.exec(part);
    if (untilTime) {
      result.endTime = parseTime12To24(untilTime[1]);
    }
  }
  return result;
}
export function truncateLabel(text, maxLength = 58) {
  const value = String(text ?? "").trim();
  if (!value || maxLength < 2 || value.length <= maxLength) return value;
  return `${value.slice(0, maxLength - 1).trimEnd()}…`;
}

export function formatPackageOptionLabel(pkg, maxLength = 0) {
  if (!pkg) return "";
  const full = [pkg.name, pkg.duration].map(v => String(v || "").trim()).filter(Boolean).join(" · ");
  return maxLength > 0 ? truncateLabel(full, maxLength) : full;
}

export function packageCoverSrc(item, photos, prefix = "") {
  if (item?.imageUrl) return item.imageUrl;
  const photo = photos?.find(p => p.id === item?.imageId) || photos?.[0];
  if (!photo?.src) return "";
  return prefix && !photo.src.startsWith("/") && !photo.src.startsWith("http") && !photo.src.startsWith("data:")
    ? `${prefix}${photo.src}`
    : photo.src;
}

export function mediaPreviewSrc(src) {
  const value = String(src || "").trim();
  if (!value) return "";
  if (!/^\/?uploads\/[^/?#]+$/.test(value)) return value;
  return `${value}?variant=preview`;
}
const ID_PATTERN = /^[a-zA-Z0-9_-]{1,80}$/;
const PHOTO_PATTERN = /^(assets\/(home|packages|gallery|booking|contact)\/images\/[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp)|uploads\/[a-zA-Z0-9_.-]+\.(jpg|jpeg|png|webp)|data:image\/(jpeg|png|webp);base64,[A-Za-z0-9+/=]+)$/;
const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

function requireText(value, label, max = 200, optional = false) {
  if (typeof value !== "string" || value.length > max || (!optional && !value.trim())) {
    throw new Error(`${label} must be ${optional ? "text" : "non-empty text"} of at most ${max} characters.`);
  }
}

export function validatePhone(value, label = "Phone number", optional = true) {
  requireText(value ?? "", label, 35, optional);
  const trimmed = String(value || "").trim();
  if (!trimmed) return "";
  if (!/^\+?[\d ()-]+$/.test(trimmed) || !/^[1-9]\d{6,14}$/.test(phoneDigits(trimmed))) {
    throw new Error(`${label} must use a valid phone number with country code and 7–15 digits, for example +91 1234567890.`);
  }
  return trimmed;
}

export function validateEmail(value, label = "Email", optional = true) {
  requireText(value ?? "", label, 254, optional);
  const trimmed = String(value || "").trim();
  if (!trimmed) return "";
  if (!/^[^\s@?&#]+@[^\s@?&#]+\.[^\s@?&#]+$/.test(trimmed)) {
    throw new Error(`Enter a valid ${label.toLowerCase()}.`);
  }
  return trimmed;
}

export function parsePricingLines(text, { strict = true } = {}) {
  const tiers = [];
  for (const raw of String(text || "").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line) continue;
    const colon = line.indexOf(":");
    if (colon === -1) {
      if (strict) throw new Error(`Pricing line "${line}" must use Label: Price (for example, Adult: ₹1,500).`);
      tiers.push({ label: line, price: "" });
      continue;
    }
    const label = line.slice(0, colon).trim();
    const price = line.slice(colon + 1).trim();
    if (strict && (!label || !price)) {
      throw new Error(`Pricing line "${line}" must include both a label and a price (for example, Adult: ₹1,500).`);
    }
    tiers.push({ label, price });
  }
  return tiers;
}

export function formatPricingLines(pricing) {
  if (!Array.isArray(pricing) || !pricing.length) return "";
  return pricing.map(tier => (tier.price ? `${tier.label}: ${tier.price}` : tier.label)).join("\n");
}

export function parseHighlightLines(text) {
  return String(text || "")
    .split(/\r?\n/)
    .map(line => line.trim().replace(/^[-•*]\s+/, ""))
    .filter(Boolean);
}

export function phoneDigits(phone) {
  return String(phone || "").replace(/\D/g, "");
}

export function validateBusiness(business) {
  if (!business || typeof business !== "object") throw new Error("Business details are missing.");
  for (const field of ["name", "village", "region", "tagline", "address", "hours"]) requireText(business[field], field);
  requireText(business.description, "Introduction", 700);
  validatePhone(business.phone ?? "", "Primary phone number", true);
  validatePhone(business.secondaryPhone ?? "", "Secondary phone number", true);
  validateEmail(business.email ?? "", "Email address", true);
  requireText(business.mapUrl ?? "", "Map URL", 2000, true);
  if (business.mapUrl) {
    let url;
    try { url = new URL(business.mapUrl); } catch { throw new Error("Directions must be a complete https:// URL."); }
    if (url.protocol !== "https:" || url.username || url.password) throw new Error("Directions must use an https:// URL without embedded credentials.");
  }
  if (business.logoIcon !== undefined && business.logoIcon !== "") {
    if (!LOGO_ICONS.some(item => item.id === String(business.logoIcon).trim().toLowerCase())) {
      throw new Error("Choose a supported brand logo icon.");
    }
  }
  if (business.logoUrl !== undefined) {
    requireText(business.logoUrl, "Logo URL", 2000, true);
    const logoUrl = business.logoUrl.trim();
    if (logoUrl && !PHOTO_PATTERN.test(logoUrl)) {
      let url;
      try { url = new URL(logoUrl); } catch { throw new Error("Logo URL must be an uploaded image or a complete https:// URL."); }
      if (url.protocol !== "https:" || url.username || url.password) {
        throw new Error("Logo URL must use an https:// URL without embedded credentials.");
      }
    }
  }
  if (business.serviceNoun !== undefined) requireText(business.serviceNoun, "Service noun", 40, true);
  return business;
}

export function validateSiteTheme(theme) {
  const resolved = resolveSiteTheme(theme);
  const src = theme && typeof theme === "object" ? theme : resolved;
  for (const [key, label] of [
    ["primary", "Primary color"],
    ["primaryDark", "Primary dark color"],
    ["header", "Header color"],
    ["background", "Page background color"],
    ["buttonBg", "Button surface color"],
    ["accent", "Accent tint color"],
    ["ink", "Text color"]
  ]) {
    const val = typeof src[key] === "string" ? src[key].trim() : resolved[key];
    if (!HEX_COLOR_PATTERN.test(val)) {
      throw new Error(`${label} must be a 6-digit hex color (for example #234e43).`);
    }
    resolved[key] = val.toLowerCase();
  }
  return resolved;
}

export function validateSiteFeatures(features) {
  if (!features || typeof features !== "object") return resolveSiteFeatures(null);
  const resolved = resolveSiteFeatures(features);
  const maxGuests = Number(features.bookingMaxGuests ?? resolved.bookingMaxGuests);
  if (!Number.isInteger(maxGuests) || maxGuests < 1 || maxGuests > MAX_BOOKING_GUESTS_CEILING) {
    throw new Error(`Maximum booking capacity must be a whole number between 1 and ${MAX_BOOKING_GUESTS_CEILING}.`);
  }
  resolved.bookingMaxGuests = maxGuests;
  for (const [key, label, max] of [
    ["priceHiddenText", "Hidden price message", 120],
    ["bookingDateLabel", "Booking date label", 50],
    ["bookingGuestsLabel", "Booking guests label", 50],
    ["bookingNotesHint", "Booking notes placeholder", 180],
    ["bookingSubmitLabel", "Booking button label", 50],
    ["bookingVenueLabel", "Booking venue label", 60]
  ]) {
    const val = typeof features[key] === "string" ? features[key].trim() : resolved[key];
    requireText(val, label, max, false);
    resolved[key] = val;
  }
  if (features.packageCategories !== undefined) {
    if (!Array.isArray(features.packageCategories) || features.packageCategories.length === 0 || features.packageCategories.length > 12) {
      throw new Error("Configure between 1 and 12 package categories.");
    }
    const seen = new Set();
    const cleaned = [];
    for (const cat of features.packageCategories) {
      const value = String(cat?.value || "").trim().toLowerCase();
      const label = String(cat?.label || "").trim();
      if (!SLUG_PATTERN.test(value)) throw new Error(`Package category key "${cat?.value || ""}" must use lowercase letters, numbers, or hyphens.`);
      if (seen.has(value)) throw new Error(`Duplicate package category "${value}".`);
      seen.add(value);
      requireText(label, "Package category label", 50, false);
      cleaned.push({ value, label });
    }
    resolved.packageCategories = cleaned;
  }
  return resolved;
}

export function validateSiteSections(sections) {
  if (!Array.isArray(sections) || sections.length === 0) return DEFAULT_SITE_SECTIONS.map(sec => ({ ...sec }));
  if (sections.length > 16) throw new Error("Configure up to 16 page sections.");
  const seen = new Set();
  let enabledCount = 0;
  const cleaned = [];
  for (const sec of sections) {
    const id = String(sec?.id || "").trim().toLowerCase();
    const type = String(sec?.type || "").trim().toLowerCase();
    const rawPanel = String(sec?.panel || "").trim().toLowerCase();
    const navLabel = String(sec?.navLabel || "").trim();
    if (!SLUG_PATTERN.test(id)) throw new Error(`Section ID "${sec?.id || ""}" must use lowercase letters, numbers, or hyphens.`);
    if (seen.has(id)) throw new Error(`Duplicate section ID "${id}".`);
    seen.add(id);
    if (!VALID_SECTION_TYPES.includes(type)) throw new Error(`Unsupported section type "${sec?.type || ""}".`);
    const panel = rawPanel || DEFAULT_PANEL_BY_TYPE[type] || `shared/${type}`;
    if (!PANEL_PATTERN.test(panel)) {
      throw new Error(`Section panel "${sec?.panel || ""}" must use category/panel format.`);
    }
    requireText(navLabel, "Section menu label", 40, true);
    const enabled = sec?.enabled !== false;
    if (enabled) enabledCount++;
    const entry = { id, type, panel, enabled, showInNav: sec?.showInNav !== false, navLabel };
    if (sec?.config && typeof sec.config === "object" && !Array.isArray(sec.config)) {
      entry.config = sec.config;
    }
    cleaned.push(entry);
  }
  if (enabledCount === 0) throw new Error("Keep at least one section enabled on the website.");
  return cleaned;
}

export function validatePackageItem(item, photoIds, features) {
  if (!item || typeof item !== "object") throw new Error("Package data is invalid.");
  if (typeof item.id !== "string" || !ID_PATTERN.test(item.id)) throw new Error("Package IDs must contain only letters, numbers, hyphens, or underscores.");
  for (const field of ["name", "duration"]) requireText(item[field], `Package ${field}`, 120);
  const resolvedFeatures = resolveSiteFeatures(features);
  const allowedCategories = resolvedFeatures.packageCategories;
  const maxCapacity = Math.max(50, resolvedFeatures.bookingMaxGuests || 50);
  if (item.packageType !== undefined && item.packageType !== "" && !allowedCategories.some(t => t.value === item.packageType)) {
    throw new Error(`Package category for "${item.name}" must be one of the configured categories.`);
  }
  if (item.persons !== undefined) {
    const persons = Number(item.persons);
    if (!Number.isInteger(persons) || persons < 1 || persons > maxCapacity) {
      throw new Error(`Capacity for "${item.name}" must be a whole number between 1 and ${maxCapacity}.`);
    }
  }
  if (item.summary !== undefined) requireText(item.summary, `Summary for "${item.name}"`, 240, true);
  if (item.timing !== undefined) requireText(item.timing, `Timing for "${item.name}"`, 120, true);
  if (item.reportingPoint !== undefined) requireText(item.reportingPoint, `Reporting point for "${item.name}"`, 260, true);
  if (item.importantNotes !== undefined) requireText(item.importantNotes, `Important notes for "${item.name}"`, 600, true);
  if (item.imageUrl !== undefined) {
    requireText(item.imageUrl, `Image URL for "${item.name}"`, 2000, true);
    if (item.imageUrl.trim()) {
      let url;
      try { url = new URL(item.imageUrl.trim()); } catch { throw new Error(`Image URL for "${item.name}" must be a complete https:// URL.`); }
      if (url.protocol !== "https:" || url.username || url.password) {
        throw new Error(`Image URL for "${item.name}" must use an https:// URL without embedded credentials.`);
      }
    }
  }
  if (item.active !== undefined && typeof item.active !== "boolean") throw new Error(`Active status for "${item.name}" must be true or false.`);
  if (item.pricing !== undefined) {
    if (!Array.isArray(item.pricing) || item.pricing.length > MAX_PRICING_TIERS) {
      throw new Error(`Add up to ${MAX_PRICING_TIERS} pricing lines for "${item.name}".`);
    }
    for (const tier of item.pricing) {
      if (!tier || typeof tier !== "object") throw new Error(`Pricing for "${item.name}" must use Label: Price.`);
      requireText(tier.label, `Price label for "${item.name}"`, 60);
      requireText(tier.price, `Price amount for "${item.name}"`, 40);
    }
  }
  if (item.highlights !== undefined) {
    if (!Array.isArray(item.highlights) || item.highlights.length > MAX_HIGHLIGHTS) {
      throw new Error(`Add up to ${MAX_HIGHLIGHTS} highlights for "${item.name}".`);
    }
    for (const highlight of item.highlights) {
      requireText(highlight, `Highlight for "${item.name}"`, 160);
    }
  }
  if (item.exclusions !== undefined) {
    if (!Array.isArray(item.exclusions) || item.exclusions.length > MAX_EXCLUSIONS) {
      throw new Error(`Add up to ${MAX_EXCLUSIONS} exclusions for "${item.name}".`);
    }
    for (const ex of item.exclusions) {
      requireText(ex, `Exclusion for "${item.name}"`, 160);
    }
  }
  if (item.itinerary !== undefined) {
    if (!Array.isArray(item.itinerary) || item.itinerary.length > MAX_ITINERARY_DAYS) {
      throw new Error(`Add up to ${MAX_ITINERARY_DAYS} itinerary days for "${item.name}".`);
    }
    item.itinerary.forEach((day, idx) => {
      if (!day || typeof day !== "object") throw new Error(`Day ${idx + 1} itinerary for "${item.name}" is invalid.`);
      requireText(day.title, `Day ${idx + 1} title for "${item.name}"`, 120);
      if (day.facilities !== undefined) requireText(day.facilities, `Day ${idx + 1} facilities for "${item.name}"`, 300, true);
      const stops = day.stops === undefined ? [] : day.stops;
      if (!Array.isArray(stops) || stops.length > MAX_STOPS_PER_DAY) {
        throw new Error(`Add up to ${MAX_STOPS_PER_DAY} stops for Day ${idx + 1} of "${item.name}".`);
      }
      for (const stop of stops) {
        if (!stop || typeof stop !== "object") throw new Error(`Day ${idx + 1} stop for "${item.name}" is invalid.`);
        if (stop.time !== undefined) requireText(stop.time, `Day ${idx + 1} stop time for "${item.name}"`, 45, true);
        requireText(stop.detail, `Day ${idx + 1} stop detail for "${item.name}"`, 320);
      }
      if (!stops.length && !(day.facilities && day.facilities.trim())) {
        throw new Error(`Add at least one schedule stop or facility note for Day ${idx + 1} of "${item.name}".`);
      }
    });
  }
  if (photoIds && !photoIds.has(item.imageId)) throw new Error(`Choose an existing photo for "${item.name}".`);
  return item;
}

export function parsePackageHash(hash) {
  const match = /^#package=([a-zA-Z0-9_-]{1,80})$/.exec(String(hash || "").trim());
  return match ? match[1] : "";
}

export function parseSectionHash(hash) {
  const match = /^#([a-zA-Z0-9_-]{1,80})$/.exec(String(hash || "").trim());
  return match ? match[1] : "";
}

export const NO_PHOTO_LABEL = "__none__";
export const NO_PHOTO_LABEL_TEXT = "No label";
export const NEW_PHOTO_LABEL = "__new__";
export const MAX_PHOTO_LABEL_LENGTH = 40;

export function normalizePhotoCategory(category) {
  return String(category || "").trim();
}

export function photoCategoryKey(photo) {
  const label = normalizePhotoCategory(photo?.category);
  return label || NO_PHOTO_LABEL;
}

export function collectPhotoLabelOptions(photos) {
  const counts = new Map();
  let unlabeledCount = 0;
  for (const photo of Array.isArray(photos) ? photos : []) {
    const label = normalizePhotoCategory(photo?.category);
    if (!label) {
      unlabeledCount++;
    } else {
      counts.set(label, (counts.get(label) || 0) + 1);
    }
  }
  const options = [...counts.entries()].map(([value, count]) => ({ value, label: value, count }));
  if (unlabeledCount > 0) {
    options.push({ value: NO_PHOTO_LABEL, label: NO_PHOTO_LABEL_TEXT, count: unlabeledCount });
  }
  return options;
}

export function collectAdminPhotoLabelOptions(photos, extraLabels = []) {
  const byKey = new Map();
  for (const photo of Array.isArray(photos) ? photos : []) {
    const label = normalizePhotoCategory(photo?.category);
    if (!label) continue;
    const key = label.toLowerCase();
    const existing = byKey.get(key);
    if (existing) {
      existing.count += 1;
    } else {
      byKey.set(key, { value: label, label, count: 1 });
    }
  }
  for (const raw of Array.isArray(extraLabels) ? extraLabels : []) {
    const label = normalizePhotoCategory(raw);
    if (!label) continue;
    const key = label.toLowerCase();
    if (!byKey.has(key)) {
      byKey.set(key, { value: label, label, count: 0 });
    }
  }
  return [...byKey.values()];
}

export function resolveLabelSelection(choice, customInput = "", existingOptions = []) {
  const rawChoice = String(choice ?? "");
  if (rawChoice === "" || rawChoice === NO_PHOTO_LABEL) {
    return { ok: true, value: "" };
  }
  const rawValue = rawChoice === NEW_PHOTO_LABEL ? normalizePhotoCategory(customInput) : normalizePhotoCategory(rawChoice);
  if (!rawValue) {
    return { ok: false, error: "Enter a new label name or select No label." };
  }
  if (rawValue.length > MAX_PHOTO_LABEL_LENGTH) {
    return { ok: false, error: `Gallery label must be at most ${MAX_PHOTO_LABEL_LENGTH} characters.` };
  }
  const lower = rawValue.toLowerCase();
  for (const opt of Array.isArray(existingOptions) ? existingOptions : []) {
    const candidate = normalizePhotoCategory(typeof opt === "string" ? opt : opt?.value);
    if (candidate && candidate.toLowerCase() === lower) {
      return { ok: true, value: candidate };
    }
  }
  return { ok: true, value: rawValue };
}

export function filterAdminPhotos(photos, { search = "", label = "all", visibility = "all" } = {}) {
  const list = Array.isArray(photos) ? photos : [];
  const q = String(search || "").trim().toLowerCase();
  const labelFilter = String(label || "all").trim();
  const labelLower = labelFilter.toLowerCase();
  const visFilter = String(visibility || "all").trim().toLowerCase();

  return list.filter(photo => {
    if (visFilter === "visible" && !photo?.enabled) return false;
    if (visFilter === "hidden" && Boolean(photo?.enabled)) return false;

    const cat = normalizePhotoCategory(photo?.category);
    if (labelFilter && labelFilter !== "all") {
      if (labelFilter === NO_PHOTO_LABEL) {
        if (cat !== "") return false;
      } else if (cat.toLowerCase() !== labelLower) {
        return false;
      }
    }

    if (q) {
      const alt = String(photo?.alt || "").toLowerCase();
      if (!alt.includes(q) && !cat.toLowerCase().includes(q)) return false;
    }

    return true;
  });
}

export function paginateList(items, page = 1, pageSize = 12) {
  const list = Array.isArray(items) ? items : [];
  const safeSize = Math.max(1, Number.parseInt(pageSize, 10) || 12);
  const total = list.length;
  const totalPages = Math.max(1, Math.ceil(total / safeSize));
  const requested = Number.parseInt(page, 10) || 1;
  const safePage = Math.min(totalPages, Math.max(1, requested));
  const startIdx = (safePage - 1) * safeSize;
  const slice = list.slice(startIdx, startIdx + safeSize);
  return {
    items: slice,
    page: safePage,
    pageSize: safeSize,
    total,
    totalPages,
    start: total === 0 ? 0 : startIdx + 1,
    end: total === 0 ? 0 : startIdx + slice.length
  };
}

export function filterPhotosByLabels(photos, selectedLabels) {
  const list = Array.isArray(photos) ? photos : [];
  if (!Array.isArray(selectedLabels) || selectedLabels.length === 0) return list;
  const selected = new Set(selectedLabels);
  return list.filter(photo => selected.has(photoCategoryKey(photo)));
}

export function filterPackagesByCategories(entries, selectedCategories) {
  const list = Array.isArray(entries) ? entries : [];
  if (!Array.isArray(selectedCategories) || selectedCategories.length === 0) return list;
  const selected = new Set(selectedCategories);
  return list.filter(entry => {
    const key = entry?.categoryValue ?? String(entry?.packageType || "").trim();
    return selected.has(key);
  });
}

export function validatePhotoItem(photo) {
  if (!photo || typeof photo.id !== "string" || !ID_PATTERN.test(photo.id)) {
    throw new Error("Photo IDs must be unique and contain only letters, numbers, hyphens, or underscores.");
  }
  if (typeof photo.src !== "string" || !PHOTO_PATTERN.test(photo.src)) {
    throw new Error("Photos must be local JPG, PNG, or WebP images.");
  }
  if (!VALID_FOLDERS.includes(photo.folder)) {
    throw new Error("Choose Home, Packages, Gallery, Booking, or Contact as the photo folder.");
  }
  if (photo.src.startsWith("assets/") && !photo.src.startsWith(`assets/${photo.folder}/images/`)) {
    throw new Error("Each bundled photo path must match its section folder.");
  }
  if (photo.category !== undefined) {
    requireText(photo.category, "Photo label", 40, true);
  }
  requireText(photo.alt, "Photo description", 300);
  if (typeof photo.enabled !== "boolean") throw new Error("Each photo must specify whether it appears on the homepage.");
  return photo;
}

export function validateTestimonialItem(item) {
  if (!item || typeof item !== "object") throw new Error("Testimonial data is invalid.");
  if (typeof item.id !== "string" || !ID_PATTERN.test(item.id)) {
    throw new Error("Testimonial IDs must contain only letters, numbers, hyphens, or underscores.");
  }
  requireText(item.quote, "Testimonial quote", 180);
  if (item.author !== undefined) requireText(item.author, "Guest name", 60, true);
  if (item.meta !== undefined) requireText(item.meta, "Trip or city", 60, true);
  if (item.rating !== undefined) {
    const rating = Number(item.rating);
    if (!Number.isInteger(rating) || rating < 0 || rating > 5) {
      throw new Error("Testimonial rating must be a whole number between 0 and 5.");
    }
  }
  if (item.active !== undefined && typeof item.active !== "boolean") {
    throw new Error("Testimonial visibility must be true or false.");
  }
  return item;
}

export function nextTestimonialIndex(currentIndex, count) {
  if (!Number.isInteger(count) || count <= 0) return -1;
  if (!Number.isInteger(currentIndex) || currentIndex < 0) return 0;
  return (currentIndex + 1) % count;
}

export function validateSiteLabels(labels) {
  if (!labels || typeof labels !== "object") throw new Error("Header & title labels are missing.");
  const normalized = {};
  for (const rule of SITE_LABEL_RULES) {
    const value = typeof labels[rule.key] === "string" ? labels[rule.key].trim() : "";
    requireText(value, rule.label, rule.max, rule.optional);
    normalized[rule.key] = value;
  }
  return normalized;
}

export function validateConfig(config) {
  if (!config || config.version !== 1 || typeof config.demo !== "boolean") throw new Error("Unsupported website settings.");
  validateBusiness(config.business);
  if (config.labels !== undefined) validateSiteLabels(resolveSiteLabels(config.labels));
  if (config.theme !== undefined) validateSiteTheme(config.theme);
  const features = config.features !== undefined ? validateSiteFeatures(config.features) : resolveSiteFeatures(null);
  if (config.sections !== undefined) validateSiteSections(config.sections);
  if (!Array.isArray(config.photos) || config.photos.length < 1 || config.photos.length > MAX_PHOTOS) {
    throw new Error(`Add between 1 and ${MAX_PHOTOS} photos.`);
  }
  const photoIds = new Set();
  for (const photo of config.photos) {
    validatePhotoItem(photo);
    if (photoIds.has(photo.id)) throw new Error("Photo IDs must be unique and contain only letters, numbers, hyphens, or underscores.");
    photoIds.add(photo.id);
  }
  if (!config.photos.some(photo => photo.enabled)) throw new Error("Select at least one photo for the homepage.");
  if (!Array.isArray(config.packages) || config.packages.length < 1 || config.packages.length > MAX_PACKAGES) {
    throw new Error(`Add between 1 and ${MAX_PACKAGES} packages.`);
  }
  const packageIds = new Set();
  for (const item of config.packages) {
    validatePackageItem(item, photoIds, features);
    if (packageIds.has(item.id)) throw new Error("Package IDs must be unique.");
    packageIds.add(item.id);
  }
  if (config.testimonials !== undefined) {
    if (!Array.isArray(config.testimonials) || config.testimonials.length > MAX_TESTIMONIALS) {
      throw new Error(`Add up to ${MAX_TESTIMONIALS} testimonials.`);
    }
    const testimonialIds = new Set();
    for (const item of config.testimonials) {
      validateTestimonialItem(item);
      if (testimonialIds.has(item.id)) throw new Error("Testimonial IDs must be unique.");
      testimonialIds.add(item.id);
    }
  }
  return config;
}

export function validateBookingInput(input, features) {
  if (!input || typeof input !== "object") throw new Error("Booking details are required.");
  requireText(input.customerName, "Full name", 100);
  const customerPhone = validatePhone(input.customerPhone ?? "", "Phone number", false);
  const customerEmail = validateEmail(input.customerEmail ?? "", "Email address", true);
  if (typeof input.travelDate !== "string" || !DATE_PATTERN.test(input.travelDate)) {
    throw new Error("Choose a valid date (YYYY-MM-DD).");
  }
  const parsedDate = new Date(`${input.travelDate}T00:00:00Z`);
  if (Number.isNaN(parsedDate.getTime()) || parsedDate.toISOString().slice(0, 10) !== input.travelDate) {
    throw new Error("Choose a valid calendar date.");
  }
  const maxGuests = Math.min(MAX_BOOKING_GUESTS_CEILING, Math.max(1, Number(features?.bookingMaxGuests) || 50));
  const guests = Number(input.guests);
  if (!Number.isInteger(guests) || guests < 1 || guests > maxGuests) {
    throw new Error(`Number of guests must be a whole number between 1 and ${maxGuests}.`);
  }
  const packageId = typeof input.packageId === "string" && input.packageId.trim() ? input.packageId.trim() : "help";
  if (packageId !== "help" && !ID_PATTERN.test(packageId)) {
    throw new Error("Choose a valid package.");
  }
  requireText(input.notes ?? "", "Notes", 1500, true);
  return {
    customerName: input.customerName.trim(),
    customerPhone,
    customerEmail,
    packageId,
    travelDate: input.travelDate,
    guests,
    notes: String(input.notes || "").trim()
  };
}

export function nextSlide(index, direction, count) {
  if (count <= 1) return { index: 0, direction: 1 };
  const nextDirection = index >= count - 1 ? -1 : index <= 0 ? 1 : direction;
  return { index: index + nextDirection, direction: nextDirection };
}

export async function publishedConfig() {
  try {
    const apiResponse = await fetch("/api/site", { cache: "no-store" });
    if (apiResponse.ok) return validateConfig(await apiResponse.json());
  } catch {
    // Fall back to static site-config.json when opened without the API server.
  }
  const response = await fetch("site-config.json", { cache: "no-store" });
  if (!response.ok) throw new Error(`Could not load website configuration (HTTP ${response.status}).`);
  return validateConfig(await response.json());
}

export function icon(name, className = "") {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("aria-hidden", "true");
  if (className) svg.setAttribute("class", className);
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", `assets/shared/icons.svg#${name}`);
  svg.append(use);
  return svg;
}

export function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export function showError(error, target = document.getElementById("load-error")) {
  console.error(error);
  if (!target) return;
  target.hidden = false;
  target.textContent = error instanceof Error ? error.message : String(error);
  target.classList.add("is-error");
}
