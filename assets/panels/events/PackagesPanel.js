import { PackageCarouselShell } from "../shared/PackageCarouselShell.js";

const CARD_PRICING_LIMIT = 3;

export const EventsPackagesPanel = {
  name: "EventsPackagesPanel",
  components: { PackageCarouselShell },
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    features: { type: Object, required: true },
    anchors: { type: Object, required: true },
    onBookPackage: { type: Function, default: null }
  },
  setup() {
    return { CARD_PRICING_LIMIT };
  },
  template: `
    <PackageCarouselShell
      :section="section"
      :config="config"
      :labels="labels"
      :features="features"
      :anchors="anchors"
      cta-label="Request quote"
      dialog-book-label="Request quote for this package"
      :on-book-package="onBookPackage"
    >
      <template #media-badge="{ item, categoryLabel }">
        <span class="package-duration-badge">{{ categoryLabel }} · {{ item.duration }}</span>
      </template>

      <template #meta="{ item, capacityLabel }">
        <div class="events-capacity-strip">
          <span v-if="capacityLabel" class="events-capacity-pill">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#sparkles"></use></svg>
            <span>{{ capacityLabel }}</span>
          </span>
          <p v-if="item.timing" class="package-timing">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
            <span>{{ item.timing }}</span>
          </p>
        </div>
      </template>

      <template #pricing="{ pricing }">
        <div v-if="features.showPricesInPackages && pricing.length" class="package-pricing" aria-label="Pricing">
          <span v-for="(tier, tIdx) in pricing.slice(0, CARD_PRICING_LIMIT)" :key="tIdx" class="price-chip">
            <span>{{ tier.label }}</span>
            <strong>{{ tier.price }}</strong>
          </span>
          <span v-if="pricing.length > CARD_PRICING_LIMIT" class="price-chip price-chip-more">
            +{{ pricing.length - CARD_PRICING_LIMIT }} more
          </span>
        </div>
        <p v-else class="events-quote-banner">
          {{ features.priceHiddenText }}
        </p>
      </template>

      <template #highlights-label>WHAT'S INCLUDED</template>

      <template #dialog-badge="{ item, categoryLabel, capacityLabel }">
        <span class="package-dialog-badge">
          {{ [categoryLabel, item.duration, capacityLabel].filter(Boolean).join(' · ') }}
        </span>
      </template>

      <template #dialog-pricing="{ pricing }">
        <div v-if="features.showPricesInPackages && pricing.length" class="package-dialog-pricing">
          <p class="eyebrow">ESTIMATED PACKAGES</p>
          <dl class="package-pricing-table">
            <div v-for="(tier, tIdx) in pricing" :key="tIdx" class="package-pricing-row">
              <dt>{{ tier.label }}</dt>
              <dd>{{ tier.price }}</dd>
            </div>
          </dl>
        </div>
        <p v-else class="events-quote-banner">
          {{ features.priceHiddenText }}
        </p>
      </template>

      <template #dialog-highlights-label>WHAT'S INCLUDED</template>
    </PackageCarouselShell>
  `
};
