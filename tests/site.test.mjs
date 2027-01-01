import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import {
  validateConfig,
  validatePhotoItem,
  validateTestimonialItem,
  validateBookingInput,
  nextSlide,
  nextTestimonialIndex,
  phoneDigits,
  parsePricingLines,
  formatPricingLines,
  parseHighlightLines,
  buildTimeOptions,
  formatPackageTiming,
  parsePackageTiming,
  formatPersonsLabel,
  formatPackageType,
  formatPackageOptionLabel,
  mediaPreviewSrc,
  truncateLabel,
  DEFAULT_SITE_LABELS,
  VALID_SECTION_TYPES,
  resolveSiteLabels,
  resolveSiteTheme,
  resolveSiteFeatures,
  resolveSiteSections,
  validateSiteLabels,
  NO_PHOTO_LABEL,
  NO_PHOTO_LABEL_TEXT,
  NEW_PHOTO_LABEL,
  MAX_PHOTO_LABEL_LENGTH,
  normalizePhotoCategory,
  collectPhotoLabelOptions,
  collectAdminPhotoLabelOptions,
  resolveLabelSelection,
  filterPhotosByLabels,
  filterAdminPhotos,
  paginateList,
  filterPackagesByCategories,
  parsePackageHash,
  parseSectionHash,
  MAX_PHOTOS,
  MAX_PACKAGES,
  MAX_PRICING_TIERS,
  MAX_HIGHLIGHTS,
  MAX_EXCLUSIONS,
  MAX_ITINERARY_DAYS,
  MAX_STOPS_PER_DAY
} from "../assets/shared/shared.js";
import { PANEL_CATALOG, panelOptionsForType } from "../assets/panels/catalog.js";
import { DEFAULT_CAROUSEL_INTERVAL_MS, setupCarousel } from "../assets/shared/carousel.js";
import { buildBookingSummary, bookingWhatsappUrl } from "../assets/booking/booking.js";
import { enquiryLinks } from "../assets/contact/contact.js";

const original = JSON.parse(await readFile(new URL("../site-config.json", import.meta.url), "utf8"));
const eventProfile = JSON.parse(await readFile(new URL("../profiles/event-planning.json", import.meta.url), "utf8"));
const clone = () => JSON.parse(JSON.stringify(original));

test("the published starter settings are valid", () => {
  assert.equal(validateConfig(original), original);
  assert.equal(original.demo, true);
  assert.ok(original.business.name.trim().length > 0);
});

test("carousel reverses at both ends instead of jumping", () => {
  let current = { index: 0, direction: 1 };
  const sequence = [current.index];
  for (let i = 0; i < 8; i++) {
    current = nextSlide(current.index, current.direction, 3);
    sequence.push(current.index);
  }
  assert.deepEqual(sequence, [0, 1, 2, 1, 0, 1, 2, 1, 0]);
  assert.deepEqual(nextSlide(0, -1, 1), { index: 0, direction: 1 });
  assert.deepEqual(nextSlide(0, 1, 0), { index: 0, direction: 1 });
});

test("one enabled homepage photo and one package is sufficient", () => {
  const config = clone();
  config.photos = [config.photos[0]];
  config.packages = [config.packages[0]];
  assert.equal(validateConfig(config), config);
});

test("photos require safe paths, unique IDs, alt text, and a homepage selection", () => {
  const invalid = [
    config => { config.photos[0].src = "https://example.com/photo.jpg"; },
    config => { config.photos[0].src = "assets/images/../../secret.jpg"; },
    config => { config.photos[0].src = "data:image/svg+xml;base64,PHN2Zz4="; },
    config => { config.photos[0].src = "javascript:alert(1)"; },
    config => { delete config.photos[0].id; },
    config => { config.photos[1].id = config.photos[0].id; },
    config => { config.photos[0].alt = ""; },
    config => { config.photos.forEach(photo => { photo.enabled = false; }); },
    config => { config.photos[0].enabled = "yes"; },
    config => { config.photos = []; }
  ];
  for (const mutate of invalid) {
    const config = clone();
    mutate(config);
    assert.throws(() => validateConfig(config));
  }
});

test("photo limit is enforced at MAX_PHOTOS", () => {
  const config = clone();
  while (config.photos.length < MAX_PHOTOS) config.photos.push({ ...config.photos[0], id: `photo-${config.photos.length}` });
  assert.equal(validateConfig(config), config);
  config.photos.push({ ...config.photos[0], id: "too-many" });
  assert.throws(() => validateConfig(config), new RegExp(`between 1 and ${MAX_PHOTOS}`));
});

test("uploaded photo paths under uploads/ are accepted alongside local assets", () => {
  const config = clone();
  config.photos[0].src = "uploads/20260401-river.jpg";
  assert.equal(validateConfig(config), config);
  config.photos[0].src = "uploads/../secret.jpg";
  assert.throws(() => validateConfig(config));
});

