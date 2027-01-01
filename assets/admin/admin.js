import { createApp } from "/assets/vendor/vue.esm-browser.prod.js";
import {
  applySiteTheme,
  buildTimeOptions,
  collectAdminPhotoLabelOptions,
  DEFAULT_SITE_FEATURES,
  DEFAULT_SITE_LABELS,
  DEFAULT_SITE_SECTIONS,
  DEFAULT_SITE_THEME,
  filterAdminPhotos,
  formatPackageTiming,
  formatPackageType,
  formatPersonsLabel,
  formatTime24To12,
  LOGO_ICONS,
  MAX_BOOKING_GUESTS_CEILING,
  MAX_EXCLUSIONS,
  MAX_HIGHLIGHTS,
  MAX_ITINERARY_DAYS,
  MAX_PRICING_TIERS,
  MAX_STOPS_PER_DAY,
  mediaPreviewSrc,
  NEW_PHOTO_LABEL,
  NO_PHOTO_LABEL,
  normalizePhotoCategory,
  PACKAGE_TYPES,
  packageCoverSrc,
  paginateList,
  parsePackageTiming,
  phoneDigits,
  resolveLabelSelection,
  resolveLogoIcon,
  resolveSiteFeatures,
  resolveSiteLabels,
  resolveSiteSections,
  resolveSiteTheme,
  THEME_PRESETS
} from "/assets/shared/shared.js";
import {
  DEFAULT_FAQ_ITEMS,
  DEFAULT_INFO_ITEMS,
  panelOptionsForType,
  SECTION_TYPE_LABELS
} from "/assets/panels/catalog.js";
import { api, jsonRequest, onUnauthorized, uploadLogoFile, uploadPhotoFile } from "./api.js";

const TIME_SLOTS = buildTimeOptions();

const COLOR_FIELDS = [
  { key: "primary", label: "Primary brand" },
  { key: "primaryDark", label: "Primary dark" },
  { key: "header", label: "Header & hero dark" },
  { key: "background", label: "Page background" },
  { key: "buttonBg", label: "Accent button fill" },
  { key: "accent", label: "Soft highlight" },
  { key: "ink", label: "Body text" }
];

const TABS = [
  { id: "bookings", label: "Bookings", icon: "calendar" },
  { id: "packages", label: "Packages", icon: "box" },
  { id: "photos", label: "Photos & Gallery", icon: "image" },
  { id: "testimonials", label: "Testimonials", icon: "message" },
  { id: "notifications", label: "Notifications", icon: "bell" },
  { id: "settings", label: "Settings", icon: "settings" }
];

const QUICK_ADMIN_NOTES = [
  "Advance paid",
  "Called — no answer",
  "WhatsApp sent",
  "Boat / driver assigned",
  "Customer requested change"
];

function shortDateTimeLabel(val) {
  const raw = String(val || "").trim();
  if (!raw) return "";
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw.replace("T", " ");
  return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

function shortDateLabel(val) {
  const raw = String(val || "").trim();
  if (!raw) return "";
  const parts = raw.split("-").map(Number);
  if (parts.length === 3 && parts.every(Number.isFinite)) {
    const d = new Date(parts[0], parts[1] - 1, parts[2]);
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
  }
  return raw;
}

function localISODate(offsetDays = 0) {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  d.setDate(d.getDate() + offsetDays);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function localStartOfTodayISO() {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  return d.toISOString();
}

function localDateTimeToISO(value, endOfMinute = false) {
  const raw = String(value || "").trim();
  if (!raw) return "";
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return "";
  if (endOfMinute) {
    d.setSeconds(59, 999);
  } else {
    d.setSeconds(0, 0);
  }
  return d.toISOString();
}

function buildPageItems(current, total) {
  if (total <= 1) return [1];
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1);
  }
  const pages = [1];
  let start = Math.max(2, current - 1);
  let end = Math.min(total - 1, current + 1);
  if (current <= 3) {
    start = 2;
    end = 4;
  } else if (current >= total - 2) {
    start = total - 3;
    end = total - 1;
  }
  if (start > 2) pages.push("…");
  for (let p = start; p <= end; p++) pages.push(p);
  if (end < total - 1) pages.push("…");
  pages.push(total);
  return pages;
}

function emptyBusiness() {
  return {
    name: "", village: "", region: "", tagline: "", description: "",
    phone: "", secondaryPhone: "", email: "", address: "", hours: "", mapUrl: "",
    logoIcon: "boat", logoUrl: "", serviceNoun: ""
  };
}

function emptyFaqConfig() {
  return {
    eyebrow: "FREQUENTLY ASKED QUESTIONS",
    title: "Common questions.",
    subtitle: "Quick answers before you request a booking or quote.",
    items: DEFAULT_FAQ_ITEMS.map(item => ({ q: item.q, a: item.a }))
  };
}

function emptyInfoConfig() {
  return {
    eyebrow: "GOOD TO KNOW",
    title: "Why host with us.",
    subtitle: "Everything you need to know about our team, space, and standards.",
    body: "",
    showCta: true,
    items: DEFAULT_INFO_ITEMS.map(item => ({ title: item.title, detail: item.detail }))
  };
}

function normalizeSectionForEditor(sec) {
  const copy = { ...sec };
  if (copy.type === "faq") {
    const raw = (copy.config && typeof copy.config === "object") ? copy.config : {};
    const items = Array.isArray(raw.items) && raw.items.length
      ? raw.items.map(it => ({ q: String(it?.q || ""), a: String(it?.a || "") }))
      : DEFAULT_FAQ_ITEMS.map(item => ({ q: item.q, a: item.a }));
    copy.config = {
      eyebrow: typeof raw.eyebrow === "string" ? raw.eyebrow : "FREQUENTLY ASKED QUESTIONS",
      title: typeof raw.title === "string" ? raw.title : "Common questions.",
      subtitle: typeof raw.subtitle === "string" ? raw.subtitle : "",
      items
    };
  } else if (copy.type === "info") {
    const raw = (copy.config && typeof copy.config === "object") ? copy.config : {};
    const items = Array.isArray(raw.items)
      ? raw.items.map(it => ({ title: String(it?.title || ""), detail: String(it?.detail || "") }))
      : DEFAULT_INFO_ITEMS.map(item => ({ title: item.title, detail: item.detail }));
    copy.config = {
      eyebrow: typeof raw.eyebrow === "string" ? raw.eyebrow : "GOOD TO KNOW",
      title: typeof raw.title === "string" ? raw.title : (copy.navLabel || "About us."),
      subtitle: typeof raw.subtitle === "string" ? raw.subtitle : "",
      body: typeof raw.body === "string" ? raw.body : "",
      showCta: raw.showCta !== false,
      items
    };
  }
  return copy;
}

function emptyPackageForm(defaultPhotoId = "", defaultType = "sightseeing") {
  return {
    id: "", packageType: defaultType, persons: 1, name: "", duration: "",
    timing: "", summary: "", reportingPoint: "", importantNotes: "",
    imageId: defaultPhotoId, imageUrl: "", active: true,
    pricing: [{ label: "Standard", price: "" }],
    highlights: [""],
    exclusions: [],
    itinerary: []
  };
}

function emptyTimingPicker() {
  return { startDate: "", endDate: "", startTime: "", endTime: "", nextDay: false };
}

function emptyTestimonialForm() {
  return { id: "", quote: "", author: "", meta: "", rating: 5, active: true };
}

function emptyPhotoForm() {
  return { id: "", src: "", alt: "", labelChoice: "", newLabel: "", enabled: true };
}

function assetUrl(src) {
  if (!src) return "";
  return src.startsWith("/") || /^https?:\/\//i.test(src) ? src : `/${src}`;
}

function previewAssetUrl(src) {
  return mediaPreviewSrc(assetUrl(src));
}

function withCustomTime(value) {
  const val = String(value || "").trim();
  if (!val || TIME_SLOTS.some(slot => slot.value === val)) return TIME_SLOTS;
  const label = formatTime24To12(val);
  return label ? [...TIME_SLOTS, { value: val, label }] : TIME_SLOTS;
}

const inFlightDeletes = new Set();

