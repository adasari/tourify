import { nextSlide, icon } from "./shared.js";

export function setupCarousel({ track, viewport, pause, previous, next, countLabel, count, label, onChange, shouldPause }) {
  const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
  let index = 0;
  let direction = 1;
  let paused = reducedMotion.matches;
  let hovered = false;
  let focused = false;
  let timer;
  function paint(source = "update") {
    track.style.transform = `translateX(-${index * 100}%)`;
    [...track.children].forEach((slide, i) => {
      slide.setAttribute("aria-hidden", String(i !== index));
      slide.inert = i !== index;
    });
    countLabel.textContent = `${String(index + 1).padStart(2, "0")} / ${String(count).padStart(2, "0")}`;
    pause.setAttribute("aria-pressed", String(paused));
    pause.setAttribute("aria-label", `${paused ? "Play" : "Pause"} ${label} slideshow`);
    const desiredIcon = paused ? "play" : "pause";
    if (pause.dataset.icon !== desiredIcon) {
      pause.dataset.icon = desiredIcon;
      pause.replaceChildren(icon(desiredIcon));
    }
    previous.disabled = index === 0;
    next.disabled = index === count - 1;
    pause.disabled = count <= 1;
    onChange?.(index, { source });
  }
  function schedule() {
    clearTimeout(timer);
    if (paused || hovered || focused || document.hidden || count < 2 || shouldPause?.()) return;
    timer = setTimeout(() => {
      ({ index, direction } = nextSlide(index, direction, count));
      paint("auto");
      schedule();
    }, 5500);
  }
  function goTo(target) {
    const nextIndex = Math.max(0, Math.min(count - 1, target));
    if (nextIndex !== index) direction = nextIndex > index ? 1 : -1;
    index = nextIndex;
    paint("goto");
    schedule();
  }
  function move(delta) {
    const nextIndex = Math.max(0, Math.min(count - 1, index + delta));
    if (nextIndex === index) return;
    index = nextIndex;
    direction = delta;
    paint(delta > 0 ? "next" : "prev");
    schedule();
  }
  const onPrev = () => move(-1);
  const onNext = () => move(1);
  const onPause = () => { paused = !paused; paint("pause"); schedule(); };
  const onMouseEnter = () => { hovered = true; schedule(); };
  const onMouseLeave = () => { hovered = false; schedule(); };
  const onFocusIn = () => { focused = true; schedule(); };
  const onFocusOut = event => { if (!viewport.contains(event.relatedTarget)) { focused = false; schedule(); } };
  const onKeyDown = event => {
    if (shouldPause?.()) return;
    if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
      event.preventDefault();
      move(event.key === "ArrowLeft" ? -1 : 1);
    }
  };
  let touchX = null;
  const onTouchStart = event => {
    touchX = event.target.closest("[data-no-swipe]") ? null : event.changedTouches[0].clientX;
  };
  const onTouchEnd = event => {
    if (touchX === null || shouldPause?.()) return;
    const delta = event.changedTouches[0].clientX - touchX;
    touchX = null;
    if (Math.abs(delta) > 55) move(delta < 0 ? 1 : -1);
  };
  const onReducedMotion = event => { paused = event.matches; paint("pause"); schedule(); };

  previous.addEventListener("click", onPrev);
  next.addEventListener("click", onNext);
  pause.addEventListener("click", onPause);
  viewport.addEventListener("mouseenter", onMouseEnter);
  viewport.addEventListener("mouseleave", onMouseLeave);
  viewport.addEventListener("focusin", onFocusIn);
  viewport.addEventListener("focusout", onFocusOut);
  viewport.addEventListener("keydown", onKeyDown);
  viewport.addEventListener("touchstart", onTouchStart, { passive: true });
  viewport.addEventListener("touchend", onTouchEnd, { passive: true });
  document.addEventListener("visibilitychange", schedule);
  reducedMotion.addEventListener("change", onReducedMotion);
  paint("init");
  schedule();
  return {
    goTo,
    refresh: schedule,
    destroy() {
      clearTimeout(timer);
      previous.removeEventListener("click", onPrev);
      next.removeEventListener("click", onNext);
      pause.removeEventListener("click", onPause);
      viewport.removeEventListener("mouseenter", onMouseEnter);
      viewport.removeEventListener("mouseleave", onMouseLeave);
      viewport.removeEventListener("focusin", onFocusIn);
      viewport.removeEventListener("focusout", onFocusOut);
      viewport.removeEventListener("keydown", onKeyDown);
      viewport.removeEventListener("touchstart", onTouchStart);
      viewport.removeEventListener("touchend", onTouchEnd);
      document.removeEventListener("visibilitychange", schedule);
      reducedMotion.removeEventListener("change", onReducedMotion);
    }
  };
}