test("image folders match their menu section and cannot escape it", () => {
  for (const folder of ["home", "packages", "gallery", "contact"]) {
    const config = clone();
    config.photos[0].folder = folder;
    config.photos[0].src = `assets/${folder}/images/photo.jpg`;
    validateConfig(config);
  }
  const config = clone();
  config.photos[0].folder = "../secret";
  assert.throws(() => validateConfig(config), /folder/);
  config.photos[0].folder = "contact";
  assert.throws(() => validateConfig(config), /match its section folder/);
});

test("package references and counts stay consistent", () => {
  const config = clone();
  config.packages[0].imageId = "missing";
  assert.throws(() => validateConfig(config), /existing photo/);
  for (const mutation of [
    value => { value.packages[0].duration = ""; },
    value => { value.packages[1].id = value.packages[0].id; },
    value => { delete value.packages[0].id; },
    value => { value.packages = []; }
  ]) {
    const bad = clone();
    mutation(bad);
    assert.throws(() => validateConfig(bad));
  }
  const max = clone();
  while (max.packages.length < MAX_PACKAGES) max.packages.push({ ...max.packages[0], id: `trip-${max.packages.length}` });
  validateConfig(max);
  max.packages.push({ ...max.packages[0], id: "too-many" });
  assert.throws(() => validateConfig(max), new RegExp(`between 1 and ${MAX_PACKAGES}`));
});

test("optional package details validate cleanly and remain optional for poster-only slides", () => {
  const posterOnly = clone();
  delete posterOnly.packages[0].summary;
  delete posterOnly.packages[0].timing;
  delete posterOnly.packages[0].pricing;
  delete posterOnly.packages[0].highlights;
  assert.equal(validateConfig(posterOnly), posterOnly);

  const tooManyPrices = clone();
  tooManyPrices.packages[0].pricing = Array.from({ length: MAX_PRICING_TIERS + 1 }, (_, i) => ({ label: `Tier ${i}`, price: "₹1,000" }));
  assert.throws(() => validateConfig(tooManyPrices), /up to 6 pricing/);

  const badPrice = clone();
  badPrice.packages[0].pricing = [{ label: "Adult", price: "" }];
  assert.throws(() => validateConfig(badPrice), /Price amount/);

  const tooManyHighlights = clone();
  tooManyHighlights.packages[0].highlights = Array.from({ length: MAX_HIGHLIGHTS + 1 }, (_, i) => `Stop ${i}`);
  assert.throws(() => validateConfig(tooManyHighlights), /up to 10 highlights/);

  const badHighlight = clone();
  badHighlight.packages[0].highlights = [" "];
  assert.throws(() => validateConfig(badHighlight), /Highlight/);

  const validExtended = clone();
  validExtended.packages[0].packageType = "accommodation";
  validExtended.packages[0].persons = 4;
  validExtended.packages[0].imageUrl = "https://images.example.com/boat.jpg";
  assert.equal(validateConfig(validExtended), validExtended);

  for (const mutate of [
    c => { c.packages[0].packageType = "cruise-ship"; },
    c => { c.packages[0].persons = 0; },
    c => { c.packages[0].persons = 51; },
    c => { c.packages[0].imageUrl = "http://example.com/boat.jpg"; },
    c => { c.packages[0].imageUrl = "javascript:alert(1)"; },
    c => { c.packages[0].imageUrl = "https://user:pass@example.com/boat.jpg"; }
  ]) {
    const bad = clone();
    mutate(bad);
    assert.throws(() => validateConfig(bad));
  }
});

test("pricing and highlight line helpers parse and format editor input", () => {
  const tiers = parsePricingLines("Adult: ₹1,500\n\nChild (5–10 yrs): ₹1,000");
  assert.deepEqual(tiers, [
    { label: "Adult", price: "₹1,500" },
    { label: "Child (5–10 yrs)", price: "₹1,000" }
  ]);
  assert.equal(formatPricingLines(tiers), "Adult: ₹1,500\nChild (5–10 yrs): ₹1,000");
  assert.throws(() => parsePricingLines("Adult only"), /Label: Price/);
  assert.throws(() => parsePricingLines("Adult: "), /both a label and a price/);
  assert.deepEqual(parsePricingLines("Adult only", { strict: false }), [{ label: "Adult only", price: "" }]);
  assert.deepEqual(parseHighlightLines("• Scenic boat cruise\n- Traditional lunch\n\nGuided village walk"), [
    "Scenic boat cruise",
    "Traditional lunch",
    "Guided village walk"
  ]);
});

