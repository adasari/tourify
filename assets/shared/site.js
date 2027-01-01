import { computed, createApp, onMounted, ref } from "../vendor/vue.esm-browser.prod.js";
import {
  applySiteTheme,
  mediaPreviewSrc,
  publishedConfig,
  resolveLogoIcon,
  resolveSiteFeatures,
  resolveSiteLabels,
  resolveSiteSections
} from "./shared.js";
import { resolvePanelComponent } from "../panels/registry.js";
import { useNavigation } from "./navigation.js";

const PublicSiteApp = {
  setup() {
    const config = ref(null);
    const loadError = ref("");
    const headerRef = ref(null);
    const toggleRef = ref(null);
    const selectedPackage = ref({ id: "", seq: 0 });
    const year = new Date().getFullYear();

    const business = computed(() => config.value?.business || {});
    const labels = computed(() => resolveSiteLabels(config.value?.labels));
    const features = computed(() => resolveSiteFeatures(config.value?.features));
    const logoIcon = computed(() => resolveLogoIcon(business.value));
    const logoUrl = computed(() => mediaPreviewSrc(String(business.value.logoUrl || "").trim()));

    const activeSections = computed(() => {
      if (!config.value) return [];
      return resolveSiteSections(config.value.sections, config.value.labels)
        .filter(sec => sec.enabled && Boolean(resolvePanelComponent(sec)));
    });

    const navSections = computed(() => activeSections.value.filter(sec => sec.showInNav));

    const anchors = computed(() => {
      const findHref = (type, fallback) => {
        const match = activeSections.value.find(sec => sec.type === type);
        return match ? `#${match.id}` : fallback;
      };
      const firstId = activeSections.value[0]?.id || "home";
      return {
        home: `#${firstId}`,
        packages: findHref("packages", `#${firstId}`),
        booking: findHref("booking", findHref("contact", `#${firstId}`)),
        contact: findHref("contact", `#${firstId}`)
      };
    });

    const enabledPhotos = computed(() =>
      (config.value?.photos || []).filter(photo => photo.enabled)
    );

    const activeTestimonials = computed(() =>
      Array.isArray(config.value?.testimonials)
        ? config.value.testimonials.filter(item => item && item.active !== false && String(item.quote || "").trim())
        : []
    );

    const { menuOpen, scrolled, activeSectionId, closeMenu, toggleMenu } = useNavigation(
      headerRef,
      toggleRef,
      navSections,
      activeSections
    );

    const handleBookPackage = item => {
      if (!item?.id) return;
      selectedPackage.value = { id: item.id, seq: selectedPackage.value.seq + 1 };
    };

    onMounted(async () => {
      try {
        const data = await publishedConfig();
        config.value = data;
        applySiteTheme(data.theme);
        const bizName = String(data.business.name || "").trim();
        const bizRegion = String(data.business.region || "").trim();
        if (bizName && bizRegion) {
          document.title = `${bizName} | ${bizRegion}`;
        } else if (bizName) {
          document.title = bizName;
        }
        const metaDesc = document.querySelector('meta[name="description"]');
        if (metaDesc && data.business.description) {
          metaDesc.setAttribute("content", data.business.description);
        }
        const firstPhoto = (data.photos || []).find(p => p.enabled) || data.photos?.[0];
        if (firstPhoto?.src) {
          document.body.style.setProperty("--page-backdrop-image", `url("${new URL(firstPhoto.src, document.baseURI).href}")`);
        }
      } catch (error) {
        loadError.value = error?.message || "Could not load site settings.";
      }
    });

    return {
      config,
      loadError,
      headerRef,
      toggleRef,
      year,
      business,
      labels,
      features,
      logoIcon,
      logoUrl,
      activeSections,
      navSections,
      anchors,
      enabledPhotos,
      activeTestimonials,
      selectedPackage,
      menuOpen,
      scrolled,
      activeSectionId,
      closeMenu,
      toggleMenu,
      resolvePanelComponent,
      handleBookPackage
    };
  }
};

createApp(PublicSiteApp).mount("#app");
