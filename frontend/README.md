<div align="center">
  <img src="public/favicon.svg" width="64" height="64" alt="Pechincha Frontend brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha — Frontend

  **Reactive single-page web dashboard built with Svelte 5 runes, Tailwind CSS v4, and TypeScript.**

  [![Svelte 5](https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte)](https://svelte.dev)
  [![Tailwind CSS v4](https://img.shields.io/badge/TailwindCSS-v4-06B6D4?style=flat-square&logo=tailwindcss)](https://tailwindcss.com)
  [![Vite 8](https://img.shields.io/badge/Vite-8-646CFF?style=flat-square&logo=vite)](https://vitejs.dev)
  [![TypeScript ~6.0](https://img.shields.io/badge/TypeScript-~6.0-3178C6?style=flat-square&logo=typescript)](https://www.typescriptlang.org)

  <p>
    <a href="#overview">Overview</a> •
    <a href="#features">Features</a> •
    <a href="#component-structure">Component Structure</a> •
    <a href="#development-scripts">Development Scripts</a> •
    <a href="#mobile-testing-with-https">Mobile Testing</a> •
    <a href="#api-proxy-configuration">API Proxy</a>
  </p>
</div>

---

## Overview

The frontend is a single-page application (SPA) providing a responsive and modern interface for managing household purchases, reviewing unit-normalized prices, analyzing price trends, generating store-optimized shopping lists, and linking external channels like Telegram.

The application leverages **Svelte 5 Runes** (`$state`, `$derived`, `$props`, `$effect`, snippets) for state management and DOM reactivity, styled with **Tailwind CSS v4** and rendered with **Lucide** icons.

---

## Features

- **Reactive Purchase Capture**: Upload receipt photos or PDFs, review AI-extracted line items, edit quantities, adjust package sizes, and confirm purchases in an interactive modal.
- **Mobile QR Code Camera Scanner**: Scan Brazilian NFC-e QR codes straight from physical paper receipts using `html5-qrcode`.
- **Unit Price Normalization UI**: View prices standardized into R$/kg, R$/L, or R$/unit for transparent comparisons.
- **Price Oscillation Graphs**: Visualize how commodity prices fluctuate across the 4 monthly periods (days 1–7, 8–14, 15–21, 22–31).
- **Interactive Store Map**: Geolocation selection for stores using Leaflet maps with custom pin drops and address auto-fill.
- **Smart Shopping List**: Plan pending household items, visualize store-specific groupings for optimal route planning, and send formatted lists via email.
- **Resident Administration & Telegram Pairing**: Manage household members, inspect spend shares, soft-block departed residents, and generate 6-digit verification codes to link mobile Telegram accounts.
- **Session & Role Security**: Integrated JWT authentication with auto-redirects and role-based permissions (Member vs. Admin actions).

---

## Component Structure

```
frontend/src/
├── components/
│   ├── Header.svelte                # Navigation bar, user profile, and global KPIs
│   ├── LoginView.svelte             # JWT login & initial administrator setup
│   ├── PurchaseList.svelte          # Purchase list, item breakdown, and filters
│   ├── PurchaseModal.svelte         # Receipt upload, manual entry & item editing
│   ├── QrCodeScannerModal.svelte    # Live camera NFC-e QR code reader
│   ├── ProductSearch.svelte         # Semantic search input with autocomplete
│   ├── ProductHistoryTable.svelte   # Historical purchase records for a product
│   ├── OpportunityCard.svelte       # Store savings recommendations
│   ├── PriceOscillationChart.svelte # Monthly 4-period price curve visualization
│   ├── StoresView.svelte            # Store directory and address management
│   ├── LocationPickerModal.svelte   # Leaflet map picker for store coordinates
│   ├── ShoppingListView.svelte      # Store-grouped shopping list dashboard
│   ├── ShoppingListModal.svelte     # Quick-add modal for shopping list items
│   ├── HouseholdUsers.svelte        # Resident management & Telegram pairing
│   └── GlobalSummary.svelte         # Monthly spend summary & store metrics
├── lib/
│   └── api.ts                       # Typed HTTP client & API abstraction
├── App.svelte                       # Main layout and tab routing
├── types.ts                         # Domain TypeScript interfaces
├── app.css                          # Tailwind CSS v4 entrypoint
└── main.ts                          # Svelte 5 application mounting point
```

---

## Development Scripts

| Command | Description |
| :--- | :--- |
| `npm run dev` | Starts the local Vite development server on `http://localhost:5173`. |
| `npm run dev:https` | Starts the development server with local SSL certificate via `@vitejs/plugin-basic-ssl`. |
| `npm run check` | Runs Svelte diagnostic checking (`svelte-check`) and TypeScript verification. |
| `npm run build` | Compiles the production bundle to `frontend/dist/`. |
| `npm run preview` | Locally previews the production build. |

---

## Mobile Testing with HTTPS

When testing camera-based features (such as scanning NFC-e QR codes from paper receipts) from a physical mobile device on your local Wi-Fi, run:

```bash
npm run dev:https -- --host
```

> [!IMPORTANT]
> Modern mobile browsers (iOS Safari, Android Chrome) restrict camera hardware access (`navigator.mediaDevices.getUserMedia`) strictly to secure contexts (`localhost` or `https://`). The `dev:https` script generates a self-signed development certificate to allow camera permissions across LAN devices.

---

## API Proxy Configuration

The Vite development server is configured in `vite.config.ts` to automatically proxy all requests starting with `/api` directly to the Go backend:

```ts
// vite.config.ts
server: {
  proxy: {
    '/api': {
      target: 'http://localhost:8080',
      changeOrigin: true,
    },
  },
}
```

This avoids CORS issues during local development while allowing relative path fetches in the client code (`fetch('/api/v1/...')`).
