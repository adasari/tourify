import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "../vendor/vue.esm-browser.prod.js";
import { parseSectionHash } from "./shared.js";

export function useNavigation(headerRef, toggleRef, navSections, activeSections = navSections) {
  const menuOpen = ref(false);
  const scrolled = ref(false);
  const activeSectionId = ref("");

  const closeMenu = () => { menuOpen.value = false; };
  const toggleMenu = () => { menuOpen.value = !menuOpen.value; };

  let queued = false;
  let lastHeaderHeight = 0;
  let resizeObserver = null;
  let initialHashHandled = false;
  let userInteracted = false;
  let loadTimer = null;
  let loadListenerAttached = false;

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

  const scrollToCurrentHash = () => {
    const targetId = parseSectionHash(window.location.hash);
    if (!targetId) return false;
    const target = document.getElementById(targetId);
    if (!target) return false;
    const headerHeight = headerRef.value
      ? Math.ceil(headerRef.value.getBoundingClientRect().height)
      : 73;
    const top = Math.max(0, Math.round(window.scrollY + target.getBoundingClientRect().top - headerHeight));
    window.scrollTo({ top, behavior: "instant" });
    return true;
  };

  const cancelPendingHashRestore = () => {
    userInteracted = true;
    clearTimeout(loadTimer);
    window.removeEventListener("keydown", onScrollKeyDown);
    if (loadListenerAttached) {
      window.removeEventListener("load", onWindowLoad);
      loadListenerAttached = false;
    }
  };

  const onWindowLoad = () => {
    loadListenerAttached = false;
    if (userInteracted) return;
    loadTimer = setTimeout(() => {
      if (userInteracted) return;
      syncHeaderHeight();
      if (scrollToCurrentHash()) updateScroll();
    }, 0);
  };

  const restoreInitialHash = () => {
    if (initialHashHandled || userInteracted) return;
    if (!parseSectionHash(window.location.hash)) {
      initialHashHandled = true;
      return;
    }
    if (!scrollToCurrentHash()) return;
    initialHashHandled = true;
    updateScroll();
    requestAnimationFrame(() => {
      if (userInteracted) return;
      syncHeaderHeight();
      scrollToCurrentHash();
      updateScroll();
    });
    if (document.readyState !== "complete" && !loadListenerAttached) {
      loadListenerAttached = true;
      window.addEventListener("load", onWindowLoad, { once: true });
    }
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

  const onScrollKeyDown = event => {
    if (["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", " "].includes(event.key)) {
      cancelPendingHashRestore();
    }
  };

  onMounted(() => {
    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("wheel", cancelPendingHashRestore, { passive: true, once: true });
    window.addEventListener("touchstart", cancelPendingHashRestore, { passive: true, once: true });
    window.addEventListener("pointerdown", cancelPendingHashRestore, { passive: true, once: true });
    window.addEventListener("keydown", onScrollKeyDown, { passive: true });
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
    restoreInitialHash();
    updateScroll();
  });

  watch([navSections, activeSections], () => {
    nextTick(() => {
      syncHeaderHeight();
      restoreInitialHash();
      updateScroll();
    });
  }, { deep: true });

  onBeforeUnmount(() => {
    clearTimeout(loadTimer);
    if (loadListenerAttached) window.removeEventListener("load", onWindowLoad);
    window.removeEventListener("scroll", onScroll);
    window.removeEventListener("wheel", cancelPendingHashRestore);
    window.removeEventListener("touchstart", cancelPendingHashRestore);
    window.removeEventListener("pointerdown", cancelPendingHashRestore);
    window.removeEventListener("keydown", onScrollKeyDown);
    document.removeEventListener("click", onDocClick);
    document.removeEventListener("keydown", onKeyDown);
    resizeObserver?.disconnect();
  });

  return { menuOpen, scrolled, activeSectionId, closeMenu, toggleMenu };
}
