import { computed, onBeforeUnmount, onMounted, ref } from "../../vendor/vue.esm-browser.prod.js";

export const FilterPopover = {
  name: "FilterPopover",
  props: {
    modelValue: { type: Array, default: () => [] },
    options: { type: Array, required: true },
    prefix: { type: String, required: true },
    allLabel: { type: String, required: true },
    pluralUnit: { type: String, required: true },
    totalCount: { type: Number, required: true },
    shownCount: { type: Number, required: true },
    ariaLabel: { type: String, required: true },
    align: { type: String, default: "right" }
  },
  emits: ["update:modelValue", "open-change"],
  setup(props, { emit }) {
    const pickerRef = ref(null);
    const menuOpen = ref(false);

    const setOpen = next => {
      if (menuOpen.value === next) return;
      menuOpen.value = next;
      emit("open-change", next);
    };

    const isSelected = value => props.modelValue.includes(value);

    const summary = computed(() => {
      const sel = props.modelValue;
      if (!sel.length) return `All (${props.totalCount})`;
      if (sel.length === 1) {
        const match = props.options.find(opt => opt.value === sel[0]);
        const labelText = match ? match.label : sel[0];
        return `${labelText} (${props.shownCount})`;
      }
      return `${sel.length} ${props.pluralUnit} (${props.shownCount})`;
    });

    const triggerText = computed(() => `${props.prefix}: ${summary.value}`);

    const toggleOption = value => {
      const next = isSelected(value)
        ? props.modelValue.filter(item => item !== value)
        : [...props.modelValue, value];
      // Selecting every option normalizes back to All (empty selection).
      emit("update:modelValue", next.length === props.options.length ? [] : next);
    };

    const selectAll = () => {
      emit("update:modelValue", []);
    };

    const toggleMenu = () => setOpen(!menuOpen.value);

    const onDocumentClick = event => {
      if (!menuOpen.value) return;
      if (pickerRef.value && !pickerRef.value.contains(event.target)) {
        setOpen(false);
      }
    };

    const onKeyDown = event => {
      if (event.key === "Escape" && menuOpen.value) {
        setOpen(false);
      }
    };

    onMounted(() => {
      document.addEventListener("click", onDocumentClick);
      document.addEventListener("keydown", onKeyDown);
    });

    onBeforeUnmount(() => {
      document.removeEventListener("click", onDocumentClick);
      document.removeEventListener("keydown", onKeyDown);
    });

    return {
      pickerRef,
      menuOpen,
      triggerText,
      isSelected,
      toggleOption,
      selectAll,
      toggleMenu
    };
  },
  template: `
    <div ref="pickerRef" class="filter-picker">
      <button
        type="button"
        class="button button-outline button-small filter-picker-trigger"
        :class="{ 'is-filtered': modelValue.length > 0 }"
        :title="triggerText"
        :aria-expanded="String(menuOpen)"
        aria-haspopup="true"
        @click="toggleMenu"
      >
        <span class="filter-picker-text">{{ triggerText }}</span>
        <svg class="filter-picker-chevron" aria-hidden="true"><use href="assets/shared/icons.svg#chevron"></use></svg>
      </button>
      <div
        v-if="menuOpen"
        class="filter-picker-popover"
        :class="align === 'left' ? 'align-left' : 'align-right'"
        role="group"
        :aria-label="ariaLabel"
      >
        <div class="filter-picker-head">
          <button
            type="button"
            class="filter-picker-all"
            :class="{ 'is-active': modelValue.length === 0 }"
            @click="selectAll"
          >
            {{ allLabel }} ({{ totalCount }})
          </button>
          <span class="filter-picker-count">{{ shownCount }} shown</span>
        </div>
        <div class="filter-picker-list">
          <label
            v-for="opt in options"
            :key="opt.value"
            class="filter-picker-option"
            :class="{ 'is-checked': isSelected(opt.value) }"
          >
            <input
              type="checkbox"
              :checked="isSelected(opt.value)"
              @change="toggleOption(opt.value)"
            >
            <span class="filter-picker-label" :class="{ 'is-muted': opt.muted }" :title="opt.label">{{ opt.label }}</span>
            <span class="filter-picker-badge">{{ opt.count }}</span>
          </label>
        </div>
      </div>
    </div>
  `
};