test("contact details accept primary + secondary international numbers and safe HTTPS map URLs", () => {
  const config = clone();
  config.business.phone = "+91 (98765) 43210";
  config.business.secondaryPhone = "+91 91234 56789";
  config.business.email = "boats+enquiries@example.com";
  config.business.mapUrl = "https://maps.google.com/?q=boat+jetty";
  validateConfig(config);
  assert.equal(phoneDigits(config.business.phone), "919876543210");
  for (const phone of ["123", "+01234567", "abc", "1234567890123456", "+91;alert(1)"]) {
    config.business.phone = phone;
    assert.throws(() => validateConfig(config), /phone number/);
  }
  config.business.phone = "";
  config.business.secondaryPhone = "invalid";
  assert.throws(() => validateConfig(config), /phone number/);
  config.business.secondaryPhone = "";
  for (const url of ["javascript:alert(1)", "http://example.com", "/map", "https://user:password@example.com"]) {
    config.business.mapUrl = url;
    assert.throws(() => validateConfig(config), /URL/);
  }
  config.business.mapUrl = "";
  config.business.email = "hello@example.com?bcc=other@example.com";
  assert.throws(() => validateConfig(config), /email/);
});

test("booking validation, confirmation summary, and WhatsApp/email links work cleanly", () => {
  const valid = validateBookingInput({
    customerName: " Maya & family ",
    customerPhone: "+91 91234 56789",
    customerEmail: "maya@example.com",
    travelDate: "2027-10-05",
    guests: "4",
    packageId: "papikondalu-one-day",
    notes: "Tea & snacks?\nNo peanuts"
  });
  assert.equal(valid.customerName, "Maya & family");
  assert.equal(valid.guests, 4);

  assert.throws(() => validateBookingInput({ ...valid, customerName: "" }), /name/);
  assert.throws(() => validateBookingInput({ ...valid, customerPhone: "123" }), /phone/);
  assert.throws(() => validateBookingInput({ ...valid, customerEmail: "bad-email" }), /email/);
  assert.throws(() => validateBookingInput({ ...valid, travelDate: "bad-date" }), /date/);
  assert.throws(() => validateBookingInput({ ...valid, guests: 0 }), /guests/);

  const business = { name: "River & Reed", phone: "+91 98765 43210", email: "boats@example.com" };
  const summary = buildBookingSummary(business, {
    reference: "RR-20271005-A1B2",
    packageName: "Papikondalu day trip",
    travelDate: "2027-10-05",
    guests: 4
  }, valid);
  assert.match(summary, /Reference: RR-20271005-A1B2/);
  assert.match(summary, /Package: Papikondalu day trip/);
  assert.match(summary, /Name: Maya & family/);

  const waUrl = bookingWhatsappUrl(business, summary);
  const whatsapp = new URL(waUrl);
  assert.equal(whatsapp.origin, "https://wa.me");
  assert.equal(whatsapp.pathname, "/919876543210");
  assert.equal(whatsapp.searchParams.get("text"), summary);
  const links = enquiryLinks(business, summary);
  assert.equal(new URL(links.email).searchParams.get("body"), summary);
  assert.deepEqual(enquiryLinks({ phone: "", email: "" }, summary), { whatsapp: "", email: "" });
});

test("buildTimeOptions generates 30-minute precision slots across the full day", () => {
  const slots = buildTimeOptions();
  assert.equal(slots.length, 48);
  assert.deepEqual(slots[0], { value: "00:00", label: "12:00 AM" });
  assert.deepEqual(slots[1], { value: "00:30", label: "12:30 AM" });
  assert.deepEqual(slots[24], { value: "12:00", label: "12:00 PM" });
  assert.deepEqual(slots[33], { value: "16:30", label: "4:30 PM" });
  assert.deepEqual(slots[47], { value: "23:30", label: "11:30 PM" });
  assert.ok(slots.every(slot => /:(00|30)$/.test(slot.value)));
});

