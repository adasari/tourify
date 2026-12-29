let unauthorizedHandler = null;

export function onUnauthorized(handler) {
  unauthorizedHandler = handler;
}

export async function api(url, options = {}) {
  const res = await fetch(url, { credentials: "same-origin", ...options });
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && url !== "/api/admin/login") {
    unauthorizedHandler?.();
    throw new Error(data.error || "Session expired. Please sign in again.");
  }
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data;
}

export function jsonRequest(method, body) {
  return {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body)
  };
}

export async function uploadPhotoFile(file, folder = "home", category = "") {
  const alt = file.name.replace(/\.[^.]+$/, "").replace(/[-_]+/g, " ").trim() || "Gallery photo";
  const params = new URLSearchParams({ alt: alt.slice(0, 140), folder, enabled: "true" });
  const trimmedCategory = String(category || "").trim();
  if (trimmedCategory) params.set("category", trimmedCategory.slice(0, 40));
  return api(`/api/admin/photos/upload?${params}`, {
    method: "POST",
    headers: { "Content-Type": file.type || "application/octet-stream" },
    body: file
  });
}

export async function uploadLogoFile(file) {
  return api("/api/admin/logo", {
    method: "POST",
    headers: { "Content-Type": file.type || "application/octet-stream" },
    body: file
  });
}
