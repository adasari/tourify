import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "../../vendor/vue.esm-browser.prod.js";
import {
  filterPackagesByCategories,
  formatPackageType,
  formatPersonsLabel,
  packageCoverSrc,
  parsePackageHash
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
    const dialogScrollRef = ref(null);

    const activeIndex = ref(0);
    const selectedCategories = ref([]);
    const categoryMenuOpen = ref(false);
    const dialogItem = ref(null);
    const activeDayTab = ref(0);
    const linkCopied = ref(false);
    const canScrollPillsLeft = ref(false);
    const canScrollPillsRight = ref(false);
    let carousel = null;
    let resizeObserver = null;
    let copyTimer = null;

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
        const exclusions = Array.isArray(item.exclusions) ? item.exclusions.filter(Boolean) : [];
        const itinerary = Array.isArray(item.itinerary)
          ? item.itinerary.map((day, idx) => ({
            index: idx,
            dayNumber: idx + 1,
            title: String(day?.title || `Day ${idx + 1}`).trim(),
            facilities: String(day?.facilities || "").trim(),
            stops: Array.isArray(day?.stops)
              ? day.stops
                .map(s => ({ time: String(s?.time || "").trim(), detail: String(s?.detail || "").trim() }))
                .filter(s => s.detail)
              : []
          })).filter(day => day.stops.length || day.facilities)
          : [];
        const totalStops = itinerary.reduce((sum, day) => sum + day.stops.length, 0);
        const reportingPoint = String(item.reportingPoint || "").trim();
        const importantNotes = String(item.importantNotes || "").trim();
        const hasDetails = Boolean(
          item.summary || item.timing || pricing.length || highlights.length ||
          exclusions.length || itinerary.length || reportingPoint || importantNotes || capacityLabel
        );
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
          exclusions,
          itinerary,
          totalStops,
          reportingPoint,
          importantNotes,
          cardHighlights: highlights.slice(0, CARD_HIGHLIGHT_LIMIT),
          hasDetails
        };
      })
    );

    const visibleItineraryDays = computed(() => {
      const days = dialogItem.value?.itinerary || [];
      if (!days.length) return [];
      if (days.length === 1 || activeDayTab.value === "all") return days;
      const idx = Number(activeDayTab.value);
      return days[idx] ? [days[idx]] : [days[0]];
    });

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

    const setPackageHash = packageId => {
      if (typeof window === "undefined" || !window.history?.replaceState) return;
      const targetHash = packageId ? `#package=${packageId}` : `#${props.section.id}`;
      if (window.location.hash !== targetHash) {
        window.history.replaceState(null, "", targetHash);
      }
    };

    const openDetails = (entry, { updateHash = true } = {}) => {
      dialogItem.value = entry;
      activeDayTab.value = 0;
      linkCopied.value = false;
      const dlg = dialogRef.value;
      if (dlg && !dlg.open) dlg.showModal();
      nextTick(() => {
        if (dialogScrollRef.value) dialogScrollRef.value.scrollTop = 0;
      });
      if (updateHash && entry?.item?.id) setPackageHash(entry.item.id);
    };

    const closeDetails = () => {
      const dlg = dialogRef.value;
      if (dlg?.open) dlg.close();
    };

    const onDialogClose = () => {
      if (typeof window !== "undefined" && parsePackageHash(window.location.hash)) {
        setPackageHash("");
      }
      carousel?.refresh();
    };

    const handleDialogBackdrop = event => {
      if (event.target === dialogRef.value) closeDetails();
    };

    const selectDayTab = tab => {
      activeDayTab.value = tab;
    };

    const copyPackageLink = async () => {
      const id = dialogItem.value?.item?.id;
      if (!id || typeof window === "undefined") return;
      const shareUrl = `${window.location.origin}${window.location.pathname}${window.location.search}#package=${id}`;
      try {
        await navigator.clipboard.writeText(shareUrl);
      } catch {
        setPackageHash(id);
      }
      linkCopied.value = true;
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => { linkCopied.value = false; }, 2000);
    };

    const syncFromHash = ({ scrollToSection = false } = {}) => {
      if (typeof window === "undefined") return;
      const pkgId = parsePackageHash(window.location.hash);
      if (!pkgId) return;
      const match = allPackages.value.find(entry => entry.item.id === pkgId);
      if (!match) return;
      const visibleIdx = visiblePackages.value.findIndex(entry => entry.item.id === pkgId);
      if (visibleIdx >= 0) {
        goTo(visibleIdx);
      } else if (selectedCategories.value.length) {
        selectedCategories.value = [];
        nextTick(() => {
          const idx = visiblePackages.value.findIndex(entry => entry.item.id === pkgId);
          if (idx >= 0) goTo(idx);
        });
      }
      if (scrollToSection && viewportRef.value) {
        viewportRef.value.scrollIntoView({ behavior: "auto", block: "start" });
      }
      openDetails(match, { updateHash: false });
    };

    const onHashChange = () => syncFromHash({ scrollToSection: false });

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
      window.addEventListener("hashchange", onHashChange);
      requestAnimationFrame(() => {
        updatePillsOverflow();
        syncFromHash({ scrollToSection: true });
      });
    });
    onBeforeUnmount(() => {
      carousel?.destroy();
      resizeObserver?.disconnect();
      clearTimeout(copyTimer);
      window.removeEventListener("resize", updatePillsOverflow);
      window.removeEventListener("hashchange", onHashChange);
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
      dialogScrollRef,
      allPackages,
      categoryOptions,
      hasMultipleCategories,
      selectedCategories,
      visiblePackages,
      activeIndex,
      dialogItem,
      activeDayTab,
      visibleItineraryDays,
      linkCopied,
      canScrollPillsLeft,
      canScrollPillsRight,
      goTo,
      onPillsWheel,
      updatePillsOverflow,
      scrollPills,
      handleCategoryMenuChange,
      openDetails,
      closeDetails,
      onDialogClose,
      handleDialogBackdrop,
      selectDayTab,
      copyPackageLink,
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
                    <div v-if="entry.item.timing || entry.itinerary.length" class="package-meta-row">
                      <p v-if="entry.item.timing" class="package-timing">
                        <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
                        <span>{{ entry.item.timing }}</span>
                      </p>
                      <span v-if="entry.itinerary.length" class="package-itinerary-chip">
                        <svg aria-hidden="true"><use href="assets/shared/icons.svg#calendar"></use></svg>
                        <span>{{ entry.itinerary.length === 1 ? 'Day schedule' : entry.itinerary.length + '-day itinerary' }}</span>
                      </span>
                    </div>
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
                    {{ entry.itinerary.length ? 'Itinerary & details' : 'Full details' }}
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
        @close="onDialogClose"
      >
        <template v-if="dialogItem">
          <div class="package-dialog-header">
            <div class="package-dialog-title-wrap">
              <slot name="dialog-badge" v-bind="dialogItem">
                <span class="package-dialog-badge">{{ dialogItem.item.duration }} · {{ dialogItem.metaText }}</span>
              </slot>
              <h3 :id="section.id + '-dialog-title'">{{ dialogItem.item.name }}</h3>
            </div>
            <div class="package-dialog-header-actions">
              <button
                type="button"
                class="button button-outline button-small package-share-btn"
                :aria-label="linkCopied ? 'Package link copied' : 'Copy shareable link to this package'"
                @click="copyPackageLink"
              >
                <svg aria-hidden="true"><use :href="linkCopied ? 'assets/shared/icons.svg#check' : 'assets/shared/icons.svg#link'"></use></svg>
                <span>{{ linkCopied ? 'Copied' : 'Share' }}</span>
              </button>
              <button type="button" class="button button-outline button-small" autofocus @click="closeDetails">Close</button>
            </div>
          </div>

          <div ref="dialogScrollRef" class="package-dialog-body">
            <div class="package-dialog-hero">
              <div class="package-dialog-cover">
                <img
                  :src="dialogItem.coverSrc"
                  :alt="dialogItem.photo ? dialogItem.photo.alt : dialogItem.item.name"
                  width="640"
                  height="420"
                >
              </div>
              <div class="package-dialog-intro">
                <p v-if="dialogItem.item.timing" class="package-timing">
                  <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
                  <span>{{ dialogItem.item.timing }}</span>
                </p>
                <p v-if="dialogItem.item.summary" class="package-dialog-summary">{{ dialogItem.item.summary }}</p>
                <div v-if="dialogItem.reportingPoint" class="package-callout is-reporting">
                  <span class="package-callout-icon" aria-hidden="true">
                    <svg><use href="assets/shared/icons.svg#pin"></use></svg>
                  </span>
                  <div>
                    <p class="eyebrow">REPORTING &amp; PICKUP</p>
                    <p class="package-callout-text">{{ dialogItem.reportingPoint }}</p>
                  </div>
                </div>
              </div>
            </div>

            <div v-if="dialogItem.importantNotes" class="package-callout is-note">
              <span class="package-callout-icon" aria-hidden="true">
                <svg><use href="assets/shared/icons.svg#info"></use></svg>
              </span>
              <div>
                <p class="eyebrow">IMPORTANT NOTES</p>
                <p class="package-callout-text" data-label-multiline="true">{{ dialogItem.importantNotes }}</p>
              </div>
            </div>

            <slot name="dialog-pricing" v-bind="dialogItem"></slot>

            <section v-if="dialogItem.itinerary.length" class="package-itinerary" aria-label="Tour itinerary">
              <div class="package-itinerary-head">
                <div>
                  <p class="eyebrow">TOUR ITINERARY</p>
                  <p class="package-itinerary-meta">
                    {{ dialogItem.itinerary.length === 1 ? '1 day' : dialogItem.itinerary.length + ' days' }}
                    <template v-if="dialogItem.totalStops"> · {{ dialogItem.totalStops }} {{ dialogItem.totalStops === 1 ? 'stop' : 'stops' }}</template>
                  </p>
                </div>
                <div
                  v-if="dialogItem.itinerary.length > 1"
                  class="itinerary-tabs"
                  role="tablist"
                  aria-label="Choose itinerary day"
                >
                  <button
                    v-for="day in dialogItem.itinerary"
                    :key="day.index"
                    type="button"
                    role="tab"
                    class="itinerary-tab"
                    :class="{ 'is-active': activeDayTab === day.index }"
                    :aria-selected="String(activeDayTab === day.index)"
                    @click="selectDayTab(day.index)"
                  >Day {{ day.dayNumber }}</button>
                  <button
                    type="button"
                    role="tab"
                    class="itinerary-tab"
                    :class="{ 'is-active': activeDayTab === 'all' }"
                    :aria-selected="String(activeDayTab === 'all')"
                    @click="selectDayTab('all')"
                  >All days</button>
                </div>
              </div>

              <div class="itinerary-days" role="tabpanel">
                <article
                  v-for="day in visibleItineraryDays"
                  :key="day.index"
                  class="itinerary-day-card"
                >
                  <div class="itinerary-day-header">
                    <span class="itinerary-day-badge">Day {{ day.dayNumber }}</span>
                    <h4 class="itinerary-day-title">{{ day.title }}</h4>
                  </div>

                  <div v-if="day.facilities" class="itinerary-facilities">
                    <svg aria-hidden="true"><use href="assets/shared/icons.svg#sparkles"></use></svg>
                    <span><strong>Meals &amp; Facilities:</strong> {{ day.facilities }}</span>
                  </div>

                  <ol v-if="day.stops.length" class="itinerary-timeline">
                    <li
                      v-for="(stop, sIdx) in day.stops"
                      :key="sIdx"
                      class="itinerary-stop"
                      :class="{ 'has-time': Boolean(stop.time) }"
                    >
                      <span class="itinerary-dot" aria-hidden="true"></span>
                      <span v-if="stop.time" class="itinerary-time">{{ stop.time }}</span>
                      <p class="itinerary-detail">{{ stop.detail }}</p>
                    </li>
                  </ol>
                </article>
              </div>
            </section>

            <div
              v-if="dialogItem.highlights.length || dialogItem.exclusions.length"
              class="package-inclusions-grid"
              :class="{ 'is-two-col': dialogItem.highlights.length && dialogItem.exclusions.length }"
            >
              <div v-if="dialogItem.highlights.length" class="package-dialog-highlights package-list-card">
                <p class="eyebrow"><slot name="dialog-highlights-label">INCLUDED &amp; HIGHLIGHTS</slot></p>
                <ul class="package-highlights-list">
                  <li v-for="(text, hIdx) in dialogItem.highlights" :key="hIdx">
                    <span class="highlight-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#check"></use></svg></span>
                    <span class="highlight-text">{{ text }}</span>
                  </li>
                </ul>
              </div>

              <div v-if="dialogItem.exclusions.length" class="package-dialog-exclusions package-list-card">
                <p class="eyebrow">NOT INCLUDED</p>
                <ul class="package-highlights-list">
                  <li v-for="(text, eIdx) in dialogItem.exclusions" :key="eIdx">
                    <span class="exclusion-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#x"></use></svg></span>
                    <span class="highlight-text">{{ text }}</span>
                  </li>
                </ul>
              </div>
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
