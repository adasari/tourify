import { computed, onBeforeUnmount, onMounted, ref } from "../../vendor/vue.esm-browser.prod.js";
import {
  collectPhotoLabelOptions,
  filterPhotosByLabels,
  mediaPreviewSrc,
  NO_PHOTO_LABEL,
  normalizePhotoCategory
} from "../../shared/shared.js";
import { FilterPopover } from "./FilterPopover.js";

export const GalleryPanel = {
  name: "GalleryPanel",
  components: { FilterPopover },
  props: {
    section: { type: Object, required: true },
    labels: { type: Object, required: true },
    photos: { type: Array, required: true }
  },
  setup(props) {
    const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
    const userPaused = ref(reducedMotion.matches);
    const selectedLabels = ref([]);

    const labelOptions = computed(() =>
      collectPhotoLabelOptions(props.photos).map(opt => ({
        ...opt,
        muted: opt.value === NO_PHOTO_LABEL
      }))
    );

    const filteredPhotos = computed(() => {
      const matched = filterPhotosByLabels(props.photos, selectedLabels.value);
      return matched.length ? matched : (props.photos || []);
    });

    const effectivePaused = computed(() => userPaused.value || filteredPhotos.value.length < 2);

    const rows = computed(() => {
      const srcPhotos = filteredPhotos.value;
      if (!srcPhotos.length) return [];
      return [0, 1].map(rowIdx => {
        const ordered = rowIdx ? [...srcPhotos].reverse() : srcPhotos;
        const count = Math.max(6, ordered.length);
        const items = [];
        for (let i = 0; i < count; i++) {
          const photo = ordered[i % ordered.length];
          items.push({
            key: `${rowIdx}-${i}-${photo.id || photo.src}`,
            src: mediaPreviewSrc(photo.src),
            alt: i < ordered.length ? photo.alt : "",
            label: normalizePhotoCategory(photo.category)
          });
        }
        return { reverse: Boolean(rowIdx), items };
      });
    });

    const togglePaused = () => {
      if (filteredPhotos.value.length < 2) return;
      userPaused.value = !userPaused.value;
    };

    const onMotionChange = event => {
      userPaused.value = event.matches;
    };

    onMounted(() => reducedMotion.addEventListener("change", onMotionChange));
    onBeforeUnmount(() => reducedMotion.removeEventListener("change", onMotionChange));

    return {
      selectedLabels,
      labelOptions,
      filteredPhotos,
      effectivePaused,
      rows,
      togglePaused
    };
  },
  template: `
    <section :id="section.id" class="gallery-section wrap screen-section" :aria-labelledby="section.id + '-title'">
      <div class="gallery-heading">
        <div>
          <p v-if="labels.galleryEyebrow" class="eyebrow">{{ labels.galleryEyebrow }}</p>
          <h2 :id="section.id + '-title'">{{ labels.galleryTitle }}</h2>
        </div>
        <div class="gallery-controls">
          <FilterPopover
            v-if="labelOptions.length"
            v-model="selectedLabels"
            :options="labelOptions"
            prefix="Labels"
            all-label="All photos"
            plural-unit="labels"
            :total-count="photos.length"
            :shown-count="filteredPhotos.length"
            aria-label="Filter gallery photos by label"
            align="right"
          />
          <button
            type="button"
            class="button button-outline button-small"
            :aria-pressed="String(effectivePaused)"
            :disabled="filteredPhotos.length < 2"
            @click="togglePaused"
          >
            {{ effectivePaused ? 'Play photo ribbons' : 'Pause photo ribbons' }}
          </button>
        </div>
      </div>
      <div class="photo-ribbons" :class="{ 'is-paused': effectivePaused }">
        <div
          v-for="(row, rowIdx) in rows"
          :key="rowIdx"
          class="photo-ribbon"
          :class="{ reverse: row.reverse }"
        >
          <div class="ribbon-group">
            <figure
              v-for="img in row.items"
              :key="img.key"
              class="ribbon-item"
            >
              <img
                :src="img.src"
                :alt="img.alt"
                loading="lazy"
                width="340"
                height="220"
              >
              <figcaption v-if="img.label" class="ribbon-label">{{ img.label }}</figcaption>
            </figure>
          </div>
          <div class="ribbon-group" aria-hidden="true">
            <div
              v-for="img in row.items"
              :key="'dup-' + img.key"
              class="ribbon-item"
            >
              <img
                :src="img.src"
                alt=""
                loading="lazy"
                width="340"
                height="220"
              >
              <span v-if="img.label" class="ribbon-label">{{ img.label }}</span>
            </div>
          </div>
        </div>
      </div>
    </section>
  `
};
