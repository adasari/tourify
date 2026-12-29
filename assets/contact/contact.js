import { phoneDigits } from "../shared/shared.js";

export function enquiryLinks(business, text) {
  const subject = business?.serviceNoun ? `${business.serviceNoun} enquiry` : "Enquiry";
  return {
    whatsapp: business?.phone ? `https://wa.me/${phoneDigits(business.phone)}?text=${encodeURIComponent(text)}` : "",
    email: business?.email ? `mailto:${business.email}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(text)}` : ""
  };
}
