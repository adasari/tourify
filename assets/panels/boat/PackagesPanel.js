import { PackageCarouselShell } from "../shared/PackageCarouselShell.js";

const CARD_PRICING_LIMIT = 3;

export const BoatPackagesPanel = {
  name: "BoatPackagesPanel",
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
      cta-label="Book now"
      dialog-book-label="Book this package"
      :on-book-package="onBookPackage"
    >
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
        <p v-else-if="!features.showPricesInPackages" class="events-quote-banner">
          {{ features.priceHiddenText }}
        </p>
      </template>

      <template #dialog-pricing="{ pricing }">
        <div v-if="features.showPricesInPackages && pricing.length" class="package-dialog-pricing">
          <p class="eyebrow">PRICING</p>
          <dl class="package-pricing-table">
            <div v-for="(tier, tIdx) in pricing" :key="tIdx" class="package-pricing-row">
              <dt>{{ tier.label }}</dt>
              <dd>{{ tier.price }}</dd>
            </div>
          </dl>
        </div>
        <p v-else-if="!features.showPricesInPackages" class="events-quote-banner">
          {{ features.priceHiddenText }}
        </p>
      </template>
    </PackageCarouselShell>
  `
};