test("package timing calendar formatter and parser round-trip dates, ranges, and times", () => {
  // Single date + time range
  const single = formatPackageTiming({ startDate: "2026-12-20", startTime: "07:30", endTime: "18:30" });
  assert.equal(single, "Dec 20, 2026 · 7:30 AM – 6:30 PM");
  assert.deepEqual(parsePackageTiming(single), {
    startDate: "2026-12-20",
    endDate: "",
    startTime: "07:30",
    endTime: "18:30",
    nextDay: false
  });

  // Same-year date range + time range
  const sameYear = formatPackageTiming({ startDate: "2026-12-20", endDate: "2026-12-22", startTime: "09:00", endTime: "17:00" });
  assert.equal(sameYear, "Dec 20 – Dec 22, 2026 · 9:00 AM – 5:00 PM");
  assert.deepEqual(parsePackageTiming(sameYear), {
    startDate: "2026-12-20",
    endDate: "2026-12-22",
    startTime: "09:00",
    endTime: "17:00",
    nextDay: false
  });

  // Cross-year date range
  const crossYear = formatPackageTiming({ startDate: "2026-12-30", endDate: "2027-01-02" });
  assert.equal(crossYear, "Dec 30, 2026 – Jan 2, 2027");
  assert.deepEqual(parsePackageTiming(crossYear), {
    startDate: "2026-12-30",
    endDate: "2027-01-02",
    startTime: "",
    endTime: "",
    nextDay: false
  });

  // Overnight time-only range with Next Day & midnight/noon conversion
  const overnight = formatPackageTiming({ startTime: "00:15", endTime: "12:00", nextDay: true });
  assert.equal(overnight, "12:15 AM – 12:00 PM Next Day");
  assert.deepEqual(parsePackageTiming(overnight), {
    startDate: "",
    endDate: "",
    startTime: "00:15",
    endTime: "12:00",
    nextDay: true
  });

  // End-time only and freeform daily string safely degrade
  assert.equal(formatPackageTiming({ endTime: "18:00" }), "Until 6:00 PM");
  assert.deepEqual(parsePackageTiming("Until 6:00 PM"), {
    startDate: "",
    endDate: "",
    startTime: "",
    endTime: "18:00",
    nextDay: false
  });
  assert.deepEqual(parsePackageTiming("Daily departures · 7:30 AM – 6:30 PM"), {
    startDate: "",
    endDate: "",
    startTime: "07:30",
    endTime: "18:30",
    nextDay: false
  });
});

test("standalone testimonials validate fields and rotate independently of photo count", () => {
  assert.ok(original.testimonials.length > original.photos.length, "starter config should include more testimonials than photos");

  const valid = {
    id: "sunrise-review",
    quote: "Calm water, warm tea, and an easy pace all morning.",
    author: "Ananya R.",
    meta: "Sunrise Ride · Hyderabad",
    rating: 5,
    active: true
  };
  assert.equal(validateTestimonialItem(valid), valid);
  assert.equal(validateTestimonialItem({ ...valid, rating: 0 }).rating, 0);
  assert.equal(validateTestimonialItem({ ...valid, author: "", meta: "" }).author, "");

  assert.throws(() => validateTestimonialItem({ ...valid, quote: "   " }), /Testimonial quote/);
  assert.throws(() => validateTestimonialItem({ ...valid, quote: "x".repeat(181) }), /Testimonial quote/);
  assert.throws(() => validateTestimonialItem({ ...valid, author: "x".repeat(61) }), /Guest name/);
  assert.throws(() => validateTestimonialItem({ ...valid, meta: "x".repeat(61) }), /Trip or city/);
  for (const badRating of [-1, 6, 4.5, "abc"]) {
    assert.throws(() => validateTestimonialItem({ ...valid, rating: badRating }), /Testimonial rating/);
  }

  // Independent cursor cycles through all 5 testimonials even when only 3 photos exist
  let cursor = -1;
  const visited = [];
  for (let i = 0; i < 6; i++) {
    cursor = nextTestimonialIndex(cursor, 5);
    visited.push(cursor);
  }
  assert.deepEqual(visited, [0, 1, 2, 3, 4, 0]);
  assert.equal(nextTestimonialIndex(0, 0), -1);

  // Duplicate testimonial IDs rejected by validateConfig
  const dup = clone();
  dup.testimonials.push({ ...dup.testimonials[0] });
  assert.throws(() => validateConfig(dup), /Testimonial IDs must be unique/);
});

test("site labels resolve defaults, preserve explicit empty optional fields, and validate rules", () => {
  assert.deepEqual(resolveSiteLabels(undefined), DEFAULT_SITE_LABELS);

  const customized = resolveSiteLabels({
    navPackages: "Boat Trips",
    headerCta: "Reserve Now",
    heroEyebrow: ""
  });
  assert.equal(customized.navPackages, "Boat Trips");
  assert.equal(customized.headerCta, "Reserve Now");
  assert.equal(customized.heroEyebrow, "");
  assert.equal(customized.navHome, DEFAULT_SITE_LABELS.navHome);

  // Validated object normalizes whitespace and accepts cleared optional fields
  const validated = validateSiteLabels({ ...customized, navPackages: "  Boat Trips  " });
  assert.equal(validated.navPackages, "Boat Trips");
  assert.equal(validated.heroEyebrow, "");

  // Blank required labels throw
  assert.throws(() => validateSiteLabels({ ...DEFAULT_SITE_LABELS, navHome: "   " }), /Home menu label/);
  assert.throws(() => validateSiteLabels({ ...DEFAULT_SITE_LABELS, packagesTitle: "" }), /Packages section title/);

  // Over-length labels throw
  assert.throws(() => validateSiteLabels({ ...DEFAULT_SITE_LABELS, headerCta: "x".repeat(46) }), /Header button label/);

  // validateConfig integrates site labels
  const config = clone();
  config.labels = { ...DEFAULT_SITE_LABELS, packagesTitle: "Village Cruises", heroNote: "" };
  assert.equal(validateConfig(config), config);
  config.labels = { ...DEFAULT_SITE_LABELS, navContact: "" };
  assert.throws(() => validateConfig(config), /Contact menu label/);
});

