import { ref } from "../../vendor/vue.esm-browser.prod.js";
import { BookingPanelShell } from "../shared/BookingPanelShell.js";

const HELP_CHOOSE_BULLETS = [
  "Share your event date, expected guest count, and whether you need our banquet hall or decor at your venue.",
  "Custom floral, stage, lighting, and function hall setups tailored to every occasion.",
  "Receive a personalized quote directly via call or WhatsApp — no online payment required."
];

export const EventsBookingPanel = {
  name: "EventsBookingPanel",
  components: { BookingPanelShell },
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    features: { type: Object, required: true },
    anchors: { type: Object, required: true },
    selectedPackage: { type: Object, default: () => ({ id: "", seq: 0 }) }
  },
  setup(props) {
    const venue = ref("");

    const buildExtraNotes = () => {
      if (!props.features.bookingVenueEnabled) return "";
      const val = venue.value.trim();
      return val ? `${props.features.bookingVenueLabel || "Event venue / hall"}: ${val}` : "";
    };

    const resetExtra = () => {
      venue.value = "";
    };

    return {
      HELP_CHOOSE_BULLETS,
      venue,
      buildExtraNotes,
      resetExtra
    };
  },
  template: `
    <BookingPanelShell
      :section="section"
      :config="config"
      :labels="labels"
      :features="features"
      :anchors="anchors"
      :selected-package="selectedPackage"
      summary-eyebrow="SELECTED PACKAGE & VENUE"
      help-choose-badge="Custom event & hall"
      help-choose-title="Help me plan my event"
      :help-choose-bullets="HELP_CHOOSE_BULLETS"
      fine-print="Instant enquiry reference · Our event coordinator shares a custom quote via call or WhatsApp."
      :build-extra-notes="buildExtraNotes"
      :on-reset-extra="resetExtra"
    >
      <template #summary-badge="{ chosen, categoryLabel, badgeText }">
        <span class="booking-summary-badge">
          {{ chosen ? [categoryLabel, chosen.duration].filter(Boolean).join(' · ') : badgeText }}
        </span>
      </template>

      <template #summary-meta="{ chosen, timing, capacityLabel }">
        <div class="events-capacity-strip">
          <span v-if="capacityLabel" class="events-capacity-pill">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#sparkles"></use></svg>
            <span>{{ capacityLabel }}</span>
          </span>
          <p class="booking-summary-meta">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
            <span>{{ timing }}</span>
          </p>
        </div>
      </template>

      <template #summary-pricing="{ chosen, pricing }">
        <div v-if="chosen && features.showPricesInBooking && pricing.length" class="booking-summary-prices">
          <span v-for="(tier, idx) in pricing" :key="idx" class="price-chip">
            <span>{{ tier.label }}</span>
            <strong>{{ tier.price }}</strong>
          </span>
        </div>
        <p v-else-if="chosen" class="booking-quote-note">
          {{ features.priceHiddenText }}
        </p>
      </template>

      <template #mobile-meta="{ chosen, capacityLabel }">
        <strong v-if="chosen && capacityLabel">{{ capacityLabel }}</strong>
        <strong v-else-if="chosen">Custom quote</strong>
        <strong v-else>Custom proposal</strong>
      </template>

      <template #extra-fields>
        <label v-if="features.bookingVenueEnabled">
          <span>{{ features.bookingVenueLabel }} <span class="label-optional">(optional)</span></span>
          <input
            v-model="venue"
            name="venue"
            maxlength="160"
            placeholder="Function hall preference, home address, or outdoor lawn"
          >
        </label>
      </template>
    </BookingPanelShell>
  `
};
