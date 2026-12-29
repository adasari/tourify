import { computed, onBeforeUnmount, onMounted, ref } from "../../vendor/vue.esm-browser.prod.js";
import { nextTestimonialIndex, phoneDigits } from "../../shared/shared.js";
import { setupCarousel } from "../../shared/carousel.js";
import { enquiryLinks } from "../../contact/contact.js";

export const HeroPanel = {
  name: "HeroPanel",
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    photos: { type: Array, required: true },
    testimonials: { type: Array, default: () => [] },
    anchors: { type: Object, required: true }
  },
  setup(props) {
    const viewportRef = ref(null);
    const trackRef = ref(null);
    const countRef = ref(null);
    const prevRef = ref(null);
    const pauseRef = ref(null);
    const nextRef = ref(null);

    const activeReviews = computed(() =>
      (props.testimonials || []).filter(item => item && item.active !== false && String(item.quote || "").trim())
    );
    const testimonialIndex = ref(0);
    const testimonialKey = ref(0);

    const currentReview = computed(() => {
      const list = activeReviews.value;
      if (!list.length) return null;
      const item = list[testimonialIndex.value % list.length];
      const quote = String(item?.quote || "").trim().replace(/^["“”]+|["“”]+$/g, "").trim();
      if (!quote) return null;
      const rating = Number.isInteger(item?.rating) ? item.rating : 5;
      return {
        quote: `“${quote}”`,
        rating: rating >= 1 && rating <= 5 ? rating : 0,
        stars: rating >= 1 && rating <= 5 ? "★".repeat(rating) : "",
        tag: list.length > 1 ? `Guest review · ${(testimonialIndex.value % list.length) + 1} / ${list.length}` : "Guest review",
        author: String(item?.author || "").trim(),
        meta: String(item?.meta || "").trim()
      };
    });

    const business = computed(() => props.config.business || {});
    const phoneHref = computed(() =>
      business.value.phone ? `tel:+${phoneDigits(business.value.phone)}` : props.anchors.contact
    );
    const phoneText = computed(() => business.value.phone || "Phone details below");
    const whatsappHref = computed(() => {
      const noun = business.value.serviceNoun || "services";
      const url = enquiryLinks(business.value, `Hello ${business.value.name}! I'd like to know more about your ${noun}.`).whatsapp;
      return url || props.anchors.booking;
    });
    const hasWhatsapp = computed(() => Boolean(business.value.phone));

    let carousel = null;
    let reviewTimer = null;
    let cleanupSingleReview = null;

    onMounted(() => {
      const viewport = viewportRef.value;
      const track = trackRef.value;
      if (!viewport || !track) return;

      let cursor = -1;
      let lastSlideIndex = -1;
      const advanceReview = animate => {
        const list = activeReviews.value;
        if (!list.length) return;
        cursor = nextTestimonialIndex(cursor, list.length);
        testimonialIndex.value = cursor;
        if (animate) testimonialKey.value += 1;
      };

      carousel = setupCarousel({
        track,
        viewport,
        count: props.photos.length,
        label: "photo",
        pause: pauseRef.value,
        previous: prevRef.value,
        next: nextRef.value,
        countLabel: countRef.value,
        onChange: (index, meta) => {
          if (meta?.source === "pause") return;
          if (index === lastSlideIndex && meta?.source !== "init") return;
          const animate = lastSlideIndex !== -1;
          lastSlideIndex = index;
          advanceReview(animate);
        }
      });

      if (props.photos.length <= 1 && activeReviews.value.length > 1) {
        const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
        let hovered = false;
        let focused = false;
        const scheduleReviews = () => {
          clearTimeout(reviewTimer);
          if (reducedMotion.matches || hovered || focused || document.hidden) return;
          reviewTimer = setTimeout(() => {
            advanceReview(true);
            scheduleReviews();
          }, 5500);
        };
        const onEnter = () => { hovered = true; scheduleReviews(); };
        const onLeave = () => { hovered = false; scheduleReviews(); };
        const onFocusIn = () => { focused = true; scheduleReviews(); };
        const onFocusOut = e => { if (!viewport.contains(e.relatedTarget)) { focused = false; scheduleReviews(); } };
        viewport.addEventListener("mouseenter", onEnter);
        viewport.addEventListener("mouseleave", onLeave);
        viewport.addEventListener("focusin", onFocusIn);
        viewport.addEventListener("focusout", onFocusOut);
        document.addEventListener("visibilitychange", scheduleReviews);
        reducedMotion.addEventListener("change", scheduleReviews);
        scheduleReviews();
        cleanupSingleReview = () => {
          clearTimeout(reviewTimer);
          viewport.removeEventListener("mouseenter", onEnter);
          viewport.removeEventListener("mouseleave", onLeave);
          viewport.removeEventListener("focusin", onFocusIn);
          viewport.removeEventListener("focusout", onFocusOut);
          document.removeEventListener("visibilitychange", scheduleReviews);
          reducedMotion.removeEventListener("change", scheduleReviews);
        };
      }
    });

    onBeforeUnmount(() => {
      carousel?.destroy();
      cleanupSingleReview?.();
    });

    return {
      viewportRef,
      trackRef,
      countRef,
      prevRef,
      pauseRef,
      nextRef,
      business,
      currentReview,
      testimonialKey,
      phoneHref,
      phoneText,
      whatsappHref,
      hasWhatsapp
    };
  },
  template: `
    <section
      ref="viewportRef"
      :id="section.id"
      class="hero wrap"
      aria-labelledby="hero-title"
      aria-roledescription="carousel"
      :aria-label="business.name || 'Featured photos'"
    >
      <div class="hero-track" ref="trackRef">
        <div
          v-for="(photo, i) in photos"
          :key="photo.id || i"
          class="hero-slide"
          role="group"
          aria-roledescription="slide"
          :aria-label="(i + 1) + ' of ' + photos.length"
        >
          <img
            :src="photo.src"
            :alt="photo.alt"
            :fetchpriority="i === 0 ? 'high' : 'low'"
            draggable="false"
          >
        </div>
      </div>
      <div class="hero-shade"></div>
      <div class="hero-content">
        <p v-if="labels.heroEyebrow" class="eyebrow hero-eyebrow">
          <span></span>
          <span>{{ labels.heroEyebrow }}</span>
        </p>
        <h1 id="hero-title" style="white-space: pre-line">{{ business.tagline }}</h1>
        <p class="hero-description">{{ business.description }}</p>
        <a class="button button-cream" :href="anchors.packages">
          <span>{{ labels.heroCta }}</span>
          <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow"></use></svg>
        </a>
        <div class="hero-location">
          <svg aria-hidden="true"><use href="assets/shared/icons.svg#pin"></use></svg>
          <span>{{ business.village }}</span>
          <span class="location-divider"></span>
          <span>{{ business.region }}</span>
        </div>
        <div class="hero-contact">
          <a :href="phoneHref">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#phone"></use></svg>
            <span>{{ phoneText }}</span>
          </a>
          <span aria-hidden="true">·</span>
          <a
            :href="whatsappHref"
            :target="hasWhatsapp ? '_blank' : null"
            :rel="hasWhatsapp ? 'noopener noreferrer' : null"
          >
            {{ hasWhatsapp ? 'WhatsApp' : 'Quick booking request' }}
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
          </a>
        </div>
      </div>

      <figure
        v-if="currentReview"
        :key="testimonialKey"
        class="hero-testimonial is-entering"
        aria-live="off"
      >
        <div class="hero-testimonial-top">
          <span
            v-if="currentReview.stars"
            class="hero-testimonial-stars"
            :aria-label="currentReview.rating + ' out of 5 stars'"
          >{{ currentReview.stars }}</span>
          <span class="hero-testimonial-tag">{{ currentReview.tag }}</span>
        </div>
        <blockquote class="hero-testimonial-quote">{{ currentReview.quote }}</blockquote>
        <figcaption v-if="currentReview.author || currentReview.meta" class="hero-testimonial-byline">
          <strong v-if="currentReview.author" class="hero-testimonial-author">{{ currentReview.author }}</strong>
          <span v-if="currentReview.meta" class="hero-testimonial-meta">{{ currentReview.meta }}</span>
        </figcaption>
      </figure>

      <div class="hero-bottom">
        <div v-if="labels.heroNote" class="photo-note">
          <span class="tiny-line"></span>
          <span>{{ labels.heroNote }}</span>
        </div>
        <div class="carousel-controls" aria-label="Photo controls">
          <span class="slide-count" ref="countRef" aria-live="off">01 / 01</span>
          <button ref="prevRef" type="button" class="icon-button glass previous" aria-label="Previous photo">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
          <button ref="pauseRef" type="button" class="icon-button glass" aria-label="Pause photo slideshow" aria-pressed="false">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#pause"></use></svg>
          </button>
          <button ref="nextRef" type="button" class="icon-button glass" aria-label="Next photo">
            <svg aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
          </button>
        </div>
      </div>
    </section>
  `
};
