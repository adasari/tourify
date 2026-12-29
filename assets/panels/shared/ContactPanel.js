import { computed } from "../../vendor/vue.esm-browser.prod.js";
import { phoneDigits } from "../../shared/shared.js";
import { enquiryLinks } from "../../contact/contact.js";

export const ContactPanel = {
  name: "ContactPanel",
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    anchors: { type: Object, required: true }
  },
  setup(props) {
    const business = computed(() => props.config.business || {});
    const serviceNoun = computed(() => business.value.serviceNoun || "services");

    const phoneHref = computed(() => (business.value.phone ? `tel:+${phoneDigits(business.value.phone)}` : null));
    const secondaryPhoneHref = computed(() =>
      business.value.secondaryPhone ? `tel:+${phoneDigits(business.value.secondaryPhone)}` : null
    );
    const whatsappHref = computed(() =>
      enquiryLinks(business.value, `Hello ${business.value.name}! I'd like to know more about your ${serviceNoun.value}.`).whatsapp
    );
    const emailHref = computed(() => (business.value.email ? `mailto:${business.value.email}` : null));

    const phoneNote = computed(() =>
      business.value.phone
        ? `Call our desk directly for availability, capacity, and custom ${serviceNoun.value}.`
        : "Phone number will be displayed here once configured."
    );
    const whatsappNote = computed(() =>
      whatsappHref.value
        ? "Quick replies for timings, availability, capacity, and directions."
        : "WhatsApp chat link will appear here once a phone number is set."
    );
    const emailNote = computed(() =>
      business.value.email
        ? `Questions about custom packages or ${serviceNoun.value} are always welcome.`
        : "Email address will be displayed here once configured."
    );

    return {
      business,
      phoneHref,
      secondaryPhoneHref,
      whatsappHref,
      emailHref,
      phoneNote,
      whatsappNote,
      emailNote
    };
  },
  template: `
    <section :id="section.id" class="contact-section wrap screen-section" :aria-labelledby="section.id + '-title'">
      <div class="contact-heading">
        <div>
          <p v-if="labels.contactEyebrow" class="eyebrow">{{ labels.contactEyebrow }}</p>
          <h2 :id="section.id + '-title'">{{ labels.contactTitle }}</h2>
        </div>
        <p v-if="labels.contactSubtitle">{{ labels.contactSubtitle }}</p>
      </div>

      <div class="contact-layout">
        <div class="contact-grid">
          <div class="contact-card">
            <div class="contact-card-top">
              <span class="detail-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#phone"></use></svg></span>
              <p class="eyebrow">CALL US</p>
            </div>
            <div class="contact-card-body">
              <a
                class="contact-value"
                :class="{ 'placeholder-value': !phoneHref }"
                :href="phoneHref || undefined"
              >{{ business.phone || '+91 XXXXX XXXXX' }}</a>
              <a
                v-if="secondaryPhoneHref"
                class="contact-value-secondary"
                :href="secondaryPhoneHref"
              >{{ business.secondaryPhone }}</a>
              <p class="contact-note">{{ phoneNote }}</p>
            </div>
          </div>

          <div class="contact-card">
            <div class="contact-card-top">
              <span class="detail-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#message"></use></svg></span>
              <p class="eyebrow">WHATSAPP</p>
            </div>
            <div class="contact-card-body">
              <p class="contact-note">{{ whatsappNote }}</p>
              <a
                v-if="whatsappHref"
                class="text-link"
                :href="whatsappHref"
                target="_blank"
                rel="noopener noreferrer"
              >Chat on WhatsApp <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg></a>
            </div>
          </div>

          <div class="contact-card">
            <div class="contact-card-top">
              <span class="detail-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#mail"></use></svg></span>
              <p class="eyebrow">EMAIL</p>
            </div>
            <div class="contact-card-body">
              <a
                class="contact-value"
                :class="{ 'placeholder-value': !emailHref }"
                :href="emailHref || undefined"
              >{{ business.email || 'Email details coming soon' }}</a>
              <p class="contact-note">{{ emailNote }}</p>
            </div>
          </div>

          <div class="contact-card">
            <div class="contact-card-top">
              <span class="detail-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#pin"></use></svg></span>
              <p class="eyebrow">LOCATION &amp; HOURS</p>
            </div>
            <div class="contact-card-body">
              <p class="contact-value">{{ business.address }}</p>
              <p class="contact-note">{{ business.hours }}</p>
              <a
                v-if="business.mapUrl"
                class="text-link"
                :href="business.mapUrl"
                target="_blank"
                rel="noopener noreferrer"
              >Open directions <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg></a>
            </div>
          </div>
        </div>

        <aside class="contact-cta-panel" aria-label="Quick enquiry actions">
          <div>
            <p v-if="labels.contactCtaEyebrow" class="eyebrow">{{ labels.contactCtaEyebrow }}</p>
            <h3>{{ labels.contactCtaTitle }}</h3>
            <p class="contact-cta-copy">
              Already picked what you need? Submit a quick request with your preferred date and guest count to receive an instant reference ID.
            </p>
          </div>
          <div class="contact-cta-actions">
            <a class="button button-cream" :href="anchors.booking">
              {{ labels.headerCta || 'Plan your visit' }}
              <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
            </a>
            <a
              v-if="whatsappHref"
              class="button contact-cta-whatsapp"
              :href="whatsappHref"
              target="_blank"
              rel="noopener noreferrer"
            >WhatsApp desk <svg aria-hidden="true"><use href="assets/shared/icons.svg#message"></use></svg></a>
          </div>
          <div class="contact-cta-footer">
            <strong>{{ business.village }}</strong>
            <span>{{ business.hours }}</span>
          </div>
        </aside>
      </div>
    </section>
  `
};
