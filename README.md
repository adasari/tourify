# Service Showcase & Booking Platform (Boat Tourism · Events & Banquet Halls)

A reusable, single-window service showcase and booking web platform powered by a lightweight **Go (`net/http`) + SQLite** backend, a generic authenticated `/admin` portal, and a zero-build **Vue 3 ESM** frontend (Slot-Shell + Panel Registry). The same binary, database schema, and REST APIs can run **Boat Tourism** (*River & Reed*), **Event Planning, Decorations & Function/Banquet Halls** (*Marigold & Manor*), or any new service business category with separate UX panels, brand themes, logos, menus, and pricing modes.

## Quick start & Run options

### Prerequisites
- **Go 1.22+** (required to run and build the backend)
- **Node.js 18+** *(optional — only needed for `npm test` / `npm run test:all`)*
- **`sqlite3` CLI** *(optional — useful for inspecting or backing up the SQLite database directly)*

### Option 1 — Boat Tourism (default profile)

By default (`service-config.json` has `"storage.driver": "turso"`), the server connects to **Turso / libSQL** using encrypted credentials (`TURSO_DATABASE_URL`, encrypted `TURSO_AUTH_TOKEN`, and `SECRET_ENCRYPTION_KEY`). On startup, `cmd/server` automatically loads gitignored `.env` / `.env.turso` locally (or Render's `/etc/secrets/.env` Secret File) without overriding real OS/Render environment variables:

```sh
# Default: Turso / libSQL (auto-loads local .env / .env.turso)
go run ./cmd/server
# equivalent npm script:
npm start

# Quick local-only dev start using local SQLite (overrides .env without editing it)
STORE_DRIVER=sqlite ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

Open **http://127.0.0.1:4173** (public) and **http://127.0.0.1:4173/admin** (admin).

### Option 2 — Event Planning, Decorations & Function/Banquet Halls

Uses `profiles/event-planning.json` with its own isolated local SQLite database (`./data-events/`) on port `4174`:

```sh
STORE_DRIVER=sqlite DATA_DIR=data-events FALLBACK_FILE=profiles/event-planning.json PORT=4174 \
  ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

Open **http://127.0.0.1:4174** (public) and **http://127.0.0.1:4174/admin** (admin).

### Option 3 — Run both websites side-by-side

Because each instance takes its own `DATA_DIR`, `FALLBACK_FILE`, and `PORT`, you can run both sites at the same time in two terminals:

```sh
# Terminal 1 — Boat Tourism (http://127.0.0.1:4173)
STORE_DRIVER=sqlite DATA_DIR=data-boat PORT=4173 ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server

# Terminal 2 — Event Planning & Banquet Halls (http://127.0.0.1:4174)
STORE_DRIVER=sqlite DATA_DIR=data-events FALLBACK_FILE=profiles/event-planning.json PORT=4174 \
  ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

### Option 4 — Test on phones/tablets over your local Wi-Fi (LAN)

```sh
HOST=0.0.0.0 PORT=4173 ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

Then open `http://<your-computer-lan-ip>:4173` on any device on the same network.

### Option 5 — Run with Email and/or WhatsApp notifications enabled

```sh
EMAIL_ENABLED=true EMAIL_PROVIDER=brevo EMAIL_API_KEY="xkeysib-..." \
  EMAIL_FROM="desk@yourdomain.com" EMAIL_TO="owner@gmail.com" \
  WHATSAPP_ENABLED=true WHATSAPP_PROVIDER=meta \
  WHATSAPP_META_ACCESS_TOKEN="EAAG..." WHATSAPP_META_PHONE_NUMBER_ID="123456789012345" \
  WHATSAPP_TO="+919876543210" \
  ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

### Option 6 — Custom service config or cache disabled

```sh
# Use a custom JSON service config file
SERVICE_CONFIG=./service-config.prod.json go run ./cmd/server

# Disable in-memory read caching (read straight from SQLite on every request)
CACHE_ENABLED=false go run ./cmd/server
```

### Option 7 — Build & run as a standalone production binary

```sh
go build -o bin/server ./cmd/server

# Local run from compiled binary
ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" ./bin/server

# Production mode (binds 0.0.0.0, enables Secure cookies, enforces >=8-char ADMIN_PASSWORD)
APP_ENV=production PORT=8080 DATA_DIR=/var/data \
  ADMIN_USERNAME=admin ADMIN_PASSWORD="StrongProdPassword123!" ./bin/server
```

### Option 8 — Useful `npm` scripts

```sh
npm start          # go run ./cmd/server
npm test           # Frontend JS unit tests (node --test tests/*.test.mjs)
npm run test:all   # Go backend tests + frontend JS unit tests
```

### Default URLs & first-run files

By default (from `service-config.json`), the server listens on **`127.0.0.1:4173`**:

- Public website: **http://127.0.0.1:4173**
- Admin dashboard: **http://127.0.0.1:4173/admin**
- Health check: **http://127.0.0.1:4173/api/health**

On first startup, the server creates `$DATA_DIR/boat-tourism.sqlite` (SQLite in WAL mode), `$DATA_DIR/uploads/`, seeds starter content from `FALLBACK_FILE` (default `site-config.json`), and bootstraps the admin user in SQLite.

---

## SQLite database & admin password guide

### Does SQLite have a database password?
**No.** `./data/boat-tourism.sqlite` (or `$DATA_DIR/boat-tourism.sqlite`) is a standard local SQLite WAL database with no database-level encryption password. You can open it directly with any SQLite client or `sqlite3 data/boat-tourism.sqlite`.

### Can I fetch the `/admin` password from SQLite?
**No — by design, plaintext passwords are never stored.** The `admin_users.password_hash` column stores a one-way **bcrypt** hash (`$2a$10$...`). You can check which admin usernames exist in SQLite, but you cannot decrypt the password back into plaintext.

### Finding, changing, or resetting the `/admin` password

1. **First local run (when `ADMIN_PASSWORD` was not set):**
   On the very first startup (when `admin_users` is empty and not in production), the server generates a random 12-character password and prints it **once** in the startup logs:
   ```text
   Initial local admin password (save or change in /admin -> Settings): <generated-password>
   ```
   Save it or immediately change it under `/admin` → **Settings** → **Admin Password**.

2. **Check the existing admin username in SQLite:**
   ```sh
   sqlite3 -header -column data/boat-tourism.sqlite \
     "SELECT id, username, created_at, updated_at FROM admin_users;"
   ```

3. **Reset a forgotten admin password (without deleting your data):**
   Stop the server and restart it once with both `ADMIN_USERNAME` and `ADMIN_PASSWORD` set (8–72 characters). On startup, `EnsureAdminUser` updates that user's bcrypt hash in `admin_users` automatically:
   ```sh
   ADMIN_USERNAME=admin ADMIN_PASSWORD="NewStrongPassword123!" go run ./cmd/server
   ```
   After restarting once, the updated hash is saved in SQLite — you do not need to keep `ADMIN_PASSWORD` on subsequent local restarts.

4. **Change password from the Admin UI:**
   Log in to `/admin` → **Settings** → **Admin Password** (requires current password; new password must be 8–72 characters).

5. **Production (`APP_ENV=production` or `RENDER=true`):**
   Auto-generated dev passwords are disabled. If no admin user exists yet, both `ADMIN_USERNAME` and `ADMIN_PASSWORD` (min 8 characters) must be set in environment variables or startup will fail.

### Common SQLite operations

```sh
# Open an interactive SQLite shell
sqlite3 data/boat-tourism.sqlite

# List all tables (admin_users, admin_sessions, business_settings, photos, packages, testimonials, bookings)
sqlite3 data/boat-tourism.sqlite ".tables"

# View recent bookings
sqlite3 -header -column data/boat-tourism.sqlite \
  "SELECT id, reference, customer_name, customer_phone, package_name, travel_date, status FROM bookings ORDER BY created_at DESC LIMIT 20;"

# Force-logout all active /admin browser sessions
sqlite3 data/boat-tourism.sqlite "DELETE FROM admin_sessions;"

# Create a safe online backup (WAL-safe even while the server is running)
sqlite3 data/boat-tourism.sqlite ".backup 'data/backup-$(date +%Y%m%d-%H%M%S).sqlite'"

# Full local reset (deletes DB + WAL files; next start re-seeds from site-config.json & creates a fresh admin user)
rm -f data/boat-tourism.sqlite data/boat-tourism.sqlite-wal data/boat-tourism.sqlite-shm
```

## What's included

### Public website (`/`)
- **Uniform window width (`1400px`)** across every enabled section and the sticky themed navigation header (logo image or built-in icon, customizable brand colors via CSS variables, and extensible menus up to 16 sections).
- **Home (`shared/hero`)**: full-bleed back-and-forth hero carousel with pause, keyboard, and swipe controls, rotating guest testimonials, phone & WhatsApp contact bar, and primary CTA linking directly to `#booking`.
- **Packages (`boat/packages`, `events/packages`)**: split-card showcase built on `PackageCarouselShell` with quick selector pills, **Capacity** display (up to 5,000), optional pricing tiers (can be hidden for quote-based sites), key highlights, poster-only fallback, and **Book now / Enquire**, **Full details** modal, and **Contact us** actions.
- **Photo Gallery (`shared/gallery`)**: framed opposing-direction photo ribbons showcasing enabled photos.
- **Booking / Enquiry (`boat/booking`, `events/booking`)**: built on `BookingPanelShell` with a live selected-package summary card, optional price hiding ("custom quote" mode), optional event venue/hall field, configurable max guest capacity (1–5,000), SQLite persistence via `POST /api/bookings`, and a confirmation modal with Reference ID, WhatsApp follow-up, and copyable summary.
- **FAQs (`shared/faq`, optional menu item)**: responsive 2-column accordion with editable questions & answers configured per site in `/admin` (enabled by default in `profiles/event-planning.json`).
- **Contact us (`shared/contact`)**: dedicated single-window contact section with primary/secondary phone, WhatsApp, email, office/venue address, opening hours, and directions link.

### Authenticated Admin Portal (`/admin`)
- Protected by username + bcrypt password authentication, `HttpOnly; SameSite=Lax` session cookies, same-origin CSRF checks, and sliding-window login rate limiting. Automatically inherits your site's configured brand theme and logo.
- **Dashboard KPIs**: Last 30 Days bookings, Total Bookings, Active Packages, Total Customers.
- **Bookings tab**: toggle between **Last 30 Days** (default) and **All Bookings**, filter by status (`Pending`, `Confirmed`, `Completed`, `Cancelled`), search, update status, or delete. Uses your configured event/travel date and guest labels.
  - **Privacy by default**: customer names, phone numbers, and emails are **masked server-side** by default (`A*** S***`, `********3210`, `a***@example.com`). Admins can reveal a single booking inside the **View Details** modal or toggle **Reveal all details** explicitly.
- **Packages tab**: add, edit, reorder, hide/show, or delete packages with dynamic category dropdowns, **Capacity** (up to 5,000), pricing tiers, highlights, cover photo picker, and inline photo upload.
- **Photos & Gallery tab**: upload JPG/PNG/WebP photos (magic-byte validated, up to 12 MB), toggle visibility on Home & Gallery, edit captions, reorder, or delete.
- **Testimonials tab**: add, edit, reorder, hide/show, or delete guest reviews that rotate across the Home hero slideshow.
- **Notifications tab**: inspect status and send live test alerts for every registered notification channel (**Email**, **WhatsApp**, and any future `notifications.Channel` target added later).
- **Settings tab (Generic Site Customizer)**:
  - **Contact Information & Website Identity**: phone/WhatsApp, email, address, hours, Google Maps URL, logo image upload (`POST /api/admin/logo`) or icon picker, site name, tagline, location, and service noun.
  - **Brand Colors & Theme**: one-click starter presets (Forest Green, Royal Maroon & Gold, Ocean Navy, Warm Terracotta, Midnight Plum) plus 7 live color pickers.
  - **Pricing, Booking & Package Categories**: independently show/hide prices on Packages & Booking, customize hidden-price quote text, toggle the venue/hall field, set max guest capacity (1–5,000), customize booking field labels, and add/edit/remove package categories.
  - **Page Sections, Menu & Panels**: reorder sections, toggle visibility & navbar inclusion, rename menu labels, pick category-specific panel variants (`boat/*`, `events/*`, `shared/*`), click **+ Add FAQ section**, and edit FAQ Q&A pairs inline.
  - **Header & Section Titles + Admin Password**: customize site text labels, toggle demo notice, and change the admin password.

## Deploy on Render

A ready-to-use free-tier `render.yaml` Blueprint and a single-command deploy script (`deploy.sh`) are included.

### First-time setup (one-click Blueprint)

[![Deploy to Render](https://render.com/images/deploy-to-render-button.svg)](https://render.com/deploy?repo=https://github.com/adasari/tourify)

Or open directly from your terminal:

```sh
./deploy.sh --open
```

1. Click **Deploy to Render** above (or visit `https://render.com/deploy?repo=https://github.com/adasari/tourify`).
2. Enter your `ADMIN_PASSWORD` (minimum 8 characters; `ADMIN_USERNAME` defaults to `admin`) and click **Apply**.
3. Render builds the Go server (`GOTOOLCHAIN=auto go build -trimpath -o bin/server ./cmd/server`), boots `./bin/server` with `site-config.json`, and checks `/api/health`.
4. Once live, visit `https://<your-app>.onrender.com/admin` to manage bookings, packages, photos, and site settings.

### Single-command redeploy

```sh
# Test, verify production build, and push main (triggers Render autoDeploy)
./deploy.sh
# or:
npm run deploy

# Stage, commit, verify, and deploy in one command
./deploy.sh -m "Update packages and photos"
```

- If you also configure a Render Deploy Hook URL in `RENDER_DEPLOY_HOOK_URL` (or a gitignored `.env.deploy` file), `./deploy.sh` triggers it right after pushing.
- **Storage note:** With Turso (default) or Firestore, all bookings, settings, packages, and **uploaded photos/logos** (`media_assets` table) persist remotely across Render Free redeploys and sleep/restarts. `$DATA_DIR/uploads/` acts as a local disk cache that automatically re-hydrates from the database whenever a file is missing on disk. Only local `STORE_DRIVER=sqlite` requires a paid Render persistent disk (`plan: starter`, `DATA_DIR=/var/data`).

### Service configuration & backend cache

Backend service settings live in `service-config.json` and can be overridden via environment variables:

```json
{
  "server": { "host": "", "port": "4173" },
  "storage": {
    "driver": "turso",
    "dataDir": "data",
    "sqlite": {
      "fileName": "boat-tourism.sqlite",
      "journalMode": "WAL",
      "busyTimeout": "5s",
      "foreignKeys": true,
      "maxOpenConns": 1
    },
    "turso": {
      "databaseUrl": "",
      "authTokenEncrypted": "",
      "pingTimeout": "15s",
      "maxOpenConns": 10,
      "maxIdleConns": 5,
      "connMaxIdleTime": "20s"
    },
    "firestore": {
      "projectId": "",
      "databaseId": "(default)",
      "collectionPrefix": "",
      "endpoint": "",
      "credentialsEncrypted": "",
      "timeout": "15s"
    }
  },
  "cache": { "enabled": true, "ttl": "10m", "maxEntries": 512 },
  "fallback": { "enabled": true, "file": "site-config.json" },
  "notifications": {
    "email": {
      "enabled": false,
      "provider": "brevo",
      "from": "",
      "to": "",
      "notifyCustomer": true,
      "timeout": "15s"
    },
    "whatsapp": {
      "enabled": false,
      "provider": "meta",
      "to": "",
      "notifyCustomer": true,
      "timeout": "15s",
      "metaApiVersion": "v21.0",
      "templateLanguage": "en",
      "customerTemplate": ""
    }
  }
}
```

- When `cache.enabled` is `true`, a separate `internal/cache` layer wraps the active data store (`CachedStore`) to cache read queries (`GET /api/site`, settings, photos, packages, testimonials, bookings, and dashboard stats) for the configured TTL (default **10 minutes**).
- Every admin/booking write immediately invalidates affected cache keys so updates appear right away. Admin authentication and session management live in `internal/auth.Service` and operate directly against the store's `AdminRepository`, bypassing the read cache.
- Set `"enabled": false` in `service-config.json` or `CACHE_ENABLED=false` to disable caching completely without changing any store or handler code.
- **Default JSON fallback (`fallback`)**: sits outside the cache layer so public site reads follow **Cache → Database → Default JSON** (`site-config.json` by default). When the cache is empty (or disabled) and the database fails, the server returns the default JSON data without caching the fallback — recovering automatically as soon as the database is healthy again.

### Pluggable data stores (`internal/store`) — Turso (default), local SQLite & Google Firestore

All persistence goes through the `store.Store` interface (`internal/store`), with independent driver subpackages configured via **functional options** and **per-driver property validation** routed by `internal/store/factory`:

| Driver (`STORE_DRIVER` / `storage.driver`) | Package | Default? | Notes |
| --- | --- | --- | --- |
| `turso` *(aliases: `tursodb`, `libsql`, `remote`)* | `internal/store/turso` | **Yes (default)** | Remote Turso / libSQL over HTTPS; requires encrypted `enc:v1:...` auth token + `SECRET_ENCRYPTION_KEY` |
| `sqlite` *(aliases: `local`, `sqlite3`, `file`)* | `internal/store/sqlite` | Optional | Local SQLite file (`$DATA_DIR/boat-tourism.sqlite`, WAL mode) |
| `firestore` *(aliases: `google-firestore`, `firehose`, `google-firehose`)* | `internal/store/firestore` | Optional | Google Cloud Firestore REST v1 (supports encrypted Service Account JSON, encrypted bearer token, or local emulator) |

Only the **selected** driver's properties are validated at startup (inactive drivers' settings are ignored).

#### 1. Turso / libSQL (default) with encrypted auth tokens

For security, **plaintext auth tokens are rejected** in both `service-config.json` and environment variables (`TURSO_AUTH_TOKEN` / `DATABASE_AUTH_TOKEN`), as well as `?authToken=...` query parameters. Tokens must be encrypted as `enc:v1:...` (AES-256-GCM + scrypt) and decrypted at startup using `SECRET_ENCRYPTION_KEY` (kept only in your secret environment).

1. **Generate a 256-bit encryption key & encrypt your Turso token:**
   ```sh
   # Generate a random SECRET_ENCRYPTION_KEY (store this only in Render Dashboard / local .env.turso)
   export SECRET_ENCRYPTION_KEY="$(go run ./cmd/server secret keygen)"

   # Encrypt your Turso token via stdin (keeps raw token out of shell args)
   printf '%s' "<your-turso-auth-token>" | go run ./cmd/server secret encrypt
   # Outputs: enc:v1:...
   ```
2. **Option A — Configure via environment variables (recommended for Render & local `.env.turso`):**
   ```sh
   TURSO_DATABASE_URL="libsql://<your-db>.turso.io" \
   TURSO_AUTH_TOKEN="enc:v1:..." \
   SECRET_ENCRYPTION_KEY="<your-generated-key>" \
   ADMIN_USERNAME=admin ADMIN_PASSWORD="StrongPassword123!" \
   go run ./cmd/server
   ```
3. **Option B — Configure URL + encrypted token in `service-config.json`:**
   Set `"driver": "turso"` and populate `storage.turso.databaseUrl` + `storage.turso.authTokenEncrypted` (`enc:v1:...`), and supply only `SECRET_ENCRYPTION_KEY` via environment variable at runtime.
4. **Uploaded images (local cache + DB persistence + automatic previews):** Photos and logos uploaded via `/admin` are saved to both the database (`media_assets` table in SQLite/Turso, or `media_assets` / `media_asset_chunks` in Firestore) and `$DATA_DIR/uploads/`, along with a resized lightweight preview (`max 600px`, EXIF-oriented, JPEG Q80 for opaque images / PNG for transparent images) served via `/uploads/<file>?variant=preview`. Thumbnails, gallery ribbons, logo marks, and admin grids request `?variant=preview` to cut payload size, while the full-screen Hero, Package showcase/modal, and single-photo edit modal stay full resolution. Requests serve directly from local disk when cached; if a file is missing locally (e.g., after a Render redeploy or on a fresh machine), the server hydrates it from the database once — and lazily generates & caches previews for older uploads automatically.

#### 2. Switching to local SQLite
```sh
STORE_DRIVER=sqlite ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
```

#### 3. Switching to Google Cloud Firestore
Encrypt your Google Cloud Service Account JSON (or OAuth bearer token) with `go run ./cmd/server secret encrypt`, then run:
```sh
STORE_DRIVER=firestore \
FIRESTORE_PROJECT_ID="<your-gcp-project>" \
FIRESTORE_CREDENTIALS="enc:v1:..." \
SECRET_ENCRYPTION_KEY="<your-generated-key>" \
go run ./cmd/server
```
For local development against the Firestore emulator (no credentials required):
```sh
STORE_DRIVER=firestore FIRESTORE_PROJECT_ID="demo-tourify" \
  FIRESTORE_EMULATOR_HOST="127.0.0.1:8080" go run ./cmd/server
```

### Notifications (Email, WhatsApp & extensible `notifications.Channel` architecture)

All booking notifications flow through a common `internal/notifications` interface (`notifications.Channel` + `notifications.Dispatcher`), with subpackages `internal/notifications/email` and `internal/notifications/whatsapp`. **Email**, **WhatsApp**, and any future channel (SMS, Slack, Telegram, Webhooks) share the exact same lifecycle hooks, admin API (`GET /api/admin/notifications`, `POST /api/admin/notifications/{channel}/test`), and **Admin → Notifications** tab.

Each channel is **independently enabled or disabled** via `service-config.json` (`notifications.email.enabled`, `notifications.whatsapp.enabled`) or environment variables (`EMAIL_ENABLED`, `WHATSAPP_ENABLED`), and triggers asynchronously on:
- **New booking requests** (`POST /api/bookings`)
- **Booking status updates** (`PATCH /api/admin/bookings/{id}`, skipped if status didn't change)
- **Booking deletions** (`DELETE /api/admin/bookings/{id}`; customer is alerted only when an active `pending`/`confirmed` booking is removed)

All delivery uses **HTTPS APIs only** (zero SMTP ports, no raw passwords, works on Render free tier). Secrets are read **strictly from environment variables**, never from `service-config.json`, and are never exposed by any API endpoint.

#### 1. Email (`notifications.email`)
Pick one of three supported providers via `notifications.email.provider` or `EMAIL_PROVIDER`:

1. **`brevo` (default, easiest with a `@gmail.com` inbox, 300 emails/day free)**
   - Create a free account at Brevo, verify your sender email (works with `@gmail.com` — no custom domain required), and generate a scoped transactional API key.
   - Run with:
     ```sh
     EMAIL_ENABLED=true EMAIL_PROVIDER=brevo EMAIL_API_KEY="xkeysib-..." \
       EMAIL_FROM="yourboatdesk@gmail.com" EMAIL_TO="yourboatdesk@gmail.com" \
       go run ./cmd/server
     ```
2. **`resend` (3,000 emails/month free, custom domain recommended)**
   - Create a sending-only API key in Resend and verify your sending domain.
   - Run with:
     ```sh
     EMAIL_ENABLED=true EMAIL_PROVIDER=resend EMAIL_API_KEY="re_..." \
       EMAIL_FROM="bookings@yourdomain.com" EMAIL_TO="yourboatdesk@gmail.com" \
       go run ./cmd/server
     ```
3. **`gmail_api` (sends directly from your Gmail via OAuth2 `gmail.send`-only scope)**
   - Create a Google Cloud OAuth2 client with the `https://www.googleapis.com/auth/gmail.send` scope (cannot read or delete inbox messages) and mint a refresh token.
   - Run with:
     ```sh
     EMAIL_ENABLED=true EMAIL_PROVIDER=gmail_api \
       GMAIL_CLIENT_ID="..." GMAIL_CLIENT_SECRET="..." GMAIL_REFRESH_TOKEN="..." \
       EMAIL_TO="yourboatdesk@gmail.com" \
       go run ./cmd/server
     ```

#### 2. WhatsApp (`notifications.whatsapp`)
Pick one of two supported HTTPS APIs via `notifications.whatsapp.provider` or `WHATSAPP_PROVIDER`:

1. **`meta` (default — official Meta WhatsApp Business Cloud API)**
   - Create a Meta Business app with WhatsApp enabled, grab your Phone Number ID and permanent System User access token.
   - Run with:
     ```sh
     WHATSAPP_ENABLED=true WHATSAPP_PROVIDER=meta \
       WHATSAPP_META_ACCESS_TOKEN="EAAG..." \
       WHATSAPP_META_PHONE_NUMBER_ID="123456789012345" \
       WHATSAPP_TO="+919876543210" \
       go run ./cmd/server
     ```
   - Optional: set `WHATSAPP_CUSTOMER_TEMPLATE="booking_update"` (and `WHATSAPP_TEMPLATE_LANGUAGE="en"`) to send pre-approved Meta templates to customers outside the 24-hour customer-care window (passes 5 positional body variables: customer name, booking ref, package name, travel date, status).
2. **`twilio` (Twilio WhatsApp Messaging API — great for quick sandbox testing)**
   - Run with:
     ```sh
     WHATSAPP_ENABLED=true WHATSAPP_PROVIDER=twilio \
       WHATSAPP_TWILIO_ACCOUNT_SID="AC..." \
       WHATSAPP_TWILIO_AUTH_TOKEN="..." \
       WHATSAPP_TWILIO_FROM="+14155238886" \
       WHATSAPP_TO="+919876543210" \
       go run ./cmd/server
     ```
   - If `WHATSAPP_TO` is omitted, owner alerts fall back to the primary phone configured in `/admin` → **Settings**.

#### Adding a new notification channel later
Implement `notifications.Channel` in a new subpackage under `internal/notifications/` (e.g., `internal/notifications/slack` or `internal/notifications/sms`) and pass it to `notifications.NewDispatcher(...)` in `cmd/server/main.go`. It will automatically receive all booking lifecycle events, appear under `/admin` → **Notifications**, and support live test sends via `POST /api/admin/notifications/{channel}/test` with no server router or UI changes required.

Verify delivery any time from `/admin` → **Notifications** → click **Send test email** or **Send test WhatsApp**.

### Multi-site reuse & category Panel Registry

The same Go binary, generic SQLite schema/APIs, and generic `/admin` portal can power multiple service businesses without category `if/else` chains or duplicated UI code:

1. **Boat Tourism (default profile — `site-config.json`)**:
   ```sh
   ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
   ```
2. **Event Planning, Decorations & Function/Banquet Halls (`profiles/event-planning.json`)**:
   ```sh
   DATA_DIR=data-events FALLBACK_FILE=profiles/event-planning.json PORT=4174 \
     ADMIN_USERNAME=admin ADMIN_PASSWORD="change-me-123" go run ./cmd/server
   ```
   Open **http://127.0.0.1:4174** (public) and **http://127.0.0.1:4174/admin** (admin).

#### How category panels & extensible menus work
- **Shared Slot Shells (`assets/panels/shared/`)**: `PackageCarouselShell.js` and `BookingPanelShell.js` own all carousel navigation, modal dialogs, booking form validation, and confirmation UX, exposing named Vue slots (`#media-badge`, `#meta`, `#pricing`, `#extra-fields`, etc.).
- **Category-Specific Panels (`assets/panels/boat/`, `assets/panels/events/`)**: Thin components (`boat/packages`, `boat/booking`, `events/packages`, `events/booking`) fill only the category-specific slots — zero `if (category === ...)` branching.
- **Universal Panels (`assets/panels/shared/`)**: `shared/hero`, `shared/gallery`, `shared/faq`, and `shared/contact` work for any business category.
- **Adding menus or switching panels in `/admin`**: Go to `/admin` → **Settings** to change **Brand Colors & Theme**, upload a **Logo**, toggle **Show prices on Booking / Packages**, edit **Package Categories** & **Capacity** limits, reorder/toggle **Page Sections**, switch any section's **Panel Variant**, or click **+ Add FAQ section** to add a 6th menu item with editable Q&A pairs.

#### Adding a new business category or panel later
To support another business vertical (e.g., homestays, catering, photography) with its own UX and zero `if/else` branching:
1. Create thin panel components under `assets/panels/<category>/` wrapping `PackageCarouselShell` and/or `BookingPanelShell` via Vue slots.
2. Register the panel keys (e.g., `<category>/packages`, `<category>/booking`) in `assets/panels/catalog.js` and `assets/panels/registry.js`.
3. Optionally add a starter seed profile JSON under `profiles/<category>.json` and start with `DATA_DIR=data-<category> FALLBACK_FILE=profiles/<category>.json`.

No Go backend routes, SQLite migrations, or `/admin` code changes are required.

### Environment variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `SERVICE_CONFIG` | `./service-config.json` | Optional path to a JSON service configuration file |
| `STORE_DRIVER` (`DB_DRIVER`) | `turso` | Active store backend: `turso` (default), `sqlite` (`local`), or `firestore` (`firehose`) |
| `TURSO_DATABASE_URL` | *(unset)* | Turso / libSQL database URL (`libsql://...` or `https://...`) |
| `TURSO_AUTH_TOKEN` | *(unset)* | Encrypted (`enc:v1:...`) Turso auth token |
| `SECRET_ENCRYPTION_KEY` | *(unset)* | Master key used to decrypt `enc:v1:...` store credentials |
| `FIRESTORE_PROJECT_ID` | *(unset)* | Google Cloud project ID when `STORE_DRIVER=firestore` |
| `FIRESTORE_CREDENTIALS` | *(unset)* | Encrypted (`enc:v1:...`) GCP Service Account JSON or bearer token |
| `FIRESTORE_EMULATOR_HOST` | *(unset)* | Optional local Firestore emulator host (`127.0.0.1:8080`) |
| `CACHE_ENABLED` | `true` | Enable or disable the backend cache layer (`true`/`false`) |
| `CACHE_TTL` | `10m` | Backend cache entry TTL (Go duration string, e.g. `10m`, `5m`, `30s`) |
| `CACHE_MAX_ENTRIES` | `512` | Maximum cached entries kept in memory |
| `FALLBACK_ENABLED` | `true` | Enable or disable serving default JSON when DB fails and cache is empty |
| `FALLBACK_FILE` | `./site-config.json` | Path to starter profile JSON used to seed an empty SQLite DB and serve fallback reads (e.g. `profiles/event-planning.json`) |
| `EMAIL_ENABLED` | `false` | Enable or disable automatic booking email notifications (`true`/`false`) |
| `EMAIL_PROVIDER` | `brevo` | Email provider: `brevo`, `resend`, or `gmail_api` |
| `EMAIL_API_KEY` | *(unset)* | Scoped send-only API key for `brevo` or `resend` (env-only secret) |
| `EMAIL_FROM` | *(Settings Contact email)* | Verified sender email address (optional for `gmail_api`) |
| `EMAIL_TO` | *(Settings Contact email)* | Comma-separated owner Gmail recipient(s) for booking alerts |
| `EMAIL_NOTIFY_CUSTOMER` | `true` | Also email the customer when they provide an email (`true`/`false`) |
| `EMAIL_TIMEOUT` | `15s` | HTTP timeout for email API calls (Go duration string) |
| `GMAIL_CLIENT_ID` | *(unset)* | Google OAuth2 client ID (when `EMAIL_PROVIDER=gmail_api`, env-only) |
| `GMAIL_CLIENT_SECRET` | *(unset)* | Google OAuth2 client secret (when `EMAIL_PROVIDER=gmail_api`, env-only) |
| `GMAIL_REFRESH_TOKEN` | *(unset)* | Google OAuth2 refresh token with `gmail.send` scope (env-only) |
| `WHATSAPP_ENABLED` | `false` | Enable or disable automatic WhatsApp booking notifications (`true`/`false`) |
| `WHATSAPP_PROVIDER` | `meta` | WhatsApp provider: `meta` (Cloud API) or `twilio` |
| `WHATSAPP_TO` | *(Settings Primary phone)* | Comma-separated owner WhatsApp recipient number(s) in E.164 format |
| `WHATSAPP_NOTIFY_CUSTOMER` | `true` | Also message the customer on their booking phone (`true`/`false`) |
| `WHATSAPP_TIMEOUT` | `15s` | HTTP timeout for WhatsApp API calls (Go duration string) |
| `WHATSAPP_META_ACCESS_TOKEN` | *(unset)* | Meta WhatsApp Cloud API System User access token (env-only secret) |
| `WHATSAPP_META_PHONE_NUMBER_ID` | *(unset)* | Meta WhatsApp Business Phone Number ID (env-only) |
| `WHATSAPP_META_API_VERSION` | `v21.0` | Meta Graph API version |
| `WHATSAPP_CUSTOMER_TEMPLATE` | *(unset)* | Optional approved Meta template name for customer alerts outside 24h window |
| `WHATSAPP_TEMPLATE_LANGUAGE` | `en` | Language code for Meta WhatsApp template messages |
| `WHATSAPP_TWILIO_ACCOUNT_SID` | *(unset)* | Twilio Account SID (when `WHATSAPP_PROVIDER=twilio`, env-only) |
| `WHATSAPP_TWILIO_AUTH_TOKEN` | *(unset)* | Twilio Auth Token (when `WHATSAPP_PROVIDER=twilio`, env-only secret) |
| `WHATSAPP_TWILIO_FROM` | *(unset)* | Twilio WhatsApp-enabled sender number (e.g. `+14155238886`) |
| `PORT` | `4173` | HTTP listen port (Render sets this automatically) |
| `HOST` | `127.0.0.1` (`0.0.0.0` in prod) | Listen interface |
| `DATA_DIR` | `./data` | Directory for `boat-tourism.sqlite` and `uploads/` |
| `ADMIN_USERNAME` | `admin` | Initial admin username (bootstrapped when no admin user exists) |
| `ADMIN_PASSWORD` | *(dev fallback only)* | Initial admin password (required in production, min 8 chars) |
| `APP_ENV` / `RENDER` | *(unset)* | Enables `Secure` cookies and enforces non-default `ADMIN_PASSWORD` |

## Testing

Run both the Go backend tests (with race detection) and frontend JS unit tests:

```sh
go test -race -v ./...
npm test
```

## Project structure

```text
boat-tourism/
├── cmd/server/main.go         Go server entrypoint & graceful shutdown
├── internal/
│   ├── auth/                  Store-agnostic auth.Service (admin login, password & session lifecycle), bcrypt, CSRF & rate limiter
│   ├── cache/                 TTL cache wrapper & default JSON fallback store
│   ├── config/                Service config JSON loader, env overrides & per-driver factory validation
│   ├── masking/               Server-side customer PII masking
│   ├── model/                 Domain models, theme/features/sections & validation
│   ├── notifications/         Common notifications.Channel interface & Dispatcher
│   │   ├── email/             Email channel (Brevo, Resend, Gmail OAuth2)
│   │   └── whatsapp/          WhatsApp channel (Meta Cloud API, Twilio)
│   ├── secretbox/             AES-256-GCM + scrypt credential encryption (enc:v1:...)
│   ├── server/                HTTP router, API handlers, upload validation, static whitelist
│   └── store/                 Store & AdminRepository interfaces, functional options & shared helpers
│       ├── factory/           Driver selection & active-only validation/instantiation
│       ├── sqlengine/         Shared SQL schema, migrations, seeding & CRUD engine
│       ├── sqlite/            Local SQLite store implementation + validation
│       ├── turso/             Remote Turso / libSQL store implementation + validation (default)
│       └── firestore/         Google Cloud Firestore REST v1 store implementation + validation
├── profiles/
│   └── event-planning.json    Starter profile for Event Planning, Decor & Banquet Halls
├── index.html                 Public single-page website (Vue 3 Panel Registry shell)
├── admin.html                 Generic authenticated /admin dashboard
├── service-config.json        Backend service, cache, fallback & notification config
├── site-config.json           Default Boat Tourism seed & fallback data
├── render.yaml                Render Go Web Service + persistent disk blueprint
├── assets/
│   ├── admin/                 Generic Vue 3 admin dashboard (admin.js, api.js, admin.css)
│   ├── panels/                Slot-Shell + Panel Registry components (zero build step)
│   │   ├── catalog.js         Admin-consumable panel metadata & FAQ defaults
│   │   ├── registry.js        Panel key -> Vue component lookup map
│   │   ├── faq.css            FAQ accordion & events/hall capacity styles
│   │   ├── shared/            HeroPanel, GalleryPanel, FaqPanel, ContactPanel & slot shells
│   │   ├── boat/              Boat & Tourism PackagesPanel & BookingPanel
│   │   └── events/            Event Planning, Decor & Banquet Hall PackagesPanel & BookingPanel
│   ├── booking/               Booking CSS & pure validation/summary helpers
│   ├── contact/               Contact Us CSS & pure link helpers
│   ├── gallery/               Photo gallery CSS & starter photos
│   ├── home/                  Hero slideshow CSS & starter photos
│   ├── packages/              Package showcase CSS & starter photos
│   ├── shared/                Tokenized layout CSS, icons, Vue nav composable & shared helpers
│   └── vendor/                Self-hosted Vue 3 ESM runtime (zero build step)
└── tests/site.test.mjs        Frontend JS unit tests
```

## Photos

The starter images are illustrative stock photographs distributed under the [Unsplash license](https://unsplash.com/license). Replace them via `/admin` → **Photos & Gallery** with photos you own or are licensed to publish.
