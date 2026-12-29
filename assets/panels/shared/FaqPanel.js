import { computed, ref, watch } from "../../vendor/vue.esm-browser.prod.js";
import { DEFAULT_FAQ_ITEMS } from "../catalog.js";
import { phoneDigits } from "../../shared/shared.js";
import { enquiryLinks } from "../../contact/contact.js";

export const FaqPanel = {
  name: "FaqPanel",
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    anchors: { type: Object, required: true }
  },
  setup(props) {
    const cfg = computed(() => (props.section.config && typeof props.section.config === "object") ? props.section.config : {});
    const eyebrow = computed(() => String(cfg.value.eyebrow ?? "GOOD TO KNOW").trim());
    const title = computed(() => String(cfg.value.title ?? "Frequently asked questions.").trim());
    const subtitle = computed(() =>
      String(cfg.value.subtitle ?? "Answers to the most common questions before you book.").trim()
    );
    const items = computed(() => {
      const raw = Array.isArray(cfg.value.items) ? cfg.value.items : [];
      const cleaned = raw
        .map(item => ({ q: String(item?.q || "").trim(), a: String(item?.a || "").trim() }))
        .filter(item => item.q && item.a);
      return cleaned.length ? cleaned : DEFAULT_FAQ_ITEMS;
    });

    const business = computed(() => props.config?.business || {});
    const hours = computed(() => String(business.value.hours || "").trim());
    const phone = computed(() => String(business.value.phone || "").trim());
    const telLink = computed(() => (phone.value ? `tel:+${phoneDigits(phone.value)}` : ""));
    const waLink = computed(() =>
      enquiryLinks(business.value, `Hi ${business.value.name || ""}, I have a question.`).whatsapp || ""
    );

    const defaultOpenIndices = list => {
      if (list.length <= 1) return [0];
      return list.length <= 5 ? [0, 1] : [0];
    };

    const openIndices = ref(defaultOpenIndices(items.value));

    watch(
      () => items.value.length,
      () => {
        openIndices.value = defaultOpenIndices(items.value);
      }
    );

    const isOpen = idx => openIndices.value.includes(idx);

    const toggleItem = idx => {
      if (openIndices.value.includes(idx)) {
        openIndices.value = openIndices.value.filter(i => i !== idx);
      } else {
        openIndices.value = [...openIndices.value, idx];
      }
    };

    const allExpanded = computed(() => items.value.length > 0 && openIndices.value.length >= items.value.length);

    const toggleAll = () => {
      if (allExpanded.value) {
        openIndices.value = [];
      } else {
        openIndices.value = items.value.map((_, idx) => idx);
      }
    };

    return {
      eyebrow,
      title,
      subtitle,
      items,
      hours,
      phone,
      telLink,
      waLink,
      isOpen,
      toggleItem,
      allExpanded,
      toggleAll
    };
  },
  template: `
    <section :id="section.id" class="faq-section wrap" :aria-labelledby="section.id + '-title'">
      <div class="faq-layout">
        <aside class="faq-sidebar">
          <div class="faq-heading">
            <p v-if="eyebrow" class="eyebrow">{{ eyebrow }}</p>
            <h2 :id="section.id + '-title'">{{ title }}</h2>
            <p v-if="subtitle" class="faq-subtitle">{{ subtitle }}</p>
          </div>

          <div v-if="hours || phone" class="faq-quick-facts">
            <div v-if="hours" class="faq-fact-row">
              <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
              <span>{{ hours }}</span>
            </div>
            <div v-if="phone" class="faq-fact-row">
              <svg aria-hidden="true"><use href="assets/shared/icons.svg#phone"></use></svg>
              <a :href="telLink">{{ phone }}</a>
            </div>
          </div>

          <div class="faq-help-card">
            <p class="faq-help-title">Still have a question?</p>
            <p class="faq-help-copy">Reach our team directly for availability, custom arrangements, or quick answers.</p>
            <div class="faq-help-actions">
              <a class="button button-cream button-small" :href="anchors.booking">
                {{ labels.headerCta || 'Plan your visit' }}
                <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
              </a>
              <a v-if="waLink" class="button faq-ghost-btn button-small" :href="waLink" target="_blank" rel="noopener">
                WhatsApp
              </a>
              <a v-else class="button faq-ghost-btn button-small" :href="anchors.contact">
                {{ labels.navContact || 'Contact us' }}
              </a>
            </div>
          </div>
        </aside>

        <div class="faq-list-wrap">
          <div class="faq-list-bar">
            <span class="faq-count">{{ items.length }} {{ items.length === 1 ? 'Question' : 'Questions' }}</span>
            <button v-if="items.length > 1" type="button" class="faq-toggle-all" @click="toggleAll">
              {{ allExpanded ? 'Collapse all' : 'Expand all' }}
            </button>
          </div>

          <div class="faq-list">
            <div
              v-for="(item, idx) in items"
              :key="idx"
              class="faq-item"
              :class="{ 'is-open': isOpen(idx) }"
            >
              <button
                type="button"
                class="faq-trigger"
                :aria-expanded="String(isOpen(idx))"
                :aria-controls="section.id + '-answer-' + idx"
                @click="toggleItem(idx)"
              >
                <span class="faq-summary-text">
                  <span class="faq-num" aria-hidden="true">{{ String(idx + 1).padStart(2, '0') }}</span>
                  <span>{{ item.q }}</span>
                </span>
                <span class="faq-chevron" aria-hidden="true">
                  <svg><use href="assets/shared/icons.svg#chevron"></use></svg>
                </span>
              </button>
              <div
                v-show="isOpen(idx)"
                :id="section.id + '-answer-' + idx"
                class="faq-answer"
              >{{ item.a }}</div>
            </div>
          </div>
        </div>
      </div>
    </section>
  `
};
