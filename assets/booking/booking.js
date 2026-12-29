import { phoneDigits } from "../shared/shared.js";

export function buildBookingSummary(business, booking, details) {
  return [
    `Booking request for ${business.name}`,
    `Reference: ${booking.reference}`,
    "",
    `Name: ${details.customerName.trim()}`,
    `Phone: ${details.customerPhone.trim()}`,
    ...(details.customerEmail.trim() ? [`Email: ${details.customerEmail.trim()}`] : []),
    `Package: ${booking.packageName}`,
    `Preferred date: ${booking.travelDate}`,
    `Guests: ${booking.guests}`,
    ...(details.notes.trim() ? ["", `Notes: ${details.notes.trim()}`] : []),
    "",
    "Please confirm availability and details."
  ].join("\n");
}

export function bookingWhatsappUrl(business, text) {
  return business.phone ? `https://wa.me/${phoneDigits(business.phone)}?text=${encodeURIComponent(text)}` : "";
}