test("event planning & banquet hall profile validates and resolves category panels + FAQ", () => {
  assert.equal(validateConfig(eventProfile), eventProfile);
  assert.equal(eventProfile.business.logoIcon, "sparkles");
  assert.equal(eventProfile.features.showPricesInBooking, false);
  assert.equal(eventProfile.features.bookingVenueEnabled, true);
  assert.equal(eventProfile.features.bookingMaxGuests, 1500);

  const theme = resolveSiteTheme(eventProfile.theme);
  assert.equal(theme.primary, "#7a1f3d");
  assert.equal(theme.header, "#4c1024");

  const features = resolveSiteFeatures(eventProfile.features);
  assert.equal(formatPackageType("banquet-hall", features.packageCategories), "Banquet Hall");
  assert.equal(formatPersonsLabel(1200), "Capacity: 1,200");
  assert.equal(formatPersonsLabel(1), "Capacity: 1");

  const sections = resolveSiteSections(eventProfile.sections, eventProfile.labels);
  assert.equal(sections.length, 6);
  const pkgSec = sections.find(s => s.type === "packages");
  const bookSec = sections.find(s => s.type === "booking");
  const faqSec = sections.find(s => s.type === "faq");
  assert.equal(pkgSec.panel, "events/packages");
  assert.equal(bookSec.panel, "events/booking");
  assert.equal(faqSec.panel, "shared/faq");
  assert.ok(Array.isArray(faqSec.config?.items) && faqSec.config.items.length >= 3);

  // Every valid section type has panel options in catalog, and every configured panel is registered
  for (const t of VALID_SECTION_TYPES) {
    assert.ok(panelOptionsForType(t).length >= 1, `missing catalog options for section type ${t}`);
  }
  for (const sec of sections) {
    const opts = PANEL_CATALOG[sec.type] || [];
    assert.ok(opts.some(o => o.id === sec.panel), `panel ${sec.panel} should be registered in PANEL_CATALOG`);
  }

  // Custom Info / Highlights section resolves default panel and validates cleanly
  const withInfo = resolveSiteSections([
    ...eventProfile.sections,
    {
      id: "amenities",
      type: "info",
      enabled: true,
      showInNav: true,
      navLabel: "Amenities",
      config: {
        eyebrow: "VENUE HIGHLIGHTS",
        title: "Built for seamless celebrations.",
        items: [{ title: "Valet Parking", detail: "150 cars on-site." }]
      }
    }
  ], eventProfile.labels);
  const infoSec = withInfo.find(s => s.id === "amenities");
  assert.equal(infoSec.type, "info");
  assert.equal(infoSec.panel, "shared/info");
  assert.equal(infoSec.navLabel, "Amenities");
  assert.equal(infoSec.config.items[0].title, "Valet Parking");

  // Booking validation respects configured max capacity (1500)
  const validLarge = validateBookingInput({
    customerName: "Divya",
    customerPhone: "+91 98765 11223",
    customerEmail: "divya@example.com",
    travelDate: "2027-11-20",
    guests: "1200",
    packageId: "grand-banquet-hall",
    notes: "Preferred hall: Grand Manor Hall"
  }, features);
  assert.equal(validLarge.guests, 1200);
  assert.throws(() => validateBookingInput({ ...validLarge, guests: 1501 }, features), /1500/);
});

test("gallery photo category labels validate, collect options with No label, and support multi-select filtering", () => {
  const samplePhotos = [
    { id: "p1", src: "assets/home/images/a.jpg", alt: "River boat", folder: "home", category: "Boats & River", enabled: true },
    { id: "p2", src: "assets/gallery/images/b.jpg", alt: "Village mist", folder: "gallery", category: "Village & Hills", enabled: true },
    { id: "p3", src: "uploads/c.jpg", alt: "River boat 2", folder: "gallery", category: "  Boats & River  ", enabled: true },
    { id: "p4", src: "uploads/d.jpg", alt: "Sunset dock", folder: "gallery", category: "", enabled: true },
    { id: "p5", src: "uploads/e.jpg", alt: "Hidden", folder: "gallery", category: "Hidden", enabled: false }
  ];

  // Validation: optional empty category allowed; <= 40 chars allowed; > 40 chars throws
  assert.doesNotThrow(() => validatePhotoItem(samplePhotos[0]));
  assert.doesNotThrow(() => validatePhotoItem(samplePhotos[3]));
  assert.throws(
    () => validatePhotoItem({ ...samplePhotos[0], category: "x".repeat(41) }),
    /40 characters/
  );
  assert.equal(normalizePhotoCategory("  Stage Decor  "), "Stage Decor");
  assert.equal(normalizePhotoCategory("   "), "");

  // Collect options across enabled gallery photos (includes "No label" last)
  const enabled = samplePhotos.filter(p => p.enabled);
  const options = collectPhotoLabelOptions(enabled);
  assert.deepEqual(options, [
    { value: "Boats & River", label: "Boats & River", count: 2 },
    { value: "Village & Hills", label: "Village & Hills", count: 1 },
    { value: NO_PHOTO_LABEL, label: NO_PHOTO_LABEL_TEXT, count: 1 }
  ]);

  // Empty selection shows ALL photos by default
  assert.deepEqual(filterPhotosByLabels(enabled, []).map(p => p.id), ["p1", "p2", "p3", "p4"]);

  // Single label selection
  assert.deepEqual(filterPhotosByLabels(enabled, ["Boats & River"]).map(p => p.id), ["p1", "p3"]);

  // Unlabeled selection ("No label")
  assert.deepEqual(filterPhotosByLabels(enabled, [NO_PHOTO_LABEL]).map(p => p.id), ["p4"]);

  // Multi-select union (named label + No label)
  assert.deepEqual(
    filterPhotosByLabels(enabled, ["Village & Hills", NO_PHOTO_LABEL]).map(p => p.id),
    ["p2", "p4"]
  );
});

