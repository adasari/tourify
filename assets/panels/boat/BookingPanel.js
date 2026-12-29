import { BookingPanelShell } from "../shared/BookingPanelShell.js";

const HELP_CHOOSE_BULLETS = [
  "Tell us your date and group size and we'll recommend the best boat trip.",
  "Available for couples, families, and larger village group outings.",
  "Zero advance payment required to check availability."
];

export const BoatBookingPanel = {
  name: "BoatBookingPanel",
  components: { BookingPanelShell },
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    features: { type: Object, required: true },
    anchors: { type: Object, required: true },
    selectedPackage: { type: Object, default: () => ({ id: "", seq: 0 }) }
  },
  setup() {
    return { HELP_CHOOSE_BULLETS };
  },
  template: `
    <BookingPanelShell
      :section="section"
      :config="config"
      :labels="labels"
      :features="features"
      :anchors="anchors"
      :selected-package="selectedPackage"
      summary-eyebrow="SELECTED EXPERIENCE"
      help-choose-badge="Flexible trip"
      help-choose-title="Help me choose a package"
      :help-choose-bullets="HELP_CHOOSE_BULLETS"
      fine-print="Instant booking reference · Our team confirms via call or WhatsApp."
    >
      <template #summary-pricing="{ chosen, pricing }">
        <div v-if="chosen && features.showPricesInBooking && pricing.length" class="booking-summary-prices">
          <span v-for="(tier, idx) in pricing" :key="idx" class="price-chip">
            <span>{{ tier.label }}</span>
            <strong>{{ tier.price }}</strong>
          </span>
        </div>
        <p v-else-if="chosen && !features.showPricesInBooking" class="booking-quote-note">
          {{ features.priceHiddenText }}
        </p>
      </template>

      <template #mobile-meta="{ chosen, pricing }">
        <strong v-if="chosen && features.showPricesInBooking && pricing[0]">
          {{ pricing[0].label }}: {{ pricing[0].price }}
        </strong>
        <strong v-else-if="chosen">{{ chosen.duration }}</strong>
        <strong v-else>Custom recommendation</strong>
      </template>
    </BookingPanelShell>
  `
};
