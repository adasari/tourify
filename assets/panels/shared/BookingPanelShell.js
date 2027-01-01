import { computed, onMounted, reactive, ref, watch } from "../../vendor/vue.esm-browser.prod.js";
import {
  formatPackageOptionLabel,
  formatPackageType,
  formatPersonsLabel,
  mediaPreviewSrc,
  packageCoverSrc,
  validateBookingInput
} from "../../shared/shared.js";
import { bookingWhatsappUrl, buildBookingSummary } from "../../booking/booking.js";

function localTodayISO() {
  const today = new Date();
  return `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
}

export const BookingPanelShell = {
  name: "BookingPanelShell",
  props: {
    section: { type: Object, required: true },
    config: { type: Object, required: true },
    labels: { type: Object, required: true },
    features: { type: Object, required: true },
    anchors: { type: Object, required: true },
    selectedPackage: { type: Object, default: () => ({ id: "", seq: 0 }) },
    summaryEyebrow: { type: String, default: "SELECTED EXPERIENCE" },
    helpChooseBadge: { type: String, default: "Flexible option" },
    helpChooseTitle: { type: String, default: "Help me choose a package" },
    helpChooseBullets: {
      type: Array,
      default: () => [
        "Tell us your preferred date and group size and we'll recommend the best option.",
        "Available for couples, families, and larger groups.",
        "No advance payment required to check availability."
      ]
    },
    finePrint: { type: String, default: "Instant booking reference · Our team confirms via call or WhatsApp." },
    buildExtraNotes: { type: Function, default: null },
    onResetExtra: { type: Function, default: null }
  },
  setup(props) {
    const minDate = localTodayISO();
    const activePackages = computed(() => (props.config.packages || []).filter(item => item.active !== false));
    const business = computed(() => props.config.business || {});

    const form = reactive({
      customerName: "",
      customerPhone: "",
      customerEmail: "",
      packageId: activePackages.value[0]?.id || "help",
      travelDate: minDate,
      guests: 2,
      notes: ""
    });

    const submitting = ref(false);
    const errorMessage = ref("");
    const resultDialogRef = ref(null);
    const bookingRef = ref("");
    const summaryText = ref("");
    const whatsappShareUrl = ref("");
    const feedbackText = ref("");
    const feedbackIsError = ref(false);

    onMounted(() => {
      const requested = new URLSearchParams(location.search).get("package");
      if (requested && activePackages.value.some(item => item.id === requested)) {
        form.packageId = requested;
      }
    });

    watch(() => props.selectedPackage?.seq, () => {
      const nextId = props.selectedPackage?.id;
      if (!nextId) return;
      if (activePackages.value.some(item => item.id === nextId)) {
        form.packageId = nextId;
      }
      if (resultDialogRef.value?.open) resultDialogRef.value.close();
    });

    const chosenEntry = computed(() => {
      const chosen = activePackages.value.find(item => item.id === form.packageId) || null;
      if (!chosen) {
        const heroPhoto = (props.config.photos || []).find(p => p.enabled) || props.config.photos?.[0];
        return {
          chosen: null,
          imageSrc: mediaPreviewSrc(heroPhoto?.src || ""),
          imageAlt: heroPhoto?.alt || business.value.name || "",
          categoryLabel: "",
          capacityLabel: "",
          badgeText: props.helpChooseBadge,
          title: props.helpChooseTitle,
          timing: business.value.hours || "Daily availability",
          pricing: [],
          highlights: props.helpChooseBullets
        };
      }
      const photo = (props.config.photos || []).find(p => p.id === chosen.imageId) || props.config.photos?.[0];
      const categoryLabel = formatPackageType(chosen.packageType, props.features.packageCategories);
      const capacityLabel = chosen.persons ? formatPersonsLabel(chosen.persons) : "";
      return {
        chosen,
        imageSrc: mediaPreviewSrc(packageCoverSrc(chosen, props.config.photos || [])),
        imageAlt: photo ? photo.alt : chosen.name,
        categoryLabel,
        capacityLabel,
        badgeText: [chosen.duration, categoryLabel, capacityLabel].filter(Boolean).join(" · "),
        title: chosen.name,
        timing: chosen.timing || business.value.hours || "Confirm timing on booking",
        pricing: (chosen.pricing || []).slice(0, 3),
        highlights: (chosen.highlights || []).slice(0, 3)
      };
    });

    const selectedPackageTitle = computed(() =>
      chosenEntry.value.chosen ? formatPackageOptionLabel(chosenEntry.value.chosen) : "Help me choose"
    );

    const packageOptionFull = item => formatPackageOptionLabel(item);
    const packageOptionDisplay = item => formatPackageOptionLabel(item, 58);

    const clearError = () => { errorMessage.value = ""; };

    const closeResult = () => {
      if (resultDialogRef.value?.open) resultDialogRef.value.close();
    };

    const handleBackdrop = event => {
      if (event.target === resultDialogRef.value) closeResult();
    };

    const copyConfirmation = async () => {
      try {
        if (!navigator.clipboard) throw new Error("Clipboard access requires HTTPS or localhost.");
        await navigator.clipboard.writeText(summaryText.value);
        feedbackIsError.value = false;
        feedbackText.value = "Confirmation copied to clipboard.";
      } catch (error) {
        feedbackIsError.value = true;
        feedbackText.value = `${error.message} Select and copy the details above manually.`;
      }
    };

    const submitBooking = async () => {
      errorMessage.value = "";
      const extraPrefix = props.buildExtraNotes ? String(props.buildExtraNotes() || "").trim() : "";
      const baseNotes = form.notes.trim();
      const combinedNotes = [extraPrefix, baseNotes].filter(Boolean).join("\n");

      const payload = {
        customerName: form.customerName.trim(),
        customerPhone: form.customerPhone.trim(),
        customerEmail: form.customerEmail.trim(),
        packageId: form.packageId,
        travelDate: form.travelDate,
        guests: Number(form.guests),
        notes: combinedNotes
      };

      try {
        validateBookingInput(payload, props.features);
      } catch (validationError) {
        errorMessage.value = validationError.message;
        return;
      }

      submitting.value = true;
      try {
        const response = await fetch("/api/bookings", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
        const data = await response.json().catch(() => ({}));
        if (!response.ok) {
          throw new Error(data.error || "Could not submit your booking request. Please try again.");
        }

        const text = buildBookingSummary(business.value, data, payload);
        bookingRef.value = data.reference;
        summaryText.value = text;
        whatsappShareUrl.value = bookingWhatsappUrl(business.value, text);
        feedbackIsError.value = false;
        feedbackText.value = "Your booking request has been saved. Our team will reach out shortly to confirm.";

        form.customerName = "";
        form.customerPhone = "";
        form.customerEmail = "";
        form.travelDate = minDate;
        form.guests = 2;
        form.notes = "";
        props.onResetExtra?.();

        if (resultDialogRef.value && !resultDialogRef.value.open) {
          resultDialogRef.value.showModal();
        }
      } catch (error) {
        errorMessage.value = error.message;
      } finally {
        submitting.value = false;
      }
    };

    return {
      minDate,
      activePackages,
      form,
      chosenEntry,
      selectedPackageTitle,
      packageOptionFull,
      packageOptionDisplay,
      submitting,
      errorMessage,
      resultDialogRef,
      bookingRef,
      summaryText,
      whatsappShareUrl,
      feedbackText,
      feedbackIsError,
      clearError,
      closeResult,
      handleBackdrop,
      copyConfirmation,
      submitBooking
    };
  },
  template: `
    <section :id="section.id" class="booking-section wrap screen-section" :aria-labelledby="section.id + '-title'">
      <div class="booking-heading">
        <div>
          <p v-if="labels.bookingEyebrow" class="eyebrow">{{ labels.bookingEyebrow }}</p>
          <h2 :id="section.id + '-title'">{{ labels.bookingTitle }}</h2>
        </div>
        <p v-if="labels.bookingSubtitle">{{ labels.bookingSubtitle }}</p>
      </div>

      <div class="booking-layout">
        <aside class="booking-summary-card" aria-label="Selected package summary">
          <div class="booking-summary-media">
            <img :src="chosenEntry.imageSrc" :alt="chosenEntry.imageAlt">
            <slot name="summary-badge" v-bind="chosenEntry">
              <span class="booking-summary-badge">{{ chosenEntry.badgeText }}</span>
            </slot>
          </div>
          <div class="booking-summary-body">
            <div>
              <p class="eyebrow booking-summary-eyebrow">{{ summaryEyebrow }}</p>
              <h3 class="booking-summary-title">{{ chosenEntry.title }}</h3>
              <slot name="summary-meta" v-bind="chosenEntry">
                <p class="booking-summary-meta">
                  <svg aria-hidden="true"><use href="assets/shared/icons.svg#clock"></use></svg>
                  <span>{{ chosenEntry.timing }}</span>
                </p>
              </slot>
            </div>

            <slot name="summary-pricing" v-bind="chosenEntry"></slot>

            <ul v-if="chosenEntry.highlights.length" class="booking-summary-highlights">
              <li v-for="(text, idx) in chosenEntry.highlights" :key="idx">
                <span class="highlight-icon"><svg aria-hidden="true"><use href="assets/shared/icons.svg#check"></use></svg></span>
                <span>{{ text }}</span>
              </li>
            </ul>

            <div class="booking-summary-footer">
              <span>Have a question first?</span>
              <a :href="anchors.contact">Contact our desk</a>
            </div>
          </div>
        </aside>

        <div class="booking-card">
          <div class="booking-mobile-pill">
            <span>{{ chosenEntry.chosen ? chosenEntry.chosen.name : 'Help me choose' }}</span>
            <slot name="mobile-meta" v-bind="chosenEntry">
              <strong>{{ chosenEntry.chosen ? chosenEntry.chosen.duration : 'Custom recommendation' }}</strong>
            </slot>
          </div>

          <form novalidate @submit.prevent="submitBooking" @input="clearError">
            <fieldset class="booking-fields" aria-label="Booking request details">
              <div class="form-row">
                <label>Your name
                  <input v-model="form.customerName" name="customerName" autocomplete="name" placeholder="Full name" maxlength="100" required>
                </label>
                <label>Phone number
                  <input v-model="form.customerPhone" name="customerPhone" type="tel" autocomplete="tel" placeholder="+91 1234567890" maxlength="35" required>
                </label>
              </div>
              <div class="form-row">
                <label>Email <span class="label-optional">(optional)</span>
                  <input v-model="form.customerEmail" name="customerEmail" type="email" autocomplete="email" placeholder="you@example.com" maxlength="254">
                </label>
                <label>Package
                  <select v-model="form.packageId" name="packageId" :title="selectedPackageTitle" required>
                    <option value="help" title="Help me choose">Help me choose</option>
                    <option
                      v-for="item in activePackages"
                      :key="item.id"
                      :value="item.id"
                      :title="packageOptionFull(item)"
                    >
                      {{ packageOptionDisplay(item) }}
                    </option>
                  </select>
                </label>
              </div>
              <div class="form-row">
                <label>{{ features.bookingDateLabel }}
                  <input v-model="form.travelDate" type="date" name="travelDate" :min="minDate" required>
                </label>
                <label>{{ features.bookingGuestsLabel }}
                  <input v-model.number="form.guests" type="number" name="guests" min="1" :max="features.bookingMaxGuests" required>
                </label>
              </div>

              <slot name="extra-fields"></slot>

              <label class="notes-label">
                <span>Special requests <span class="label-optional">(optional)</span></span>
                <textarea
                  v-model="form.notes"
                  name="notes"
                  rows="2"
                  maxlength="1500"
                  :placeholder="features.bookingNotesHint"
                ></textarea>
              </label>

              <div v-if="errorMessage" class="booking-error" role="alert">{{ errorMessage }}</div>

              <div class="booking-submit-row">
                <p class="booking-fine-print">{{ finePrint }}</p>
                <button class="button" type="submit" :disabled="submitting">
                  {{ submitting ? 'Submitting…' : features.bookingSubmitLabel }}
                  <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg>
                </button>
              </div>
            </fieldset>
          </form>
        </div>
      </div>

      <dialog
        ref="resultDialogRef"
        class="booking-result"
        :aria-labelledby="section.id + '-result-title'"
        @click="handleBackdrop"
      >
        <div class="dialog-heading">
          <h3 :id="section.id + '-result-title'">Request received</h3>
          <button type="button" class="button button-outline button-small" autofocus @click="closeResult">Close</button>
        </div>
        <div class="booking-ref-banner">
          <span>Reference ID</span>
          <strong>{{ bookingRef }}</strong>
        </div>
        <pre tabindex="0">{{ summaryText }}</pre>
        <div class="action-row">
          <a
            v-if="whatsappShareUrl"
            class="button button-small"
            :href="whatsappShareUrl"
            target="_blank"
            rel="noopener noreferrer"
          >Share on WhatsApp <svg aria-hidden="true"><use href="assets/shared/icons.svg#arrow-up"></use></svg></a>
          <button type="button" class="button button-outline button-small" @click="copyConfirmation">Copy confirmation</button>
        </div>
        <p role="status" aria-live="polite" :class="{ 'is-error': feedbackIsError }">{{ feedbackText }}</p>
      </dialog>
    </section>
  `
};