test("truncateLabel and formatPackageOptionLabel cap long dropdown entries cleanly with ellipsis", () => {
  assert.equal(truncateLabel("Short label", 58), "Short label");
  const longPkg = {
    name: "Grand Royal Heritage Palace Banquet Hall & Outdoor Lawn",
    duration: "Full day · 16 Hours"
  };
  const full = formatPackageOptionLabel(longPkg);
  assert.equal(full, "Grand Royal Heritage Palace Banquet Hall & Outdoor Lawn · Full day · 16 Hours");
  const capped = formatPackageOptionLabel(longPkg, 58);
  assert.ok(capped.length <= 58);
  assert.ok(capped.endsWith("…"));
  assert.equal(formatPackageOptionLabel({ name: "Test", duration: "1 day" }, 58), "Test · 1 day");
});

test("filterPackagesByCategories supports empty (all), single, and multi-category selection", () => {
  const entries = [
    { id: "p1", categoryValue: "banquet-hall" },
    { id: "p2", categoryValue: "event-decor" },
    { id: "p3", categoryValue: "conference" },
    { id: "p4", categoryValue: "banquet-hall" }
  ];
  assert.deepEqual(filterPackagesByCategories(entries, []).map(e => e.id), ["p1", "p2", "p3", "p4"]);
  assert.deepEqual(filterPackagesByCategories(entries, ["banquet-hall"]).map(e => e.id), ["p1", "p4"]);
  assert.deepEqual(filterPackagesByCategories(entries, ["event-decor", "conference"]).map(e => e.id), ["p2", "p3"]);
});

test("setupCarousel uses 3.5s default interval, ignores viewport hover, and resumes cleanly after Play", () => {
  assert.equal(DEFAULT_CAROUSEL_INTERVAL_MS, 3500);

  const makeEl = () => {
    const listeners = new Map();
    return {
      style: {},
      dataset: {},
      attrs: {},
      children: [],
      textContent: "",
      disabled: false,
      listeners,
      setAttribute(k, v) { this.attrs[k] = v; },
      replaceChildren() {},
      contains(node) { return node === this; },
      matches() { return false; },
      addEventListener(type, fn) { listeners.set(type, fn); },
      removeEventListener(type) { listeners.delete(type); },
      trigger(type, event = {}) { listeners.get(type)?.(event); }
    };
  };

  const prevMatchMedia = globalThis.matchMedia;
  const prevDocument = globalThis.document;
  const prevSetTimeout = globalThis.setTimeout;
  const prevClearTimeout = globalThis.clearTimeout;

  let scheduledFn = null;
  let scheduledDelay = null;
  let modalOpen = false;
  const docListeners = new Map();
  const changes = [];

  try {
    globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
    globalThis.document = {
      hidden: false,
      createElementNS() { return { setAttribute() {}, append() {}, appendChild() {} }; },
      addEventListener(type, fn) { docListeners.set(type, fn); },
      removeEventListener(type) { docListeners.delete(type); }
    };
    globalThis.setTimeout = (fn, delay) => {
      scheduledFn = fn;
      scheduledDelay = delay;
      return 1;
    };
    globalThis.clearTimeout = () => { scheduledFn = null; };

    const viewport = makeEl();
    const track = makeEl();
    track.children = [makeEl(), makeEl(), makeEl()];
    const previous = makeEl();
    const next = makeEl();
    const pause = makeEl();
    const countLabel = makeEl();

    const ctrl = setupCarousel({
      track,
      viewport,
      pause,
      previous,
      next,
      countLabel,
      count: 3,
      label: "photo",
      shouldPause: () => modalOpen,
      onChange: (idx, meta) => changes.push({ idx, source: meta.source })
    });

    // No hover freeze on the full-screen section
    assert.equal(viewport.listeners.has("mouseenter"), false);
    assert.equal(viewport.listeners.has("mouseleave"), false);
    assert.equal(scheduledDelay, 3500);
    assert.equal(typeof scheduledFn, "function");

    // Auto-advance moves 0 -> 1
    scheduledFn();
    assert.equal(countLabel.textContent, "02 / 03");
    assert.equal(changes.at(-1).source, "auto");

    // Pointer focus on pause/play button must NOT block Play from resuming
    viewport.trigger("focusin", { target: pause });
    pause.trigger("click"); // pause
    assert.equal(scheduledFn, null);
    pause.trigger("click"); // resume
    assert.equal(typeof scheduledFn, "function");

    // shouldPause (e.g. open dialog or filter popover) pauses until closed
    modalOpen = true;
    ctrl.refresh();
    assert.equal(scheduledFn, null);
    modalOpen = false;
    ctrl.refresh();
    assert.equal(typeof scheduledFn, "function");

    ctrl.destroy();
  } finally {
    globalThis.matchMedia = prevMatchMedia;
    globalThis.document = prevDocument;
    globalThis.setTimeout = prevSetTimeout;
    globalThis.clearTimeout = prevClearTimeout;
  }
});

