<div align="center">
  <img src="../frontend/public/favicon.svg" width="64" height="64" alt="Pechincha Mobile brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha — Mobile

  **Native Android & iOS companion app built with React Native, Expo SDK 58, Expo Router, and NativeWind.**

  [![React Native 0.88](https://img.shields.io/badge/React_Native-0.88-61DAFB?style=flat-square&logo=react)](https://reactnative.dev)
  [![Expo SDK 58](https://img.shields.io/badge/Expo-SDK_58-000020?style=flat-square&logo=expo)](https://expo.dev)
  [![Expo Router](https://img.shields.io/badge/Expo_Router-v58-000020?style=flat-square&logo=expo)](https://docs.expo.dev/router/introduction/)
  [![NativeWind v4](https://img.shields.io/badge/NativeWind-v4-06B6D4?style=flat-square&logo=tailwindcss)](https://www.nativewind.dev/)
  [![TypeScript ~6.0](https://img.shields.io/badge/TypeScript-~6.0-3178C6?style=flat-square&logo=typescript)](https://www.typescriptlang.org)

  <p>
    <a href="#overview">Overview</a> •
    <a href="#key-features">Key Features</a> •
    <a href="#project-structure">Project Structure</a> •
    <a href="#getting-started">Getting Started</a> •
    <a href="#testing--typechecking">Testing</a> •
    <a href="#production-builds-eas">EAS Builds</a>
  </p>
</div>

---

## Overview

The mobile application brings full feature parity with the Pechincha web dashboard to **Android** and **iOS**, adding native camera scanning, voice recording, secure JWT persistence, and offline-first shopping list support for grocery-aisle usage without mobile signal.

It connects directly to the Go REST API (`/api/v1`) and supports switching between local development and production servers right inside the app.

---

## Key Features

- **Authentication & Initial Setup**: Global auth guard protecting all tabs and modals, initial administrator bootstrap (`/auth/setup-admin`), automatic session validation (`/auth/me`) stored via `expo-secure-store`, and in-app API server configuration.
- **NFC-e QR Scanner & Receipt Photo Capture**: Native camera scanning (`expo-camera`) for Brazilian NFC-e QR codes (with IBGE + Mod-11 check-digit validation) and receipt photography sent to Gemini Vision, paired with a dedicated draft review and confirmation screen (`DRAFT` -> `CONFIRMED`).
- **Voice Purchase Capture & Manual Entry**: Record spoken purchases via `expo-audio` for multimodal Gemini extraction, log manual purchases, inspect itemized receipts, toggle shared-expense status (`is_shared`), and delete records (Admin).
- **Price Comparator, Stores & Residents**: Semantic catalog search (`pgvector`), best-price opportunity and monthly oscillation views, plus household store (CNPJ/CEP lookup) and resident management modals.
- **Offline-First Smart Shopping List**: Backed by live catalog prices (`/analytics/catalog-prices`) and pantry alerts, cached locally in `AsyncStorage` for offline supermarket browsing, grouped by cheapest store, and shareable.
- **Smart Pantry (`Despensa`)**: Active item monitoring, days-remaining forecasts, search and status/category filters, on-demand recalculation, and one-tap dispatch to the shopping list.
- **Household Split & Pix Settlement (`Divisão`)**: Net household balance, Pix key and split-weight configuration, one-tap Pix Copy & Paste (`expo-clipboard`), SVG Pix QR Codes (`qrcode` + `react-native-svg`), payment logging, and settlement history.

---

## Project Structure

```text
mobile/
├── app/
│   ├── _layout.tsx                  # Root Stack, dark mode config & AuthProvider guard
│   ├── (tabs)/
│   │   ├── _layout.tsx              # 5-tab navigator (Compras, Lista, Escanear, Despensa, Divisão)
│   │   ├── index.tsx                # Purchases dashboard & monthly summary
│   │   ├── shopping-list.tsx        # Offline-first store-grouped shopping list
│   │   ├── scanner.tsx              # Live NFC-e QR scanner & receipt camera capture
│   │   ├── pantry.tsx               # Smart pantry inventory & depletion alerts
│   │   └── settlement.tsx           # Household expense split, Pix QR & transfer history
│   └── modal/
│       ├── voice.tsx                # Voice purchase recording (expo-audio + Gemini)
│       ├── confirm-purchase.tsx     # AI draft review & confirmation flow
│       ├── purchase-detail.tsx      # Itemized receipt details, shared toggle & admin delete
│       ├── new-purchase.tsx         # Manual purchase creation
│       ├── price-search.tsx         # Semantic product search, comparison & oscillation
│       └── manage-household.tsx     # Store (CNPJ/CEP) & resident administration
├── components/
│   ├── AuthScreen.tsx               # Login & initial administrator setup screen
│   └── ServerUrlModal.tsx           # Runtime backend API URL switcher
├── contexts/
│   └── auth.tsx                     # JWT session state & auto-logout on 401
├── services/
│   ├── api.ts                       # Typed REST client & API URL resolution
│   ├── storage.ts                   # SecureStore (JWT) & AsyncStorage (cache/config) wrapper
│   ├── shopping.ts                  # Offline shopping list store-grouping logic
│   ├── nfce.ts                      # 44-digit NFC-e parser & IBGE/Mod-11 validator
│   ├── qrcode.ts                    # Pix QR code SVG matrix helpers
│   ├── format.ts                    # Currency, unit & date formatting helpers
│   └── __tests__/                   # Node test runner unit tests (format, nfce, qrcode, shopping)
├── types/
│   └── index.ts                     # Shared domain TypeScript interfaces
├── app.json                         # Expo config, camera/microphone permissions & plugins
└── package.json                     # Dependencies and scripts
```

---

## Getting Started

### 1. Install Dependencies

```bash
cd mobile
npm install
```

> [!TIP]
> On Windows with restricted PowerShell execution policies, run `npm.cmd install` or `cmd /c npm install`.

### 2. Configure Backend API URL

The API client (`services/api.ts`) resolves the backend URL in the following priority order:

1. **In-app custom URL**: Tap the server address on the login screen or home header to point at any local or production backend (e.g., `https://pechincha-api.fly.dev/api/v1`).
2. **Environment variable (`EXPO_PUBLIC_API_URL`)**: Create `mobile/.env.local`:
   ```env
   EXPO_PUBLIC_API_URL=http://YOUR_LOCAL_IP:8080/api/v1
   ```
3. **Development auto-detection**: Uses the Expo dev server `hostUri`, falling back to `http://10.0.2.2:8080/api/v1` on Android emulators and `http://localhost:8080/api/v1` on iOS simulators and web.

### 3. Start Expo

```bash
npx expo start
```

- **Physical device**: Open **Expo Go** (Android / iOS) and scan the terminal QR code.
- **Android emulator**: Press `a`.
- **iOS simulator (macOS)**: Press `i`.

---

## Testing & Typechecking

Run TypeScript type checking and the unit test suite from `mobile/`:

```bash
npx tsc --noEmit
npm test
```

> [!NOTE]
> `npm test` runs Node's built-in test runner against `services/__tests__/*.test.ts` (covering currency/date formatting, NFC-e validation, Pix QR generation, and offline shopping list logic).

---

## Production Builds (EAS)

Use **Expo Application Services (EAS)** to build cloud-signed Android (`APK` / `AAB`) and iOS (`IPA`) binaries:

`eas.json` defines three profiles:

- `development`: dev client APK/IPA (internal distribution, channel `development`). Install once, then run `npx expo start` and open the project in it; the API URL is auto-detected from the Metro host as in Expo Go.
- `preview`: internal-distribution APK (install link/QR), channel `preview`, `EXPO_PUBLIC_API_URL` pointing at the Fly.io API.
- `production`: store build (AAB/IPA) with auto-incremented build number, channel `production`, same API URL.

One-time setup (links the project to your Expo account and adds `extra.eas.projectId` and `updates.url` to `app.json`; already done for this repo):

```bash
npm install -g eas-cli
eas login
eas init
eas update:configure
```

Build:

```bash
eas build -p android --profile development
eas build -p android --profile preview
eas build -p all --profile production
```

### OTA updates (EAS Update)

Only JS/asset changes go over the air; native changes (new plugins or permissions) need a new build.

**CI**: `.github/workflows/mobile-update.yml` publishes to the `preview` channel on every push to `master` that touches `mobile/` (manual runs can pick `production`). It type-checks, runs the tests, exports the bundle with the API URL, checks the URL is in it, then publishes. Needs the repository secret `EXPO_TOKEN` (create it at expo.dev/settings/access-tokens).

**Manually**: SDK 55+ requires `--environment` on `eas update`, and with it local `.env` files are ignored. Do what CI does: export with the URL in the shell, then publish the exported bundle:

```powershell
$env:EXPO_PUBLIC_API_URL = "https://pechincha-api.fly.dev/api/v1"; npx expo export --platform android --platform ios
```

```powershell
eas update --skip-bundler --channel preview --environment preview --message "..."
```

Bump `version` in `app.json` after any native change: `runtimeVersion` follows the app version, so old builds stop receiving updates they cannot run.
