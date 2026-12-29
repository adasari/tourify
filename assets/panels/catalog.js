export const PANEL_CATALOG = Object.freeze({
  hero: [
    { id: "shared/hero", label: "Hero Slideshow (Shared)", description: "Full-bleed photo slideshow, location, contact links, and guest reviews." }
  ],
  packages: [
    { id: "boat/packages", label: "Boat & Tourism Packages", description: "Trip duration badge, departure timing, pricing tiers, and Book now actions." },
    { id: "events/packages", label: "Events, Decor & Banquet Hall Packages", description: "Highlights venue/event capacity, inclusions, custom quote badge, and Request quote actions." }
  ],
  gallery: [
    { id: "shared/gallery", label: "Photo Ribbons Gallery (Shared)", description: "Counter-scrolling photo ribbons with pause/play control." }
  ],
  booking: [
    { id: "boat/booking", label: "Boat & Tourism Booking", description: "Trip summary with pricing chips, travel date, and guest count." },
    { id: "events/booking", label: "Events, Decor & Hall Enquiry", description: "Capacity-first summary, optional venue/hall input, and custom-quote workflow." }
  ],
  faq: [
    { id: "shared/faq", label: "Frequently Asked Questions (Shared)", description: "Expandable accordion of common guest questions and answers." }
  ],
  info: [
    { id: "shared/info", label: "Info & Highlights Section (Shared)", description: "Custom story, amenities, venue details, or highlight cards managed directly in Settings." }
  ],
  contact: [
    { id: "shared/contact", label: "Contact & Quick Actions (Shared)", description: "Phone, WhatsApp, email, address/map directions, and quick booking CTA." }
  ]
});

export const SECTION_TYPE_LABELS = Object.freeze({
  hero: "Hero",
  packages: "Packages",
  gallery: "Gallery",
  booking: "Booking",
  faq: "FAQs",
  info: "Info",
  contact: "Contact"
});

export const DEFAULT_INFO_ITEMS = Object.freeze([
  { title: "Dedicated local team", detail: "Personal coordination from first enquiry to the day of your visit or event." },
  { title: "Flexible customization", detail: "Tailor timings, layout, and inclusions to fit your group size and occasion." },
  { title: "Transparent planning", detail: "Clear pricing or itemized custom quotes with zero hidden surprises." }
]);

export const DEFAULT_FAQ_ITEMS = Object.freeze([
  { q: "How far in advance should we book?", a: "We recommend submitting a request at least a few days ahead for weekends and peak seasons so we can confirm availability." },
  { q: "Do we need to pay online while requesting a booking?", a: "No online payment is required here. Submit your request to receive a reference ID, and our team will confirm details directly." },
  { q: "Can packages be customized for larger groups or special occasions?", a: "Yes — mention your group size, timing, or custom requirements in the booking notes or message us on WhatsApp." }
]);

export function panelOptionsForType(type) {
  return PANEL_CATALOG[type] || [];
}