test("package itinerary, reporting point, notes, and exclusions validate cleanly", () => {
  // Starter site-config includes the 3-day Papikondalu-Maredumilli-Lambasingi itinerary
  const threeDay = original.packages.find(p => p.id === "papikondalu-lambasingi-3day");
  assert.ok(threeDay);
  assert.equal(threeDay.itinerary.length, 3);
  assert.ok(threeDay.reportingPoint.length > 0);
  assert.ok(threeDay.exclusions.length > 0);

  // Removing all optional detail fields stays valid
  const minimal = clone();
  delete minimal.packages[0].reportingPoint;
  delete minimal.packages[0].importantNotes;
  delete minimal.packages[0].exclusions;
  delete minimal.packages[0].itinerary;
  assert.equal(validateConfig(minimal), minimal);

  // Reject invalid exclusions and itinerary structures
  const invalidCases = [
    c => { c.packages[0].exclusions = Array.from({ length: MAX_EXCLUSIONS + 1 }, (_, i) => `Excl ${i}`); },
    c => { c.packages[0].exclusions = ["  "]; },
    c => { c.packages[0].itinerary = Array.from({ length: MAX_ITINERARY_DAYS + 1 }, (_, i) => ({ title: `Day ${i + 1}`, facilities: "Lunch" })); },
    c => { c.packages[0].itinerary = [{ title: "  ", stops: [{ detail: "Board boat" }] }]; },
    c => { c.packages[0].itinerary = [{ title: "Empty Day", facilities: "", stops: [] }]; },
    c => { c.packages[0].itinerary = [{ title: "Day 1", stops: [{ time: "9 AM", detail: " " }] }]; },
    c => {
      c.packages[0].itinerary = [{
        title: "Too many stops",
        stops: Array.from({ length: MAX_STOPS_PER_DAY + 1 }, (_, i) => ({ detail: `Stop ${i}` }))
      }];
    }
  ];
  for (const mutate of invalidCases) {
    const bad = clone();
    mutate(bad);
    assert.throws(() => validateConfig(bad));
  }
});

test("parsePackageHash extracts deep-linked package IDs cleanly", () => {
  assert.equal(parsePackageHash("#package=papikondalu-lambasingi-3day"), "papikondalu-lambasingi-3day");
  assert.equal(parsePackageHash("#package=trip_2"), "trip_2");
  assert.equal(parsePackageHash("#package=trip%20one"), "");
  assert.equal(parsePackageHash("#package=../evil"), "");
  assert.equal(parsePackageHash("#packages"), "");
  assert.equal(parsePackageHash("#package="), "");
  assert.equal(parsePackageHash(""), "");
  assert.equal(parsePackageHash(null), "");
});

test("parseSectionHash extracts valid section anchors without matching package deep links", () => {
  assert.equal(parseSectionHash("#gallery"), "gallery");
  assert.equal(parseSectionHash("#custom_faq-2"), "custom_faq-2");
  assert.equal(parseSectionHash("#package=papikondalu-lambasingi-3day"), "");
  assert.equal(parseSectionHash("#../evil"), "");
  assert.equal(parseSectionHash("#"), "");
  assert.equal(parseSectionHash(""), "");
  assert.equal(parseSectionHash(null), "");
});

