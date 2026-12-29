import { computed } from "../../vendor/vue.esm-browser.prod.js";
import { DEFAULT_INFO_ITEMS } from "../catalog.js";

export const InfoPanel = {
  name: "InfoPanel",
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    anchors: { type: Object, required: true }
  },
  setup(props) {
    const cfg = computed(() => (props.section.config && typeof props.section.config === "object") ? props.section.config : {});
    const eyebrow = computed(() => String(cfg.value.eyebrow ?? "GOOD TO KNOW").trim());
    const title = computed(() => String(cfg.value.title ?? (props.section.navLabel || "About us.")).trim());
    const subtitle = computed(() => String(cfg.value.subtitle ?? "").trim());
    const body = computed(() => String(cfg.value.body ?? "").trim());
    const showCta = computed(() => cfg.value.showCta !== false);
    const items = computed(() => {
      if (!Array.isArray(cfg.value.items)) return DEFAULT_INFO_ITEMS;
      return cfg.value.items
        .map(item => ({
          title: String(item?.title || "").trim(),
          detail: String(item?.detail || "").trim()
        }))
        .filter(item => item.title || item.detail);
    });

    return { eyebrow, title, subtitle, body, showCta, items };
  },
  template: `
    <section :id="section.id" class="info-section wrap" :aria-labelledby="section.id + '-title'">
      <div class="info-surface">
        <div class="info-header">
          <div class="info-heading-copy">
            <p v-if="eyebrow" class="eyebrow">{{ eyebrow }}</p>
            <h2 :id="section.id + '-title'">{{ title }}</h2>
            <p v-if="subtitle" class="info-subtitle">{{ subtitle }}</p>
          </div>
          <div v-if="showCta" class="info-header-actions">
            <a class="button button-small" :href="anchors.booking">
              {{ labels.headerCta || 'Plan your visit' }}
              <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
            </a>
            <a class="button button-outline button-small" :href="anchors.contact">{{ labels.navContact || 'Contact us' }}</a>
          </div>
        </div>

        <p v-if="body" class="info-body">{{ body }}</p>

        <div v-if="items.length" class="info-cards-grid">
          <article v-for="(item, idx) in items" :key="idx" class="info-card">
            <span class="info-card-index" aria-hidden="true">{{ String(idx + 1).padStart(2, '0') }}</span>
            <h3 v-if="item.title">{{ item.title }}</h3>
            <p v-if="item.detail">{{ item.detail }}</p>
          </article>
        </div>
      </div>
    </section>
  `
};
