import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "../vendor/vue.esm-browser.prod.js";

export function useNavigation(headerRef, toggleRef, navSections) {
  const menuOpen = ref(false);
  const scrolled = ref(false);
  const activeSectionId = ref("");

  const closeMenu = () => { menuOpen.value = false; };
  const toggleMenu = () => { menuOpen.value = !menuOpen.value; };

  let queued = false;
  let lastHeaderHeight = 0;
  let resizeObserver = null;

  const syncHeaderHeight = () => {
    const header = headerRef.value;
    if (!header) return;
    const nextHeight = Math.ceil(header.getBoundingClientRect().height);
    if (nextHeight > 0 && nextHeight !== lastHeaderHeight) {
      lastHeaderHeight = nextHeight;
      document.documentElement.style.setProperty("--header-height", `${nextHeight}px`);
    }
  };

  const updateScroll = () => {
    queued = false;
    scrolled.value = window.scrollY > 5;
    const header = headerRef.value;
    const threshold = (header ? header.getBoundingClientRect().height : 73) + 100;
    const items = navSections.value || [];
    if (!items.length) return;
    let current = items[0].id;
    for (const item of items) {
      const el = document.getElementById(item.id);
      if (el && el.getBoundingClientRect().top <= threshold) current = item.id;
    }
    activeSectionId.value = current;
  };

  const onScroll = () => {
    if (!queued) {
      queued = true;
      requestAnimationFrame(updateScroll);
    }
  };

  const onDocClick = event => {
    if (menuOpen.value && headerRef.value && !headerRef.value.contains(event.target)) {
      closeMenu();
    }
  };

  const onKeyDown = event => {
    if (event.key === "Escape" && menuOpen.value) {
      closeMenu();
      toggleRef.value?.focus();
    }
  };

  onMounted(() => {
    window.addEventListener("scroll", onScroll, { passive: true });
    document.addEventListener("click", onDocClick);
    document.addEventListener("keydown", onKeyDown);
    if (headerRef.value && typeof ResizeObserver !== "undefined") {
      resizeObserver = new ResizeObserver(() => {
        syncHeaderHeight();
        updateScroll();
      });
      resizeObserver.observe(headerRef.value);
    }
    syncHeaderHeight();
    updateScroll();
  });

  watch(navSections, () => {
    nextTick(() => {
      syncHeaderHeight();
      updateScroll();
    });
  }, { deep: true });

  onBeforeUnmount(() => {
    window.removeEventListener("scroll", onScroll);
    document.removeEventListener("click", onDocClick);
    document.removeEventListener("keydown", onKeyDown);
    resizeObserver?.disconnect();
  });

  return { menuOpen, scrolled, activeSectionId, closeMenu, toggleMenu };
}