test("admin photo helpers collect deduplicated labels, resolve + Create new label, filter, and paginate", () => {
  const photos = [
    { id: "p1", alt: "River sunrise boat", category: "Boats & River", enabled: true },
    { id: "p2", alt: "Bamboo cottages at Papikondalu", category: "Accommodation", enabled: true },
    { id: "p3", alt: "Evening river cruise", category: "  boats & river ", enabled: false },
    { id: "p4", alt: "Unlabeled pier view", category: "", enabled: true }
  ];

  // Collects photo labels case-insensitively with counts, and appends unused package categories with count 0
  const opts = collectAdminPhotoLabelOptions(photos, ["Accommodation", "Day Cruises", "  "]);
  assert.deepEqual(opts, [
    { value: "Boats & River", label: "Boats & River", count: 2 },
    { value: "Accommodation", label: "Accommodation", count: 1 },
    { value: "Day Cruises", label: "Day Cruises", count: 0 }
  ]);

  // resolveLabelSelection handles no-label, existing choice, new label, case-insensitive dedup, and validation
  assert.deepEqual(resolveLabelSelection("", "", opts), { ok: true, value: "" });
  assert.deepEqual(resolveLabelSelection("Accommodation", "", opts), { ok: true, value: "Accommodation" });
  assert.deepEqual(resolveLabelSelection(NEW_PHOTO_LABEL, "  Sunset Cruise  ", opts), { ok: true, value: "Sunset Cruise" });
  assert.deepEqual(resolveLabelSelection(NEW_PHOTO_LABEL, "boats & river", opts), { ok: true, value: "Boats & River" });
  assert.equal(resolveLabelSelection(NEW_PHOTO_LABEL, "   ", opts).ok, false);
  assert.equal(resolveLabelSelection(NEW_PHOTO_LABEL, "x".repeat(MAX_PHOTO_LABEL_LENGTH + 1), opts).ok, false);

  // filterAdminPhotos combines search, label (named + unlabeled), and visibility
  assert.deepEqual(filterAdminPhotos(photos, {}).map(p => p.id), ["p1", "p2", "p3", "p4"]);
  assert.deepEqual(filterAdminPhotos(photos, { label: "Boats & River" }).map(p => p.id), ["p1", "p3"]);
  assert.deepEqual(filterAdminPhotos(photos, { label: NO_PHOTO_LABEL }).map(p => p.id), ["p4"]);
  assert.deepEqual(filterAdminPhotos(photos, { visibility: "hidden" }).map(p => p.id), ["p3"]);
  assert.deepEqual(filterAdminPhotos(photos, { visibility: "visible", search: "cottages" }).map(p => p.id), ["p2"]);
  assert.deepEqual(filterAdminPhotos(photos, { search: "boats" }).map(p => p.id), ["p1", "p3"]);

  // paginateList clamps out-of-range pages and computes inclusive start/end ranges
  const many = Array.from({ length: 26 }, (_, i) => ({ id: `p${i + 1}` }));
  const pg1 = paginateList(many, 1, 12);
  assert.equal(pg1.page, 1);
  assert.equal(pg1.totalPages, 3);
  assert.equal(pg1.start, 1);
  assert.equal(pg1.end, 12);
  assert.equal(pg1.items.length, 12);

  const pgClamped = paginateList(many, 99, 12);
  assert.equal(pgClamped.page, 3);
  assert.equal(pgClamped.start, 25);
  assert.equal(pgClamped.end, 26);
  assert.deepEqual(pgClamped.items.map(p => p.id), ["p25", "p26"]);

  const pgEmpty = paginateList([], 2, 12);
  assert.equal(pgEmpty.page, 1);
  assert.equal(pgEmpty.totalPages, 1);
  assert.equal(pgEmpty.start, 0);
  assert.equal(pgEmpty.end, 0);
  assert.deepEqual(pgEmpty.items, []);
});

test("mediaPreviewSrc appends ?variant=preview only to uploaded media paths", () => {
  assert.equal(mediaPreviewSrc("uploads/photo-123.jpg"), "uploads/photo-123.jpg?variant=preview");
  assert.equal(mediaPreviewSrc("/uploads/logo-abc.png"), "/uploads/logo-abc.png?variant=preview");
  assert.equal(mediaPreviewSrc("uploads/photo-123.jpg?variant=preview"), "uploads/photo-123.jpg?variant=preview");
  assert.equal(mediaPreviewSrc("assets/home/images/boat.jpg"), "assets/home/images/boat.jpg");
  assert.equal(mediaPreviewSrc("/assets/home/images/boat.jpg"), "/assets/home/images/boat.jpg");
  assert.equal(mediaPreviewSrc("https://cdn.example.com/uploads/pic.jpg"), "https://cdn.example.com/uploads/pic.jpg");
  assert.equal(mediaPreviewSrc("data:image/png;base64,AAAA"), "data:image/png;base64,AAAA");
  assert.equal(mediaPreviewSrc(""), "");
  assert.equal(mediaPreviewSrc(null), "");
});




