import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "../../vendor/vue.esm-browser.prod.js";
import {
  filterPackagesByCategories,
  formatPackageType,
  formatPersonsLabel,
  packageCoverSrc
} from "../../shared/shared.js";
import { setupCarousel } from "../../shared/carousel.js";
import { FilterPopover } from "./FilterPopover.js";

const CARD_HIGHLIGHT_LIMIT = 4;

export const PackageCarouselShell = {
  name: "PackageCarouselShell",
  components: { FilterPopover },
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    features: { type: Object, required: true },
    anchors: { type: Object, required: true },
    ctaLabel: { type: String, default: "Book now" },
    dialogBookLabel: { type: String, default: "Book this package" },
    onBookPackage: { type: Function, default: null }
  },
  setup(props) {
    const viewportRef = ref(null);
    const trackRef = ref(null);
    const pillsRef = ref(null);
    const countRef = ref(null);
    const prevRef = ref(null);
    const pauseRef = ref(null);
    const nextRef = ref(null);
    const dialogRef = ref(null);

    const activeIndex = ref(0);
    const selectedCategories = ref([]);
    const categoryMenuOpen = ref(false);
    const dialogItem = ref(null);
    const canScrollPillsLeft = ref(false);
    const canScrollPillsRight = ref(false);
    let carousel = null;
    let resizeObserver = null;

    const updatePillsOverflow = () => {
      const el = pillsRef.value;
      if (!el) {
        canScrollPillsLeft.value = false;
        canScrollPillsRight.value = false;
        return;
      }
      const maxScroll = Math.max(0, el.scrollWidth - el.clientWidth);
      canScrollPillsLeft.value = el.scrollLeft > 4;
      canScrollPillsRight.value = maxScroll - el.scrollLeft > 4;
    };

    const scrollPills = direction => {
      const el = pillsRef.value;
      if (!el) return;
      const step = Math.max(180, Math.round(el.clientWidth * 0.65));
      el.scrollBy({ left: direction * step, behavior: "smooth" });
    };

    const allPackages = computed(() =>
      (props.config.packages || []).filter(item => item.active !== false).map(item => {
        const photo = (props.config.photos || []).find(p => p.id === item.imageId) || props.config.photos?.[0];
        const categoryValue = String(item.packageType || "").trim();
        const categoryLabel = formatPackageType(categoryValue, props.features.packageCategories);
        const capacityLabel = item.persons ? formatPersonsLabel(item.persons) : "";
        const pricing = Array.isArray(item.pricing) ? item.pricing : [];
        const highlights = Array.isArray(item.highlights) ? item.highlights : [];
        const hasDetails = Boolean(item.summary || item.timing || pricing.length || highlights.length || capacityLabel);
        return {
          item,
          photo,
          coverSrc: packageCoverSrc(item, props.config.photos || []),
          categoryValue,
          categoryLabel,
          capacityLabel,
          metaText: [categoryLabel, capacityLabel].filter(Boolean).join(" · "),
          pricing,
          highlights,
          cardHighlights: highlights.slice(0, CARD_HIGHLIGHT_LIMIT),
          hasDetails
        };
      })
    );

    const categoryOptions = computed(() => {
      const counts = new Map();
      const labelsMap = new Map();
      for (const entry of allPackages.value) {
        if (!entry.categoryValue) continue;
        counts.set(entry.categoryValue, (counts.get(entry.categoryValue) || 0) + 1);
        labelsMap.set(entry.categoryValue, entry.categoryLabel);
      }
      const ordered = [];
      const configured = Array.isArray(props.features.packageCategories) ? props.features.packageCategories : [];
      for (const cat of configured) {
        if (counts.has(cat.value)) {
          ordered.push({ value: cat.value, label: labelsMap.get(cat.value), count: counts.get(cat.value) });
          counts.delete(cat.value);
        }
      }
      for (const [value, count] of counts.entries()) {
        ordered.push({ value, label: labelsMap.get(value) || value, count });
      }
      return ordered;
    });

    const hasMultipleCategories = computed(() => categoryOptions.value.length > 1);

    const visiblePackages = computed(() => {
      const matched = filterPackagesByCategories(allPackages.value, selectedCategories.value);
      return matched.length ? matched : allPackages.value;
    });

    const handleCategoryMenuChange = isOpen => {
      categoryMenuOpen.value = isOpen;
      carousel?.refresh();
    };

    const initCarousel = () => {
      carousel?.destroy();
      carousel = null;
      activeIndex.value = 0;
      if (!viewportRef.value || !trackRef.value || !visiblePackages.value.length) return;
      if (pillsRef.value) pillsRef.value.scrollTo({ left: 0 });
      updatePillsOverflow();
      carousel = setupCarousel({
        track: trackRef.value,
        viewport: viewportRef.value,
        count: visiblePackages.value.length,
        label: "package",
        pause: pauseRef.value,
        previous: prevRef.value,
        next: nextRef.value,
        countLabel: countRef.value,
        shouldPause: () => Boolean(dialogRef.value?.open) || categoryMenuOpen.value,
        onChange: idx => {
          activeIndex.value = idx;
          const pillsEl = pillsRef.value;
          const activePill = pillsEl?.children?.[idx];
          if (activePill && pillsEl.scrollWidth > pillsEl.clientWidth) {
            const left = activePill.offsetLeft;
            const right = left + activePill.offsetWidth;
            if (left < pillsEl.scrollLeft) pillsEl.scrollTo({ left: Math.max(0, left - 8), behavior: "smooth" });
            else if (right > pillsEl.scrollLeft + pillsEl.clientWidth) {
              pillsEl.scrollTo({ left: right - pillsEl.clientWidth + 8, behavior: "smooth" });
            }
          }
        }
      });
    };

    const onPillsWheel = event => {
      const el = pillsRef.value;
      if (!el || el.scrollWidth <= el.clientWidth) return;
      if (Math.abs(event.deltaY) > Math.abs(event.deltaX)) {
        event.preventDefault();
        el.scrollLeft += event.deltaY;
      }
    };

    const goTo = idx => carousel?.goTo(idx);

    const openDetails = entry => {
      dialogItem.value = entry;
      const dlg = dialogRef.value;
      if (dlg && !dlg.open) dlg.showModal();
    };

    const closeDetails = () => {
      const dlg = dialogRef.value;
      if (dlg?.open) dlg.close();
    };

    const handleDialogBackdrop = event => {
      if (event.target === dialogRef.value) closeDetails();
    };

    const handleBook = item => {
      props.onBookPackage?.(item);
      closeDetails();
    };

    watch(
      () => visiblePackages.value.map(e => e.item.id).join("|"),
      async () => {
        await nextTick();
        initCarousel();
      }
    );

    onMounted(() => {
      initCarousel();
      if (typeof ResizeObserver !== "undefined" && pillsRef.value) {
        resizeObserver = new ResizeObserver(updatePillsOverflow);
        resizeObserver.observe(pillsRef.value);
      }
      window.addEventListener("resize", updatePillsOverflow, { passive: true });
      requestAnimationFrame(updatePillsOverflow);
    });
    onBeforeUnmount(() => {
      carousel?.destroy();
      resizeObserver?.disconnect();
      window.removeEventListener("resize", updatePillsOverflow);
    });

    return {
      viewportRef,
      trackRef,
      pillsRef,
      countRef,
      prevRef,
      pauseRef,
      nextRef,
      dialogRef,
      allPackages,
      categoryOptions,
      hasMultipleCategories,
      selectedCategories,
      visiblePackages,
      activeIndex,
      dialogItem,
      canScrollPillsLeft,
      canScrollPillsRight,
      goTo,
      onPillsWheel,
      updatePillsOverflow,
      scrollPills,
      handleCategoryMenuChange,
      openDetails,
      closeDetails,
      handleDialogBackdrop,
      handleBook,
      refreshCarousel: () => carousel?.refresh()
    };
  },
  template: `
    <section
      ref="viewportRef"
      :id="section.id"
      class="packages-section wrap screen-section"
      :aria-labelledby="section.id + '-title'"
    >
      <div class="section-heading">
        <div>
          <p v-if="labels.packagesEyebrow" class="eyebrow">{{ labels.packagesEyebrow }}</p>
          <h2 :id="section.id + '-title'">{{ labels.packagesTitle }}</h2>
        </div>
        <p v-if="labels.packagesSubtitle" data-label-multiline="true">{{ labels.packagesSubtitle }}</p>
      </div>

      <div v-if="allPackages.length > 1" class="package-nav-bar" data-no-swipe>
        <div v-if="hasMultipleCategories" class="package-category-filter">
          <FilterPopover
            v-model="selectedCategories"
            :options="categoryOptions"
            prefix="Categories"
            all-label="All categories"
            plural-unit="categories"
            :total-count="allPackages.length"
            :shown-count="visiblePackages.length"
            aria-label="Filter packages by category"
            align="left"
            @open-change="handleCategoryMenuChange"
          />
        </div>
        <span v-if="hasMultipleCategories" class="package-nav-divider" aria-hidden="true"></span>
        <div class="package-pills-shell">
          <button
            v-if="canScrollPillsLeft"
            type="button"
            class="package-pills-nav previous"
            aria-label="Scroll package tabs left"
            @click="scrollPills(-1)"
          >
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
          <div
            ref="pillsRef"
            class="package-pills"
            role="group"
            aria-label="Choose a package"
            @wheel="onPillsWheel"
            @scroll="updatePillsOverflow"
          >
            <button
              v-for="(entry, idx) in visiblePackages"
              :key="entry.item.id"
              type="button"
              class="package-pill"
              :class="{ 'is-active': idx === activeIndex }"
              :aria-pressed="String(idx === activeIndex)"
              :title="entry.item.name"
              @click="goTo(idx)"
            >{{ entry.item.name }}</button>
          </div>
          <button
            v-if="canScrollPillsRight"
            type="button"
            class="package-pills-nav next"
            aria-label="Scroll package tabs right"
            @click="scrollPills(1)"
          >
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
        </div>
      </div>

      <div class="package-carousel" aria-roledescription="carousel" aria-label="Package details">
        <div class="package-track" ref="trackRef">
          <template v-for="entry in visiblePackages" :key="entry.item.id">
            <article v-if="!entry.hasDetails" class="package-slide is-poster">
              <a
                class="package-poster-link"
                :href="anchors.booking"
                :aria-label="entry.item.name + ', ' + entry.item.duration + '. ' + ctaLabel"
                @click="handleBook(entry.item)"
              >
                <img
                  :src="entry.coverSrc"
                  :alt="entry.photo ? entry.photo.alt : entry.item.name"
                  loading="lazy"
                  width="1400"
                  height="850"
                  draggable="false"
                >
                <div class="package-caption">
                  <span>
                    <small>{{ entry.item.duration }} · {{ entry.metaText }}</small>
                    <strong>{{ entry.item.name }}</strong>
                  </span>
                  <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
                </div>
              </a>
            </article>

            <article v-else class="package-slide is-split">
              <div class="package-media">
                <img
                  :src="entry.coverSrc"
                  :alt="entry.photo ? entry.photo.alt : entry.item.name"
                  loading="lazy"
                  width="900"
                  height="720"
                  draggable="false"
                >
                <slot name="media-badge" v-bind="entry">
                  <span class="package-duration-badge">{{ entry.item.duration }} · {{ entry.metaText }}</span>
                </slot>
              </div>

              <div class="package-body">
                <div class="package-header">
                  <h3 class="package-name">{{ entry.item.name }}</h3>
                  <slot name="meta" v-bind="entry">
                    <p v-if="entry.item.timing" class="package-timing">
                      <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
                      <span>{{ entry.item.timing }}</span>
                    </p>
                  </slot>
                </div>

                <p v-if="entry.item.summary" class="package-summary">{{ entry.item.summary }}</p>

                <slot name="pricing" v-bind="entry"></slot>

                <div v-if="entry.cardHighlights.length" class="package-highlights">
                  <p class="eyebrow"><slot name="highlights-label">KEY HIGHLIGHTS</slot></p>
                  <ul class="package-highlights-list">
                    <li v-for="(text, hIdx) in entry.cardHighlights" :key="hIdx">
                      <span class="highlight-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#check"></use></svg></span>
                      <span class="highlight-text">{{ text }}</span>
                    </li>
                  </ul>
                </div>

                <div class="package-actions">
                  <a class="button package-book" :href="anchors.booking" @click="handleBook(entry.item)">
                    {{ ctaLabel }} <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
                  </a>
                  <button type="button" class="button button-outline package-more" @click="openDetails(entry)">
                    Full details
                  </button>
                  <a class="button button-outline package-contact-btn" :href="anchors.contact">
                    {{ labels.navContact || 'Contact us' }}
                  </a>
                </div>
              </div>
            </article>
          </template>
        </div>
      </div>

      <div class="package-slider-footer">
        <div class="carousel-controls" aria-label="Package controls">
          <span class="slide-count" ref="countRef"></span>
          <button ref="prevRef" type="button" class="icon-button previous" aria-label="Previous package">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
          <button ref="pauseRef" type="button" class="icon-button" aria-label="Pause package slideshow" aria-pressed="false">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#pause"></use></svg>
          </button>
          <button ref="nextRef" type="button" class="icon-button" aria-label="Next package">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
        </div>
      </div>

      <dialog
        ref="dialogRef"
        class="package-dialog"
        :aria-labelledby="section.id + '-dialog-title'"
        @click="handleDialogBackdrop"
        @close="refreshCarousel"
      >
        <template v-if="dialogItem">
          <div class="dialog-heading">
            <div>
              <slot name="dialog-badge" v-bind="dialogItem">
                <span class="package-dialog-badge">{{ dialogItem.item.duration }} · {{ dialogItem.metaText }}</span>
              </slot>
              <h3 :id="section.id + '-dialog-title'">{{ dialogItem.item.name }}</h3>
            </div>
            <button type="button" class="button button-outline button-small" autofocus @click="closeDetails">Close</button>
          </div>

          <div class="package-dialog-body">
            <p v-if="dialogItem.item.timing" class="package-timing">
              <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
              <span>{{ dialogItem.item.timing }}</span>
            </p>
            <p v-if="dialogItem.item.summary" class="package-dialog-summary">{{ dialogItem.item.summary }}</p>

            <slot name="dialog-pricing" v-bind="dialogItem"></slot>

            <div v-if="dialogItem.highlights.length" class="package-dialog-highlights">
              <p class="eyebrow"><slot name="dialog-highlights-label">KEY HIGHLIGHTS</slot></p>
              <ul class="package-highlights-list">
                <li v-for="(text, hIdx) in dialogItem.highlights" :key="hIdx">
                  <span class="highlight-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#check"></use></svg></span>
                  <span class="highlight-text">{{ text }}</span>
                </li>
              </ul>
            </div>
          </div>

          <div class="package-dialog-actions">
            <a class="button" :href="anchors.booking" @click="handleBook(dialogItem.item)">
              {{ dialogBookLabel }} <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
            </a>
            <a class="button button-outline" :href="anchors.contact" @click="closeDetails">
              {{ labels.navContact || 'Contact us' }}
            </a>
          </div>
        </template>
      </dialog>
    </section>
  `
};