createApp({
  data() {
    return {
      tabs: TABS,
      logoIcons: LOGO_ICONS,
      themePresets: THEME_PRESETS,
      colorFields: COLOR_FIELDS,
      sectionTypeLabels: SECTION_TYPE_LABELS,
      maxCapacityCeiling: MAX_BOOKING_GUESTS_CEILING,
      user: null,
      brandName: "Admin Portal",
      brandLogoIcon: "boat",
      brandLogoUrl: "",
      tab: "bookings",
      stats: { last30DaysBookings: 0, totalBookings: 0, activePackages: 0, totalCustomers: 0 },

      // Toast & login
      toast: { visible: false, message: "", isError: false },
      toastTimer: 0,
      loginForm: { username: "", password: "" },
      loginError: "",
      loginBusy: false,

      // Bookings
      quickAdminNotes: QUICK_ADMIN_NOTES,
      activeFilterPopover: "",
      bookingRange: "all",
      bookingDateFilterMode: "relative",
      bookingLastValue: 30,
      bookingLastUnit: "min",
      bookingFromLocal: "",
      bookingToLocal: "",
      bookingDateFilterError: "",
      tripRange: "all",
      tripFromDate: "",
      tripToDate: "",
      tripDateFilterError: "",
      bookingStatus: "all",
      bookingSearch: "",
      bookingSearchTimer: 0,
      bookingPage: 1,
      bookingPageSize: 20,
      bookingPagination: { page: 1, pageSize: 20, total: 0, totalPages: 1 },
      bookingLoadSeq: 0,
      revealAll: false,
      bookings: [],
      activeBooking: null,
      activeBookingStatus: "pending",
      activeBookingNote: "",
      bookingUpdateSaving: false,

      // Packages & modal
      packages: [],
      pkgForm: emptyPackageForm(),
      pkgFormError: "",
      pkgSaving: false,
      timingPickerOpen: true,
      timingPicker: emptyTimingPicker(),

      // Photos
      photos: [],
      noPhotoLabelValue: NO_PHOTO_LABEL,
      newPhotoLabelValue: NEW_PHOTO_LABEL,
      uploadPhotoLabelChoice: "",
      uploadPhotoNewLabel: "",
      photosUploading: false,
      photoSearch: "",
      photoLabelFilter: "all",
      photoVisibilityFilter: "all",
      photoPage: 1,
      photoPageSize: 12,
      selectedPhotoIds: [],
      bulkPhotoLabelChoice: "__pick__",
      bulkPhotoNewLabel: "",
      bulkPhotoBusy: false,
      photoForm: emptyPhotoForm(),
      photoFormError: "",
      photoSaving: false,

      // Testimonials & modal
      testimonials: [],
      testimonialForm: emptyTestimonialForm(),
      testimonialFormError: "",
      testimonialSaving: false,

      // Notifications
      notifications: [],
      notifyUi: {},
      notificationsRefreshing: false,

      // Settings & password
      settings: {
        demo: false,
        business: emptyBusiness(),
        labels: { ...DEFAULT_SITE_LABELS },
        theme: { ...DEFAULT_SITE_THEME },
        features: resolveSiteFeatures(DEFAULT_SITE_FEATURES),
        sections: DEFAULT_SITE_SECTIONS.map(normalizeSectionForEditor)
      },
      logoUploading: false,
      newSectionType: "info",
      settingsError: "",
      settingsSaving: false,
      passwordForm: { currentPassword: "", newPassword: "", confirmPassword: "" },
      passwordError: "",
      passwordSaving: false
    };
  },

  computed: {
    packageCategories() {
      const list = this.settings?.features?.packageCategories;
      return Array.isArray(list) && list.length ? list : PACKAGE_TYPES;
    },

    addableSectionOptions() {
      const existingTypes = new Set((this.settings?.sections || []).map(s => s.type));
      const options = [
        { type: "info", label: "Info / Custom section" },
        { type: "faq", label: "FAQ section" }
      ];
      const coreTypes = [
        { type: "hero", label: "Hero section" },
        { type: "packages", label: "Packages section" },
        { type: "gallery", label: "Gallery section" },
        { type: "booking", label: "Booking section" },
        { type: "contact", label: "Contact section" }
      ];
      for (const opt of coreTypes) {
        if (!existingTypes.has(opt.type)) options.push(opt);
      }
      return options;
    },

    photoLabelChoices() {
      return collectAdminPhotoLabelOptions(
        this.photos,
        this.packageCategories.map(c => c.label)
      );
    },

    photoFilterLabelOptions() {
      return collectAdminPhotoLabelOptions(this.photos);
    },

    photoCounts() {
      let visible = 0;
      let hidden = 0;
      let unlabeled = 0;
      for (const p of this.photos) {
        if (p.enabled) visible++;
        else hidden++;
        if (!normalizePhotoCategory(p.category)) unlabeled++;
      }
      return { total: this.photos.length, visible, hidden, unlabeled };
    },

    photosFilterActive() {
      return Boolean(
        this.photoSearch.trim() ||
        this.photoLabelFilter !== "all" ||
        this.photoVisibilityFilter !== "all"
      );
    },

    filteredPhotos() {
      return filterAdminPhotos(this.photos, {
        search: this.photoSearch,
        label: this.photoLabelFilter,
        visibility: this.photoVisibilityFilter
      });
    },

    photoPagination() {
      return paginateList(this.filteredPhotos, this.photoPage, this.photoPageSize);
    },

    paginatedPhotos() {
      return this.photoPagination.items;
    },

    photoPageItems() {
      return buildPageItems(this.photoPagination.page, this.photoPagination.totalPages);
    },

    photoIndexById() {
      const map = new Map();
      this.photos.forEach((p, idx) => map.set(p.id, idx));
      return map;
    },

    selectedPhotoIdSet() {
      return new Set(this.selectedPhotoIds);
    },

    allPagePhotosSelected() {
      return this.paginatedPhotos.length > 0 && this.paginatedPhotos.every(p => this.selectedPhotoIdSet.has(p.id));
    },

    somePagePhotosSelected() {
      return this.paginatedPhotos.some(p => this.selectedPhotoIdSet.has(p.id));
    },

    canApplyBulkLabel() {
      if (!this.selectedPhotoIds.length || this.bulkPhotoBusy) return false;
      if (this.bulkPhotoLabelChoice === "__pick__") return false;
      if (this.bulkPhotoLabelChoice === NEW_PHOTO_LABEL) {
        return Boolean(this.bulkPhotoNewLabel.trim());
      }
      return true;
    },

    photoModalPreviewLabel() {
      if (this.photoForm.labelChoice === NEW_PHOTO_LABEL) {
        return this.photoForm.newLabel.trim();
      }
      return normalizePhotoCategory(this.photoForm.labelChoice);
    },

    photoFormDirty() {
      if (!this.photoForm.id) return false;
      const orig = this.photos.find(p => p.id === this.photoForm.id);
      if (!orig) return false;
      const altChanged = this.photoForm.alt.trim() !== String(orig.alt || "").trim();
      const enabledChanged = Boolean(this.photoForm.enabled) !== Boolean(orig.enabled);
      const nextLabel = this.photoForm.labelChoice === NEW_PHOTO_LABEL
        ? this.photoForm.newLabel.trim()
        : normalizePhotoCategory(this.photoForm.labelChoice);
      const labelChanged = nextLabel !== normalizePhotoCategory(orig.category);
      return altChanged || enabledChanged || labelChanged;
    },

    bookingRangeStart() {
      if (!this.bookingPagination.total || this.bookings.length === 0) return 0;
      return (this.bookingPagination.page - 1) * this.bookingPagination.pageSize + 1;
    },

    bookingRangeEnd() {
      if (!this.bookingPagination.total || this.bookings.length === 0) return 0;
      return Math.min(this.bookingPagination.total, this.bookingRangeStart + this.bookings.length - 1);
    },

    bookingPageItems() {
      return buildPageItems(this.bookingPage, this.bookingPagination.totalPages || 1);
    },

    bookedFilterLabel() {
      if (this.bookingRange === "today") return "Today";
      if (this.bookingRange === "7d") return "Last 7d";
      if (this.bookingRange === "relative") {
        const unit = this.bookingLastUnit === "min" ? "min" : this.bookingLastUnit === "day" ? (this.bookingLastValue === 1 ? "day" : "d") : "hr";
        return `Last ${this.bookingLastValue} ${unit}`;
      }
      if (this.bookingRange === "custom") {
        const from = shortDateTimeLabel(this.bookingFromLocal);
        const to = shortDateTimeLabel(this.bookingToLocal);
        if (from && to) return `${from} – ${to}`;
        if (from) return `Since ${from}`;
        if (to) return `Until ${to}`;
        return "Custom";
      }
      return "All";
    },

    tripFilterLabel() {
      if (this.tripRange === "today") return "Today";
      if (this.tripRange === "tomorrow") return "Tomorrow";
      if (this.tripRange === "week") return "This week";
      if (this.tripRange === "custom") {
        const from = shortDateLabel(this.tripFromDate);
        const to = shortDateLabel(this.tripToDate);
        if (from && to) return from === to ? from : `${from} – ${to}`;
        if (from) return `From ${from}`;
        if (to) return `Until ${to}`;
        return "Custom";
      }
      return "All";
    },

    activeBookingFilterCount() {
      let n = 0;
      if (this.bookingRange !== "all") n++;
      if (this.tripRange !== "all") n++;
      if (this.bookingStatus !== "all") n++;
      if (this.bookingSearch.trim() !== "") n++;
      return n;
    },

    activeBookingActivities() {
      return Array.isArray(this.activeBooking?.activities) ? this.activeBooking.activities : [];
    },

    canSaveBookingUpdate() {
      if (!this.activeBooking) return false;
      return this.activeBookingStatus !== this.activeBooking.status || this.activeBookingNote.trim() !== "";
    },

    bookingUpdateButtonLabel() {
      if (!this.activeBooking) return "Save update";
      const statusChanged = this.activeBookingStatus !== this.activeBooking.status;
      const hasNote = this.activeBookingNote.trim() !== "";
      if (statusChanged && hasNote) return "Update status & add note";
      if (statusChanged) return "Update status";
      if (hasNote) return "Add note";
      return "Save update";
    },

    bookingQuickLinks() {
      const b = this.activeBooking;
      if (!b || b.masked) return { visible: false, callHref: "", waHref: "" };
      const digits = phoneDigits(b.customerPhone);
      if (digits.length < 7) return { visible: false, callHref: "", waHref: "" };
      const noun = (this.settings?.business?.serviceNoun || "booking").trim();
      const msg = `Hello ${b.customerName}, regarding your ${noun} ${b.reference} (${b.packageName} on ${b.travelDate}).`;
      return {
        visible: true,
        callHref: `tel:${b.customerPhone.replace(/[^\d+]/g, "")}`,
        waHref: `https://wa.me/${digits}?text=${encodeURIComponent(msg)}`
      };
    },

    pkgImageUrlValid() {
      return /^https:\/\/[^\s]+$/i.test(this.pkgForm.imageUrl.trim());
    },

    startTimeOptions() {
      return withCustomTime(this.timingPicker.startTime);
    },

    endTimeOptions() {
      return withCustomTime(this.timingPicker.endTime);
    },

    notificationsSummary() {
      const total = this.notifications.length;
      const active = this.notifications.filter(ch => ch.enabled && ch.configured).length;
      const pending = this.notifications.filter(ch => ch.enabled && !ch.configured).length;
      return {
        text: `${active} of ${total} ${total === 1 ? "channel" : "channels"} active`,
        cls: active > 0 ? "status-confirmed" : pending > 0 ? "status-pending" : "notify-badge-disabled"
      };
    }
  },

  async mounted() {
    this._onDocClick = () => {
      if (this.activeFilterPopover) this.activeFilterPopover = "";
    };
    this._onDocKeydown = (e) => {
      if (e.key === "Escape" && this.activeFilterPopover) {
        this.activeFilterPopover = "";
      }
    };
    document.addEventListener("click", this._onDocClick);
    document.addEventListener("keydown", this._onDocKeydown);

    onUnauthorized(() => {
      this.user = null;
      this.revealAll = false;
      this.loginForm.password = "";
      this.loginError = "";
    });
    // Apply configured public branding & colors to login screen too.
    try {
      const pub = await fetch("/api/site", { cache: "no-store" });
      if (pub.ok) {
        const cfg = await pub.json();
        this.applyBrandAndTheme(cfg.theme, cfg.business);
      }
    } catch { /* fallback defaults */ }
    try {
      const me = await api("/api/admin/me");
      if (me.authenticated && me.user) {
        this.user = me.user;
        await Promise.all([this.refreshDashboardStats(), this.switchTab("bookings")]);
      }
    } catch { /* stay on login view */ }
  },

  beforeUnmount() {
    if (this._onDocClick) document.removeEventListener("click", this._onDocClick);
    if (this._onDocKeydown) document.removeEventListener("keydown", this._onDocKeydown);
  },

  methods: {
    assetUrl,
    previewAssetUrl,
    panelOptionsForType,
    formatPersonsLabel,

    formatPackageCategory(type) {
      return formatPackageType(type, this.packageCategories);
    },

    applyBrandAndTheme(theme, business) {
      if (business?.name) {
        this.brandName = business.name;
        document.title = `Admin Dashboard | ${business.name}`;
      }
      this.brandLogoIcon = resolveLogoIcon(business);
      this.brandLogoUrl = String(business?.logoUrl || "").trim();
      applySiteTheme(theme, business);
    },

    applySettingsSnapshot(data) {
      const labels = resolveSiteLabels(data.labels);
      const business = { ...emptyBusiness(), ...(data.business || {}) };
      const theme = resolveSiteTheme(data.theme);
      const features = resolveSiteFeatures(data.features);
      const sections = resolveSiteSections(data.sections, labels).map(normalizeSectionForEditor);
      this.settings = {
        demo: Boolean(data.demo),
        business,
        labels,
        theme,
        features,
        sections
      };
      this.applyBrandAndTheme(theme, business);
    },

    showToast(message, isError = false) {
      this.toast = { visible: true, message, isError };
      clearTimeout(this.toastTimer);
      this.toastTimer = setTimeout(() => { this.toast.visible = false; }, 3800);
    },

    formatDateTime(iso) {
      if (!iso) return "—";
      const d = new Date(iso);
      return Number.isNaN(d.getTime()) ? iso : d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
    },

    coverSrc(pkg) {
      return packageCoverSrc(pkg, this.photos, "/");
    },

    coverAlt(pkg) {
      const photo = this.photos.find(p => p.id === pkg.imageId) || this.photos[0];
      return photo ? photo.alt : pkg.name;
    },

    /* ==================== AUTH & NAVIGATION ==================== */

    async login() {
      this.loginError = "";
      this.loginBusy = true;
      try {
        const data = await api("/api/admin/login", jsonRequest("POST", {
          username: this.loginForm.username.trim(),
          password: this.loginForm.password
        }));
        this.user = data.user;
        this.loginForm.password = "";
        await Promise.all([this.refreshDashboardStats(), this.switchTab("bookings")]);
      } catch (err) {
        this.loginError = err.message;
      } finally {
        this.loginBusy = false;
      }
    },

    async logout() {
      try { await api("/api/admin/logout", { method: "POST" }); } catch { /* ignore */ }
      this.user = null;
      this.revealAll = false;
      this.loginForm = { username: "", password: "" };
      this.loginError = "";
    },

    async refreshDashboardStats() {
      const data = await api("/api/admin/dashboard");
      if (data.stats) this.stats = data.stats;
      this.applySettingsSnapshot(data);
    },

    async switchTab(name) {
      this.tab = name;
      const loaders = {
        bookings: this.loadBookings,
        packages: this.loadPackages,
        photos: this.loadPhotos,
        testimonials: this.loadTestimonials,
        notifications: this.loadNotifications,
        settings: this.loadSettings
      };
      try {
        await loaders[name]?.();
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    /* ==================== BOOKINGS ==================== */

    async loadBookings() {
      const seq = ++this.bookingLoadSeq;
      const params = new URLSearchParams({
        range: this.bookingRange,
        tripRange: this.tripRange,
        status: this.bookingStatus,
        reveal: this.revealAll ? "1" : "0",
        page: String(this.bookingPage),
        pageSize: String(this.bookingPageSize)
      });
      const q = this.bookingSearch.trim();
      if (q) params.set("q", q);

      if (this.bookingRange === "today") {
        params.set("from", localStartOfTodayISO());
      } else if (this.bookingRange === "relative") {
        params.set("lastValue", String(Math.max(1, Number(this.bookingLastValue) || 1)));
        params.set("lastUnit", this.bookingLastUnit || "min");
      } else if (this.bookingRange === "custom") {
        const fromISO = localDateTimeToISO(this.bookingFromLocal, false);
        const toISO = localDateTimeToISO(this.bookingToLocal, true);
        if (fromISO) params.set("from", fromISO);
        if (toISO) params.set("to", toISO);
      }

      if (this.tripRange === "today") {
        params.set("tripFrom", localISODate(0));
      } else if (this.tripRange === "tomorrow") {
        params.set("tripFrom", localISODate(1));
      } else if (this.tripRange === "week") {
        params.set("tripFrom", localISODate(0));
        params.set("tripTo", localISODate(6));
      } else if (this.tripRange === "30d") {
        params.set("tripFrom", localISODate(0));
        params.set("tripTo", localISODate(29));
      } else if (this.tripRange === "custom") {
        if (this.tripFromDate) params.set("tripFrom", this.tripFromDate);
        if (this.tripToDate) params.set("tripTo", this.tripToDate);
      }

      const data = await api(`/api/admin/bookings?${params}`);
      if (seq !== this.bookingLoadSeq) return;
      this.bookings = data.bookings || [];
      if (data.stats) this.stats = data.stats;
      if (data.pagination) {
        this.bookingPagination = {
          page: Number(data.pagination.page) || 1,
          pageSize: Number(data.pagination.pageSize) || this.bookingPageSize,
          total: Number(data.pagination.total) || 0,
          totalPages: Math.max(1, Number(data.pagination.totalPages) || 1)
        };
        this.bookingPage = this.bookingPagination.page;
      }
    },

    toggleFilterPopover(which) {
      this.bookingDateFilterError = "";
      this.tripDateFilterError = "";
      this.activeFilterPopover = this.activeFilterPopover === which ? "" : which;
    },

    async setBookingRange(range) {
      this.bookingRange = range;
      this.activeFilterPopover = "";
      this.bookingDateFilterError = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async applyRelativePreset(value, unit) {
      this.bookingLastValue = value;
      this.bookingLastUnit = unit;
      this.bookingDateFilterMode = "relative";
      this.bookingRange = "relative";
      this.activeFilterPopover = "";
      this.bookingDateFilterError = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async applyRelativeFilter() {
      const val = Math.floor(Number(this.bookingLastValue));
      if (!Number.isFinite(val) || val < 1 || val > 10000) {
        this.bookingDateFilterError = "Enter a number between 1 and 10,000.";
        return;
      }
      this.bookingLastValue = val;
      this.bookingRange = "relative";
      this.activeFilterPopover = "";
      this.bookingDateFilterError = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async applyCustomDateFilter() {
      this.bookingDateFilterError = "";
      if (!this.bookingFromLocal && !this.bookingToLocal) {
        this.bookingDateFilterError = "Choose a start time, an end time, or both.";
        return;
      }
      if (this.bookingFromLocal && this.bookingToLocal && this.bookingFromLocal > this.bookingToLocal) {
        this.bookingDateFilterError = "Start time must be before or equal to end time.";
        return;
      }
      this.bookingRange = "custom";
      this.activeFilterPopover = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async clearBookingDateFilter() {
      this.bookingFromLocal = "";
      this.bookingToLocal = "";
      this.bookingDateFilterError = "";
      this.activeFilterPopover = "";
      this.bookingRange = "all";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async setTripRange(range) {
      this.tripRange = range;
      this.activeFilterPopover = "";
      this.tripDateFilterError = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async applyCustomTripDateFilter() {
      this.tripDateFilterError = "";
      if (!this.tripFromDate && !this.tripToDate) {
        this.tripDateFilterError = "Choose a start date, an end date, or both.";
        return;
      }
      if (this.tripFromDate && this.tripToDate && this.tripFromDate > this.tripToDate) {
        this.tripDateFilterError = "Start date must be on or before end date.";
        return;
      }
      this.tripRange = "custom";
      this.activeFilterPopover = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async clearTripDateFilter() {
      this.tripFromDate = "";
      this.tripToDate = "";
      this.tripDateFilterError = "";
      this.activeFilterPopover = "";
      this.tripRange = "all";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async clearAllBookingFilters() {
      clearTimeout(this.bookingSearchTimer);
      this.activeFilterPopover = "";
      this.bookingRange = "all";
      this.bookingDateFilterError = "";
      this.bookingFromLocal = "";
      this.bookingToLocal = "";
      this.tripRange = "all";
      this.tripDateFilterError = "";
      this.tripFromDate = "";
      this.tripToDate = "";
      this.bookingStatus = "all";
      this.bookingSearch = "";
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async onBookingStatusChange() {
      this.bookingPage = 1;
      await this.loadBookings();
    },

    onBookingSearchInput() {
      clearTimeout(this.bookingSearchTimer);
      this.bookingSearchTimer = setTimeout(() => {
        this.bookingPage = 1;
        this.loadBookings().catch(err => this.showToast(err.message, true));
      }, 250);
    },

    async applyBookingSearchNow() {
      clearTimeout(this.bookingSearchTimer);
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async onBookingPageSizeChange() {
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async goToBookingPage(page) {
      const target = Math.max(1, Math.min(this.bookingPagination.totalPages || 1, Number(page) || 1));
      if (target === this.bookingPage) return;
      this.bookingPage = target;
      await this.loadBookings();
    },

    async toggleRevealAll() {
      this.revealAll = !this.revealAll;
      this.bookingPage = 1;
      await this.loadBookings();
    },

    async openBooking(id, reveal = false) {
      try {
        const sameBooking = this.activeBooking && this.activeBooking.id === id;
        const data = await api(`/api/admin/bookings/${id}?reveal=${reveal ? "1" : "0"}`);
        this.activeBooking = data;
        this.activeBookingStatus = data.status;
        if (!sameBooking) {
          this.activeBookingNote = "";
        }
        if (!this.$refs.bookingDialog.open) this.$refs.bookingDialog.showModal();
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async toggleBookingReveal() {
      if (!this.activeBooking) return;
      await this.openBooking(this.activeBooking.id, Boolean(this.activeBooking.masked));
    },

    appendQuickAdminNote(chip) {
      const current = this.activeBookingNote.trim();
      this.activeBookingNote = current ? `${current}\n${chip}: ` : `${chip}: `;
      this.$nextTick(() => {
        const el = this.$refs.adminNoteInput;
        if (el) {
          el.focus();
          el.selectionStart = el.selectionEnd = el.value.length;
        }
      });
    },

    async saveBookingStatus() {
      if (!this.activeBooking || !this.canSaveBookingUpdate || this.bookingUpdateSaving) return;
      const statusChanged = this.activeBookingStatus !== this.activeBooking.status;
      const note = this.activeBookingNote.trim();
      this.bookingUpdateSaving = true;
      try {
        const updated = await api(`/api/admin/bookings/${this.activeBooking.id}`, jsonRequest("PATCH", {
          status: this.activeBookingStatus,
          note,
          reveal: !this.activeBooking.masked
        }));
        this.activeBooking = updated;
        this.activeBookingStatus = updated.status;
        this.activeBookingNote = "";
        if (statusChanged && note) {
          this.showToast(`Status updated to ${updated.status} and note saved.`);
        } else if (statusChanged) {
          this.showToast(`Booking status updated to ${updated.status}.`);
        } else {
          this.showToast("Internal note added.");
        }
        await this.loadBookings();
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        this.bookingUpdateSaving = false;
      }
    },

    async deleteBooking(booking) {
      if (!booking || inFlightDeletes.has(`booking:${booking.id}`)) return;
      inFlightDeletes.add(`booking:${booking.id}`);
      try {
        await api(`/api/admin/bookings/${booking.id}`, { method: "DELETE" });
        if (this.$refs.bookingDialog.open && this.activeBooking?.id === booking.id) {
          this.$refs.bookingDialog.close();
        }
        this.showToast(`Deleted booking ${booking.reference}.`);
        await this.loadBookings();
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        inFlightDeletes.delete(`booking:${booking.id}`);
      }
    },

    /* ==================== PACKAGES ==================== */

    async loadPackages() {
      const data = await api("/api/admin/packages");
      this.packages = data.packages || [];
      this.photos = data.photos || [];
    },

    openPackageModal(pkg) {
      this.pkgFormError = "";
      const defaultType = this.packageCategories[0]?.value || "sightseeing";
      if (pkg) {
        this.pkgForm = {
          id: pkg.id,
          packageType: pkg.packageType || defaultType,
          persons: pkg.persons || 1,
          name: pkg.name || "",
          duration: pkg.duration || "",
          timing: pkg.timing || "",
          summary: pkg.summary || "",
          reportingPoint: pkg.reportingPoint || "",
          importantNotes: pkg.importantNotes || "",
          imageId: pkg.imageId || this.photos[0]?.id || "",
          imageUrl: pkg.imageUrl || "",
          active: pkg.active !== false,
          pricing: pkg.pricing?.length ? pkg.pricing.map(t => ({ ...t })) : [{ label: "Standard", price: "" }],
          highlights: pkg.highlights?.length ? [...pkg.highlights] : [""],
          exclusions: Array.isArray(pkg.exclusions) ? [...pkg.exclusions] : [],
          itinerary: Array.isArray(pkg.itinerary)
            ? pkg.itinerary.map(day => ({
              title: day.title || "",
              facilities: day.facilities || "",
              stops: Array.isArray(day.stops) && day.stops.length
                ? day.stops.map(s => ({ time: s.time || "", detail: s.detail || "" }))
                : [{ time: "", detail: "" }]
            }))
            : []
        };
      } else {
        this.pkgForm = emptyPackageForm(this.photos[0]?.id || "", defaultType);
      }
      this.timingPicker = parsePackageTiming(this.pkgForm.timing);
      this.timingPickerOpen = true;
      if (!this.$refs.packageDialog.open) this.$refs.packageDialog.showModal();
    },

    addPricingRow() {
      if (this.pkgForm.pricing.length >= MAX_PRICING_TIERS) {
        this.showToast(`Up to ${MAX_PRICING_TIERS} pricing tiers per package.`, true);
        return;
      }
      this.pkgForm.pricing.push({ label: "", price: "" });
    },

    addInclusionRow() {
      if (this.pkgForm.highlights.length >= MAX_HIGHLIGHTS) {
        this.showToast(`Up to ${MAX_HIGHLIGHTS} inclusions per package.`, true);
        return;
      }
      this.pkgForm.highlights.push("");
    },

    addExclusionRow() {
      if (this.pkgForm.exclusions.length >= MAX_EXCLUSIONS) {
        this.showToast(`Up to ${MAX_EXCLUSIONS} exclusions per package.`, true);
        return;
      }
      this.pkgForm.exclusions.push("");
    },

    addItineraryDay() {
      if (this.pkgForm.itinerary.length >= MAX_ITINERARY_DAYS) {
        this.showToast(`Up to ${MAX_ITINERARY_DAYS} itinerary days per package.`, true);
        return;
      }
      const nextNum = this.pkgForm.itinerary.length + 1;
      this.pkgForm.itinerary.push({
        title: `Day ${nextNum}`,
        facilities: "",
        stops: [{ time: "", detail: "" }]
      });
    },

    removeItineraryDay(idx) {
      this.pkgForm.itinerary.splice(idx, 1);
    },

    moveItineraryDay(idx, delta) {
      const target = idx + delta;
      if (target < 0 || target >= this.pkgForm.itinerary.length) return;
      const list = this.pkgForm.itinerary;
      [list[idx], list[target]] = [list[target], list[idx]];
    },

    addItineraryStop(dayIdx) {
      const day = this.pkgForm.itinerary[dayIdx];
      if (!day) return;
      if (day.stops.length >= MAX_STOPS_PER_DAY) {
        this.showToast(`Up to ${MAX_STOPS_PER_DAY} stops per day.`, true);
        return;
      }
      day.stops.push({ time: "", detail: "" });
    },

    removeItineraryStop(dayIdx, stopIdx) {
      const day = this.pkgForm.itinerary[dayIdx];
      if (!day) return;
      day.stops.splice(stopIdx, 1);
    },

    selectPackagePhoto(photoId) {
      this.pkgForm.imageId = photoId;
      this.pkgForm.imageUrl = "";
    },

    toggleTimingPicker() {
      this.timingPickerOpen = !this.timingPickerOpen;
      if (this.timingPickerOpen) {
        this.timingPicker = parsePackageTiming(this.pkgForm.timing);
      }
    },

    onTimingPickerChange() {
      const p = this.timingPicker;
      if (p.startDate && p.endDate && p.endDate < p.startDate) p.endDate = p.startDate;
      if (p.endDate) p.nextDay = false;
      this.pkgForm.timing = formatPackageTiming(p);
    },

    clearTimingPicker() {
      this.timingPicker = emptyTimingPicker();
      this.pkgForm.timing = "";
    },

    async uploadPackagePhoto(event) {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return;
      try {
        const category = formatPackageType(this.pkgForm.packageType, this.packageCategories);
        const photo = await uploadPhotoFile(file, "packages", category);
        this.photos.push(photo);
        this.pkgForm.imageId = photo.id;
        this.pkgForm.imageUrl = "";
        this.showToast("Photo uploaded and selected.");
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async savePackage() {
      this.pkgFormError = "";
      this.pkgSaving = true;
      const f = this.pkgForm;
      const payload = {
        name: f.name.trim(),
        packageType: f.packageType,
        persons: Number.parseInt(f.persons, 10) || 0,
        duration: f.duration.trim(),
        timing: f.timing.trim(),
        summary: f.summary.trim(),
        reportingPoint: f.reportingPoint.trim(),
        importantNotes: f.importantNotes.trim(),
        imageId: f.imageId,
        imageUrl: f.imageUrl.trim(),
        pricing: f.pricing
          .map(t => ({ label: t.label.trim(), price: t.price.trim() }))
          .filter(t => t.label || t.price),
        highlights: f.highlights.map(h => h.trim()).filter(Boolean),
        exclusions: f.exclusions.map(ex => ex.trim()).filter(Boolean),
        itinerary: f.itinerary
          .map(day => ({
            title: String(day.title || "").trim(),
            facilities: String(day.facilities || "").trim(),
            stops: (Array.isArray(day.stops) ? day.stops : [])
              .map(s => ({ time: String(s.time || "").trim(), detail: String(s.detail || "").trim() }))
              .filter(s => s.time || s.detail)
          }))
          .filter(day => day.title || day.facilities || day.stops.length),
        active: Boolean(f.active)
      };
      const isEdit = Boolean(f.id);
      const url = isEdit ? `/api/admin/packages/${encodeURIComponent(f.id)}` : "/api/admin/packages";
      try {
        await api(url, jsonRequest(isEdit ? "PUT" : "POST", payload));
        this.$refs.packageDialog.close();
        this.showToast(isEdit ? "Package updated." : "Package created.");
        await Promise.all([this.loadPackages(), this.refreshDashboardStats()]);
      } catch (err) {
        this.pkgFormError = err.message;
      } finally {
        this.pkgSaving = false;
      }
    },

    async togglePackageActive(pkg) {
      try {
        const nextActive = pkg.active === false;
        const payload = {
          name: pkg.name || "",
          packageType: pkg.packageType || "",
          persons: Number(pkg.persons) || 0,
          duration: pkg.duration || "",
          timing: pkg.timing || "",
          summary: pkg.summary || "",
          reportingPoint: pkg.reportingPoint || "",
          importantNotes: pkg.importantNotes || "",
          imageId: pkg.imageId || "",
          imageUrl: pkg.imageUrl || "",
          pricing: Array.isArray(pkg.pricing) ? pkg.pricing : [],
          highlights: Array.isArray(pkg.highlights) ? pkg.highlights : [],
          exclusions: Array.isArray(pkg.exclusions) ? pkg.exclusions : [],
          itinerary: Array.isArray(pkg.itinerary) ? pkg.itinerary : [],
          active: nextActive
        };
        await api(`/api/admin/packages/${encodeURIComponent(pkg.id)}`, jsonRequest("PUT", payload));
        this.showToast(nextActive ? `"${pkg.name}" is now visible on the website.` : `"${pkg.name}" is now hidden from the website.`);
        await Promise.all([this.loadPackages(), this.refreshDashboardStats()]);
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async movePackage(index, delta) {
      const target = index + delta;
      if (target < 0 || target >= this.packages.length) return;
      const next = [...this.packages];
      [next[index], next[target]] = [next[target], next[index]];
      try {
        const res = await api("/api/admin/packages/order", jsonRequest("PUT", { ids: next.map(p => p.id) }));
        this.packages = res.packages || next;
        this.showToast("Package order updated.");
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async deletePackage(pkg) {
      if (!pkg || inFlightDeletes.has(`package:${pkg.id}`)) return;
      inFlightDeletes.add(`package:${pkg.id}`);
      try {
        await api(`/api/admin/packages/${encodeURIComponent(pkg.id)}`, { method: "DELETE" });
        this.showToast(`Deleted "${pkg.name}".`);
        await Promise.all([this.loadPackages(), this.refreshDashboardStats()]);
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        inFlightDeletes.delete(`package:${pkg.id}`);
      }
    },

    /* ==================== PHOTOS ==================== */

    syncPhotoSelections() {
      const validIds = new Set(this.photos.map(p => p.id));
      this.selectedPhotoIds = this.selectedPhotoIds.filter(id => validIds.has(id));

      const choiceKeys = new Set(this.photoLabelChoices.map(opt => opt.value));
      if (this.uploadPhotoLabelChoice && this.uploadPhotoLabelChoice !== NEW_PHOTO_LABEL && !choiceKeys.has(this.uploadPhotoLabelChoice)) {
        this.uploadPhotoLabelChoice = "";
      }
      if (this.bulkPhotoLabelChoice && this.bulkPhotoLabelChoice !== "__pick__" && this.bulkPhotoLabelChoice !== NEW_PHOTO_LABEL && !choiceKeys.has(this.bulkPhotoLabelChoice)) {
        this.bulkPhotoLabelChoice = "__pick__";
      }

      const filterKeys = new Set(this.photoFilterLabelOptions.map(opt => opt.value));
      if (this.photoLabelFilter !== "all") {
        const isValidUnlabeled = this.photoLabelFilter === NO_PHOTO_LABEL && this.photoCounts.unlabeled > 0;
        if (!isValidUnlabeled && !filterKeys.has(this.photoLabelFilter)) {
          this.photoLabelFilter = "all";
        }
      }

      const totalPages = Math.max(1, Math.ceil(this.filteredPhotos.length / Math.max(1, this.photoPageSize)));
      if (this.photoPage > totalPages) this.photoPage = totalPages;
    },

    async loadPhotos() {
      const data = await api("/api/admin/photos");
      this.photos = data.photos || [];
      this.syncPhotoSelections();
    },

    onUploadLabelChoiceChange() {
      if (this.uploadPhotoLabelChoice === NEW_PHOTO_LABEL) {
        this.$nextTick(() => this.$refs.uploadNewLabelInput?.focus());
      } else {
        this.uploadPhotoNewLabel = "";
      }
    },

    onPhotoModalLabelChoiceChange() {
      if (this.photoForm.labelChoice === NEW_PHOTO_LABEL) {
        this.$nextTick(() => this.$refs.photoModalNewLabelInput?.focus());
      } else {
        this.photoForm.newLabel = "";
      }
    },

    onBulkLabelChoiceChange() {
      if (this.bulkPhotoLabelChoice === NEW_PHOTO_LABEL) {
        this.$nextTick(() => this.$refs.bulkNewLabelInput?.focus());
      } else {
        this.bulkPhotoNewLabel = "";
      }
    },

    onPhotoFilterChange() {
      this.photoPage = 1;
    },

    clearPhotoFilters() {
      this.photoSearch = "";
      this.photoLabelFilter = "all";
      this.photoVisibilityFilter = "all";
      this.photoPage = 1;
    },

    goToPhotoPage(page) {
      const target = Math.max(1, Math.min(this.photoPagination.totalPages, Number(page) || 1));
      this.photoPage = target;
    },

    onPhotoPageSizeChange() {
      this.photoPage = 1;
    },

    async uploadPhotos(event) {
      const files = [...(event.target.files || [])];
      event.target.value = "";
      if (!files.length) return;
      const resolved = resolveLabelSelection(
        this.uploadPhotoLabelChoice,
        this.uploadPhotoNewLabel,
        this.photoLabelChoices
      );
      if (!resolved.ok) {
        this.showToast(resolved.error, true);
        this.$nextTick(() => this.$refs.uploadNewLabelInput?.focus());
        return;
      }
      const category = resolved.value;
      const createdNew = this.uploadPhotoLabelChoice === NEW_PHOTO_LABEL && Boolean(category);
      this.photosUploading = true;
      let uploaded = 0;
      try {
        for (const file of files) {
          try {
            await uploadPhotoFile(file, "home", category);
            uploaded++;
          } catch (err) {
            this.showToast(`${file.name}: ${err.message}`, true);
          }
        }
        if (uploaded > 0) {
          const labelNote = category ? ` with label "${category}"` : "";
          this.showToast(`Uploaded ${uploaded} photo${uploaded === 1 ? "" : "s"}${labelNote}.`);
          await this.loadPhotos();
          if (createdNew) {
            this.uploadPhotoLabelChoice = category;
            this.uploadPhotoNewLabel = "";
          }
        }
      } finally {
        this.photosUploading = false;
      }
    },

    openPhotoModal(photo) {
      if (!photo) return;
      this.photoFormError = "";
      const currentLabel = normalizePhotoCategory(photo.category);
      const matched = this.photoLabelChoices.find(
        opt => opt.value.toLowerCase() === currentLabel.toLowerCase()
      );
      this.photoForm = {
        id: photo.id,
        src: photo.src,
        alt: photo.alt || "",
        labelChoice: matched ? matched.value : currentLabel ? NEW_PHOTO_LABEL : "",
        newLabel: matched ? "" : currentLabel,
        enabled: Boolean(photo.enabled)
      };
      if (!this.$refs.photoDialog.open) this.$refs.photoDialog.showModal();
    },

    async savePhotoModal() {
      this.photoFormError = "";
      const f = this.photoForm;
      const nextAlt = f.alt.trim();
      if (!nextAlt) {
        this.photoFormError = "Please enter a caption / alt text for this photo.";
        return;
      }
      const resolved = resolveLabelSelection(f.labelChoice, f.newLabel, this.photoLabelChoices);
      if (!resolved.ok) {
        this.photoFormError = resolved.error;
        this.$nextTick(() => this.$refs.photoModalNewLabelInput?.focus());
        return;
      }
      this.photoSaving = true;
      try {
        const updated = await api(
          `/api/admin/photos/${encodeURIComponent(f.id)}`,
          jsonRequest("PATCH", {
            alt: nextAlt,
            category: resolved.value,
            enabled: Boolean(f.enabled)
          })
        );
        const idx = this.photos.findIndex(p => p.id === f.id);
        if (idx !== -1) {
          this.photos.splice(idx, 1, { ...this.photos[idx], ...updated });
        }
        this.syncPhotoSelections();
        this.$refs.photoDialog.close();
        this.showToast("Photo details saved.");
      } catch (err) {
        this.photoFormError = err.message;
      } finally {
        this.photoSaving = false;
      }
    },

    async togglePhotoVisible(photo) {
      const nextVal = !photo.enabled;
      try {
        const updated = await api(
          `/api/admin/photos/${encodeURIComponent(photo.id)}`,
          jsonRequest("PATCH", { enabled: nextVal })
        );
        photo.enabled = updated.enabled ?? nextVal;
        this.showToast(photo.enabled ? "Photo shown on Home & Gallery." : "Photo hidden from Home & Gallery.");
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async movePhotoById(photoId, delta) {
      if (this.photosFilterActive) return;
      const index = this.photos.findIndex(p => p.id === photoId);
      const target = index + delta;
      if (index < 0 || target < 0 || target >= this.photos.length) return;
      const next = [...this.photos];
      [next[index], next[target]] = [next[target], next[index]];
      try {
        const res = await api("/api/admin/photos/order", jsonRequest("PUT", { ids: next.map(p => p.id) }));
        this.photos = res.photos || next;
        this.showToast("Photo order updated.");
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async deletePhoto(photo) {
      const lockKey = `photo:${photo.id}`;
      if (inFlightDeletes.has(lockKey)) return;
      if (!window.confirm(`Delete photo "${photo.alt}"? This permanently removes the image.`)) return;
      inFlightDeletes.add(lockKey);
      try {
        await api(`/api/admin/photos/${encodeURIComponent(photo.id)}`, { method: "DELETE" });
        if (this.photoForm.id === photo.id && this.$refs.photoDialog?.open) {
          this.$refs.photoDialog.close();
        }
        this.showToast("Photo deleted.");
        await this.loadPhotos();
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        inFlightDeletes.delete(lockKey);
      }
    },

    togglePhotoSelected(photoId) {
      const idx = this.selectedPhotoIds.indexOf(photoId);
      if (idx === -1) {
        this.selectedPhotoIds = [...this.selectedPhotoIds, photoId];
      } else {
        this.selectedPhotoIds = this.selectedPhotoIds.filter(id => id !== photoId);
      }
    },

    toggleSelectPagePhotos() {
      const pageIds = this.paginatedPhotos.map(p => p.id);
      if (this.allPagePhotosSelected) {
        const removeSet = new Set(pageIds);
        this.selectedPhotoIds = this.selectedPhotoIds.filter(id => !removeSet.has(id));
      } else {
        const next = new Set(this.selectedPhotoIds);
        for (const id of pageIds) next.add(id);
        this.selectedPhotoIds = [...next];
      }
    },

    selectAllFilteredPhotos() {
      const next = new Set(this.selectedPhotoIds);
      for (const p of this.filteredPhotos) next.add(p.id);
      this.selectedPhotoIds = [...next];
    },

    clearPhotoSelection() {
      this.selectedPhotoIds = [];
      this.bulkPhotoLabelChoice = "__pick__";
      this.bulkPhotoNewLabel = "";
    },

    async applyBulkPhotoLabel() {
      if (!this.selectedPhotoIds.length || this.bulkPhotoBusy || this.bulkPhotoLabelChoice === "__pick__") return;
      const resolved = resolveLabelSelection(
        this.bulkPhotoLabelChoice,
        this.bulkPhotoNewLabel,
        this.photoLabelChoices
      );
      if (!resolved.ok) {
        this.showToast(resolved.error, true);
        this.$nextTick(() => this.$refs.bulkNewLabelInput?.focus());
        return;
      }
      const nextCategory = resolved.value;
      const targetIds = [...this.selectedPhotoIds];
      this.bulkPhotoBusy = true;
      let updatedCount = 0;
      let firstError = "";
      try {
        for (const id of targetIds) {
          const photo = this.photos.find(p => p.id === id);
          if (!photo) continue;
          if (normalizePhotoCategory(photo.category) === nextCategory) {
            updatedCount++;
            continue;
          }
          try {
            const updated = await api(
              `/api/admin/photos/${encodeURIComponent(id)}`,
              jsonRequest("PATCH", { category: nextCategory })
            );
            photo.category = updated.category ?? nextCategory;
            updatedCount++;
          } catch (err) {
            if (!firstError) firstError = err.message;
          }
        }
        this.bulkPhotoLabelChoice = "__pick__";
        this.bulkPhotoNewLabel = "";
        this.syncPhotoSelections();
        const labelDesc = nextCategory ? `"${nextCategory}"` : "No label";
        if (firstError) {
          this.showToast(`Updated ${updatedCount} of ${targetIds.length} photos (${firstError}).`, true);
        } else {
          this.showToast(`Set label ${labelDesc} on ${updatedCount} photo${updatedCount === 1 ? "" : "s"}.`);
        }
      } finally {
        this.bulkPhotoBusy = false;
      }
    },

    async applyBulkPhotoVisibility(nextEnabled) {
      if (!this.selectedPhotoIds.length || this.bulkPhotoBusy) return;
      const targetIds = [...this.selectedPhotoIds];
      this.bulkPhotoBusy = true;
      let updatedCount = 0;
      let skippedCount = 0;
      let firstError = "";
      try {
        for (const id of targetIds) {
          const photo = this.photos.find(p => p.id === id);
          if (!photo || Boolean(photo.enabled) === nextEnabled) continue;
          try {
            const updated = await api(
              `/api/admin/photos/${encodeURIComponent(id)}`,
              jsonRequest("PATCH", { enabled: nextEnabled })
            );
            photo.enabled = updated.enabled ?? nextEnabled;
            updatedCount++;
          } catch (err) {
            skippedCount++;
            if (!firstError) firstError = err.message;
          }
        }
        this.syncPhotoSelections();
        const verb = nextEnabled ? "Shown" : "Hidden";
        if (skippedCount > 0) {
          this.showToast(`${verb} ${updatedCount} photo${updatedCount === 1 ? "" : "s"}; ${skippedCount} skipped (${firstError}).`, true);
        } else if (updatedCount === 0) {
          this.showToast(nextEnabled ? "Selected photos are already visible." : "Selected photos are already hidden.");
        } else {
          this.showToast(`${verb} ${updatedCount} photo${updatedCount === 1 ? "" : "s"}.`);
        }
      } finally {
        this.bulkPhotoBusy = false;
      }
    },

    async deleteSelectedPhotos() {
      if (!this.selectedPhotoIds.length || this.bulkPhotoBusy) return;
      const targetIds = [...this.selectedPhotoIds];
      const count = targetIds.length;
      if (!window.confirm(`Delete ${count} selected photo${count === 1 ? "" : "s"}? This permanently removes the image file${count === 1 ? "" : "s"}.`)) {
        return;
      }
      this.bulkPhotoBusy = true;
      let deletedCount = 0;
      const failedIds = [];
      let firstError = "";
      try {
        for (const id of targetIds) {
          try {
            await api(`/api/admin/photos/${encodeURIComponent(id)}`, { method: "DELETE" });
            deletedCount++;
          } catch (err) {
            failedIds.push(id);
            if (!firstError) firstError = err.message;
          }
        }
        await this.loadPhotos();
        this.selectedPhotoIds = failedIds.filter(id => this.photos.some(p => p.id === id));
        if (failedIds.length > 0) {
          this.showToast(`Deleted ${deletedCount} of ${count} photos. ${failedIds.length} kept (${firstError}).`, true);
        } else {
          this.showToast(`Deleted ${deletedCount} photo${deletedCount === 1 ? "" : "s"}.`);
        }
      } finally {
        this.bulkPhotoBusy = false;
      }
    },

    /* ==================== TESTIMONIALS ==================== */

    async loadTestimonials() {
      const data = await api("/api/admin/testimonials");
      this.testimonials = data.testimonials || [];
    },

    testimonialRating(item) {
      return Number.isInteger(item.rating) ? item.rating : 5;
    },

    openTestimonialModal(item) {
      this.testimonialFormError = "";
      this.testimonialForm = item
        ? {
            id: item.id,
            quote: item.quote || "",
            author: item.author || "",
            meta: item.meta || "",
            rating: this.testimonialRating(item),
            active: item.active !== false
          }
        : emptyTestimonialForm();
      if (!this.$refs.testimonialDialog.open) this.$refs.testimonialDialog.showModal();
    },

    async saveTestimonial() {
      this.testimonialFormError = "";
      this.testimonialSaving = true;
      const f = this.testimonialForm;
      const payload = {
        quote: f.quote.trim(),
        author: f.author.trim(),
        meta: f.meta.trim(),
        rating: Number.parseInt(f.rating, 10),
        active: Boolean(f.active)
      };
      if (Number.isNaN(payload.rating)) payload.rating = 5;
      const isEdit = Boolean(f.id);
      const url = isEdit ? `/api/admin/testimonials/${encodeURIComponent(f.id)}` : "/api/admin/testimonials";
      try {
        await api(url, jsonRequest(isEdit ? "PUT" : "POST", payload));
        this.$refs.testimonialDialog.close();
        this.showToast(isEdit ? "Testimonial updated." : "Testimonial added.");
        await this.loadTestimonials();
      } catch (err) {
        this.testimonialFormError = err.message;
      } finally {
        this.testimonialSaving = false;
      }
    },

    async toggleTestimonialActive(item) {
      try {
        await api(`/api/admin/testimonials/${encodeURIComponent(item.id)}`, jsonRequest("PUT", {
          quote: item.quote,
          author: item.author || "",
          meta: item.meta || "",
          rating: this.testimonialRating(item),
          active: !item.active
        }));
        this.showToast(item.active ? "Testimonial hidden from homepage." : "Testimonial shown on homepage.");
        await this.loadTestimonials();
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async moveTestimonial(index, delta) {
      const target = index + delta;
      if (target < 0 || target >= this.testimonials.length) return;
      const next = [...this.testimonials];
      [next[index], next[target]] = [next[target], next[index]];
      try {
        const res = await api("/api/admin/testimonials/order", jsonRequest("PUT", { ids: next.map(t => t.id) }));
        this.testimonials = res.testimonials || next;
        this.showToast("Testimonial order updated.");
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    async deleteTestimonial(item) {
      const label = item.author ? `by ${item.author}` : "this review";
      if (!window.confirm(`Delete testimonial ${label}?`)) return;
      try {
        await api(`/api/admin/testimonials/${encodeURIComponent(item.id)}`, { method: "DELETE" });
        this.showToast("Testimonial deleted.");
        await this.loadTestimonials();
      } catch (err) {
        this.showToast(err.message, true);
      }
    },

    /* ==================== NOTIFICATIONS ==================== */

    async loadNotifications() {
      const data = await api("/api/admin/notifications");
      this.notifications = Array.isArray(data.channels) ? data.channels : [];
      for (const ch of this.notifications) {
        if (!this.notifyUi[ch.id]) {
          this.notifyUi[ch.id] = { to: "", sending: false, result: "", isError: false };
        }
      }
    },

    async refreshNotifications() {
      this.notificationsRefreshing = true;
      try {
        await this.loadNotifications();
        this.showToast("Notification channel statuses refreshed.");
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        this.notificationsRefreshing = false;
      }
    },

    channelIcon(id) {
      return id === "email" ? "mail" : id === "whatsapp" ? "message" : "bell";
    },

    channelBadge(ch) {
      if (ch.enabled && ch.configured) return { label: "Active", cls: "status-confirmed" };
      if (ch.enabled) return { label: "Needs setup", cls: "status-pending" };
      return { label: "Disabled", cls: "notify-badge-disabled" };
    },

    safeInputType(type) {
      return ["email", "tel", "text", "url"].includes(type) ? type : "text";
    },

    formatRecipients(ch) {
      return Array.isArray(ch.recipients) && ch.recipients.length ? ch.recipients.join(", ") : "Not configured";
    },

    async sendTestNotification(ch) {
      const ui = this.notifyUi[ch.id];
      ui.result = "";
      ui.isError = false;
      ui.sending = true;
      try {
        const data = await api(`/api/admin/notifications/${encodeURIComponent(ch.id)}/test`, jsonRequest("POST", {
          to: ui.to.trim()
        }));
        ui.result = data.message || `Test sent to ${data.recipient}.`;
        this.showToast(ui.result);
      } catch (err) {
        ui.result = err.message;
        ui.isError = true;
        this.showToast(err.message, true);
      } finally {
        ui.sending = false;
      }
    },

    /* ==================== SETTINGS, THEME, SECTIONS & PASSWORD ==================== */

    async loadSettings() {
      const data = await api("/api/admin/settings");
      this.applySettingsSnapshot(data);
    },

    async uploadLogo(event) {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (!file) return;
      this.logoUploading = true;
      try {
        const res = await uploadLogoFile(file);
        this.settings.business.logoUrl = res.logoUrl || "";
        this.applyBrandAndTheme(this.settings.theme, this.settings.business);
        this.showToast("Logo uploaded. Click Save all settings to publish.");
      } catch (err) {
        this.showToast(err.message, true);
      } finally {
        this.logoUploading = false;
      }
    },

    clearLogoUrl() {
      this.settings.business.logoUrl = "";
      this.applyBrandAndTheme(this.settings.theme, this.settings.business);
    },

    selectLogoIcon(iconId) {
      this.settings.business.logoIcon = iconId;
      this.applyBrandAndTheme(this.settings.theme, this.settings.business);
    },

    applyThemePreset(preset) {
      this.settings.theme = {
        preset: preset.id,
        primary: preset.primary,
        primaryDark: preset.primaryDark,
        header: preset.header,
        background: preset.background,
        buttonBg: preset.buttonBg,
        accent: preset.accent,
        ink: preset.ink
      };
      this.applyBrandAndTheme(this.settings.theme, this.settings.business);
    },

    onThemeColorEdit() {
      this.settings.theme.preset = "custom";
      this.applyBrandAndTheme(this.settings.theme, this.settings.business);
    },

    resetTheme() {
      this.settings.theme = { ...DEFAULT_SITE_THEME };
      this.applyBrandAndTheme(this.settings.theme, this.settings.business);
      this.showToast("Theme reset to default. Click Save to publish.");
    },

    addPackageCategory() {
      if (this.settings.features.packageCategories.length >= 12) {
        this.showToast("Up to 12 package categories allowed.", true);
        return;
      }
      this.settings.features.packageCategories.push({ value: "", label: "" });
    },

    removePackageCategory(idx) {
      if (this.settings.features.packageCategories.length <= 1) return;
      this.settings.features.packageCategories.splice(idx, 1);
    },

    syncCategorySlug(cat) {
      if (!cat.value && cat.label) {
        cat.value = cat.label.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 40);
      }
    },

    moveSection(index, delta) {
      const target = index + delta;
      const list = this.settings.sections;
      if (target < 0 || target >= list.length) return;
      [list[index], list[target]] = [list[target], list[index]];
    },

    isRemovableSection(sec) {
      if (!sec || this.settings.sections.length <= 1) return false;
      return sec.type === "faq" || sec.type === "info";
    },

    addSection() {
      if (this.settings.sections.length >= 16) {
        this.showToast("Up to 16 page sections allowed.", true);
        return;
      }
      const allowed = this.addableSectionOptions.map(o => o.type);
      const type = allowed.includes(this.newSectionType) ? this.newSectionType : (allowed[0] || "info");
      const existingIds = new Set(this.settings.sections.map(s => s.id));
      const baseId = type === "hero" ? "home" : type;
      let id = baseId;
      let n = 2;
      while (existingIds.has(id)) {
        id = `${baseId}-${n++}`;
      }
      const defaultMeta = {
        info: { navLabel: "About", panel: "shared/info", config: emptyInfoConfig() },
        faq: { navLabel: "FAQs", panel: "shared/faq", config: emptyFaqConfig() },
        hero: { navLabel: this.settings.labels.navHome || "Home", panel: "shared/hero" },
        packages: { navLabel: this.settings.labels.navPackages || "Packages", panel: "boat/packages" },
        gallery: { navLabel: this.settings.labels.navGallery || "Photo gallery", panel: "shared/gallery" },
        booking: { navLabel: this.settings.labels.navBooking || "Booking", panel: "boat/booking" },
        contact: { navLabel: this.settings.labels.navContact || "Contact us", panel: "shared/contact" }
      }[type] || { navLabel: "Section", panel: "shared/info", config: emptyInfoConfig() };

      const entry = {
        id,
        type,
        panel: defaultMeta.panel,
        enabled: true,
        showInNav: true,
        navLabel: defaultMeta.navLabel
      };
      if (defaultMeta.config) entry.config = defaultMeta.config;

      const contactIdx = this.settings.sections.findIndex(s => s.type === "contact");
      if (type === "hero") {
        this.settings.sections.unshift(entry);
      } else if (type !== "contact" && contactIdx >= 0) {
        this.settings.sections.splice(contactIdx, 0, entry);
      } else {
        this.settings.sections.push(entry);
      }
      if (!this.addableSectionOptions.some(o => o.type === this.newSectionType)) {
        this.newSectionType = this.addableSectionOptions[0]?.type || "info";
      }
      const label = SECTION_TYPE_LABELS[type] || type;
      this.showToast(`${label} section added. Edit details below and click Save Settings to publish.`);
    },

    removeSection(index) {
      if (this.settings.sections.length <= 1) return;
      this.settings.sections.splice(index, 1);
    },

    addFaqItem(sec) {
      if (!sec.config) sec.config = emptyFaqConfig();
      if (!Array.isArray(sec.config.items)) sec.config.items = [];
      if (sec.config.items.length >= 20) {
        this.showToast("Up to 20 FAQ questions per section.", true);
        return;
      }
      sec.config.items.push({ q: "", a: "" });
    },

    removeFaqItem(sec, idx) {
      if (!sec.config?.items) return;
      sec.config.items.splice(idx, 1);
    },

    addInfoItem(sec) {
      if (!sec.config) sec.config = emptyInfoConfig();
      if (!Array.isArray(sec.config.items)) sec.config.items = [];
      if (sec.config.items.length >= 12) {
        this.showToast("Up to 12 highlight cards per section.", true);
        return;
      }
      sec.config.items.push({ title: "", detail: "" });
    },

    removeInfoItem(sec, idx) {
      if (!sec.config?.items) return;
      sec.config.items.splice(idx, 1);
    },

    resetSections() {
      this.settings.sections = DEFAULT_SITE_SECTIONS.map(normalizeSectionForEditor);
      this.showToast("Sections reset to defaults. Click Save to publish.");
    },

    panelDescription(sec) {
      const opt = panelOptionsForType(sec.type).find(o => o.id === sec.panel);
      return opt?.description || "";
    },

    resetLabels() {
      this.settings.labels = { ...DEFAULT_SITE_LABELS };
      this.showToast("Header & section titles reset to defaults. Click Save to publish.");
    },

    async saveSettings() {
      this.settingsError = "";
      this.settingsSaving = true;
      const trimValues = obj => Object.fromEntries(Object.entries(obj).map(([k, v]) => [k, String(v ?? "").trim()]));
      const labelsPayload = trimValues(this.settings.labels);
      const navSyncMap = { hero: "navHome", packages: "navPackages", gallery: "navGallery", booking: "navBooking", contact: "navContact" };
      const sectionsPayload = this.settings.sections.map(sec => {
        const navLabel = String(sec.navLabel || "").trim();
        if (navSyncMap[sec.type] && navLabel) {
          labelsPayload[navSyncMap[sec.type]] = navLabel;
        }
        const clean = {
          id: String(sec.id || "").trim().toLowerCase(),
          type: String(sec.type || "").trim().toLowerCase(),
          panel: String(sec.panel || "").trim().toLowerCase(),
          enabled: Boolean(sec.enabled),
          showInNav: Boolean(sec.showInNav),
          navLabel
        };
        if (clean.type === "faq" && sec.config && typeof sec.config === "object") {
          clean.config = {
            eyebrow: String(sec.config.eyebrow || "").trim(),
            title: String(sec.config.title || "").trim(),
            subtitle: String(sec.config.subtitle || "").trim(),
            items: (Array.isArray(sec.config.items) ? sec.config.items : [])
              .map(it => ({ q: String(it?.q || "").trim(), a: String(it?.a || "").trim() }))
              .filter(it => it.q && it.a)
          };
        } else if (clean.type === "info" && sec.config && typeof sec.config === "object") {
          clean.config = {
            eyebrow: String(sec.config.eyebrow || "").trim(),
            title: String(sec.config.title || "").trim(),
            subtitle: String(sec.config.subtitle || "").trim(),
            body: String(sec.config.body || "").trim(),
            showCta: sec.config.showCta !== false,
            items: (Array.isArray(sec.config.items) ? sec.config.items : [])
              .map(it => ({ title: String(it?.title || "").trim(), detail: String(it?.detail || "").trim() }))
              .filter(it => it.title || it.detail)
          };
        } else if (sec.config && typeof sec.config === "object") {
          clean.config = sec.config;
        }
        return clean;
      });
      const categoriesPayload = (this.settings.features.packageCategories || [])
        .map(c => ({
          value: String(c?.value || "").trim().toLowerCase(),
          label: String(c?.label || "").trim()
        }))
        .filter(c => c.value || c.label);
      const featuresPayload = {
        showPricesInPackages: Boolean(this.settings.features.showPricesInPackages),
        showPricesInBooking: Boolean(this.settings.features.showPricesInBooking),
        priceHiddenText: String(this.settings.features.priceHiddenText || "").trim(),
        bookingDateLabel: String(this.settings.features.bookingDateLabel || "").trim(),
        bookingGuestsLabel: String(this.settings.features.bookingGuestsLabel || "").trim(),
        bookingMaxGuests: Number.parseInt(this.settings.features.bookingMaxGuests, 10) || 50,
        bookingNotesHint: String(this.settings.features.bookingNotesHint || "").trim(),
        bookingSubmitLabel: String(this.settings.features.bookingSubmitLabel || "").trim(),
        bookingVenueEnabled: Boolean(this.settings.features.bookingVenueEnabled),
        bookingVenueLabel: String(this.settings.features.bookingVenueLabel || "").trim(),
        packageCategories: categoriesPayload
      };
      try {
        const data = await api("/api/admin/settings", jsonRequest("PUT", {
          demo: Boolean(this.settings.demo),
          business: trimValues(this.settings.business),
          labels: labelsPayload,
          theme: trimValues(this.settings.theme),
          features: featuresPayload,
          sections: sectionsPayload
        }));
        this.applySettingsSnapshot(data);
        this.showToast("Settings, theme, and sections saved and published.");
      } catch (err) {
        this.settingsError = err.message;
      } finally {
        this.settingsSaving = false;
      }
    },

    async changePassword() {
      this.passwordError = "";
      const { currentPassword, newPassword, confirmPassword } = this.passwordForm;
      if (newPassword !== confirmPassword) {
        this.passwordError = "New password and confirmation do not match.";
        return;
      }
      this.passwordSaving = true;
      try {
        await api("/api/admin/password", jsonRequest("POST", { currentPassword, newPassword }));
        this.passwordForm = { currentPassword: "", newPassword: "", confirmPassword: "" };
        this.showToast("Admin password updated.");
      } catch (err) {
        this.passwordError = err.message;
      } finally {
        this.passwordSaving = false;
      }
    }
  }
}).mount("#admin-app");
