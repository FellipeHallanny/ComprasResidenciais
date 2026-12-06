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
    <a href="#project-structure">Project Structure</a> •
    <a href="#development-scripts">Development Scripts</a> •
    <a href="#mobile-testing-with-https">Mobile Testing</a> •
    <a href="#api-configuration--deployment">API & Deployment</a>
  </p>
</div>

---

## Overview

The web frontend is a dark-first single-page application (SPA) organized around six core workspaces—**Preços** (Prices), **Compras** (Purchases), **Despensa** (Pantry), **Lista de Compras** (Shopping List), **Racha da Casa** (Expense Split & Residents), and **Lojas** (Stores)—plus a dedicated 404 fallback view.

It uses **Svelte 5 Runes** (`$state`, `$derived`, `$props`, `$effect`) for reactive state management, **Tailwind CSS v4** for styling, **Lucide** icons, **Leaflet** for store geolocation, and `qrcode` / `html5-qrcode` for Pix and NFC-e QR workflows.

---

## Features

- **Price Comparator & Analytics**: Semantic product search, cross-store unit price normalization (`R$/kg`, `R$/L`, `R$/unit`), savings opportunity cards, 4-cycle monthly price oscillation charts, and global monthly KPIs.
- **Multimodal Purchase Capture & Review**: Upload receipt images or PDFs for Gemini extraction, scan Brazilian NFC-e QR codes via live camera (`html5-qrcode`), or log manual purchases with item/receipt discounts, timezone-safe dates, and shared-expense flags (`is_shared`).
- **Smart Pantry (`Despensa`)**: Live low-stock/out-of-stock alert badge in the navigation bar, estimated days remaining per product, manual status overrides, monitoring toggles, and on-demand recalculation.
- **Smart Shopping List (`Lista de Compras`)**: Group items by cheapest retailer using catalog prices and pantry alerts, with quick-add support and formatted email export.
- **Household Split & Pix (`Racha da Casa`)**: SplitWise-style net balance dashboard, resident split-weight and Pix key configuration, accessible SVG Pix QR Codes (*Pix Copia e Cola*), transfer logging, and 8-character Telegram account pairing.
- **Store Directory & Lookups (`Lojas`)**: Automatic Brazilian CNPJ (OpenCNPJ) and CEP (ViaCEP) autofill paired with an interactive Leaflet coordinate picker.
- **Auth, Accessibility & SEO**: JWT session management with initial admin bootstrap and role-based actions (Member vs. Admin), accessible alt texts and ARIA landmarks, custom `NotFoundView`, Open Graph / Twitter Card metadata (`og-image.png`), `robots.txt`, and `sitemap.xml`.

---

## Project Structure

```text
frontend/
├── public/
│   ├── favicon.svg                  # Pechincha SVG brand mark
│   ├── og-image.png                 # Social sharing Open Graph / Twitter Card image
│   ├── robots.txt                   # Search engine & AI crawler rules
│   └── sitemap.xml                  # Public route sitemap
├── src/
│   ├── components/
│   │   ├── Header.svelte            # Navigation tabs, pantry alert badge & session menu
│   │   ├── LoginView.svelte         # JWT login & initial administrator bootstrap
│   │   ├── NotFoundView.svelte      # Custom 404 view for unknown paths
│   │   ├── GlobalSummary.svelte     # Monthly spend KPIs & store breakdown
│   │   ├── ProductSearch.svelte     # Semantic catalog search with autocomplete
│   │   ├── OpportunityCard.svelte   # Best-store & savings opportunity highlight
│   │   ├── PriceOscillationChart.svelte # 4-period monthly price curve
│   │   ├── ProductHistoryTable.svelte   # Historical purchases for a canonical product
│   │   ├── PurchaseList.svelte      # Purchase history, discounts, shared toggle & admin actions
│   │   ├── PurchaseModal.svelte     # Receipt upload, manual entry, discounts & draft editing
│   │   ├── QrCodeScannerModal.svelte    # Live camera NFC-e QR code scanner
│   │   ├── PantryView.svelte        # Smart pantry status, overrides & recalculation
│   │   ├── ShoppingListView.svelte  # Store-grouped shopping list dashboard
│   │   ├── ShoppingListModal.svelte # Quick-add shopping list modal
│   │   ├── SettlementView.svelte    # Household split balance, Pix QR SVGs & transfers
│   │   ├── HouseholdUsers.svelte    # Resident management, split config & Telegram pairing
│   │   ├── StoresView.svelte        # Store directory with CNPJ/CEP autofill
│   │   └── LocationPickerModal.svelte   # Leaflet map coordinate picker
│   ├── lib/
│   │   ├── api.ts                   # Typed HTTP client for /api/v1 endpoints
│   │   ├── auth.svelte.ts           # Reactive Svelte 5 JWT auth store & API_BASE resolution
│   │   ├── cnpj.ts                  # CNPJ formatting & validation helpers
│   │   ├── cep.ts                   # CEP formatting & lookup helpers
│   │   ├── date.ts                  # Timezone-safe purchase date formatting & normalization
│   │   ├── nfce.ts                  # 44-digit NFC-e key extraction & validation
│   │   └── qrcode.ts                # Accessible SVG QR code renderer for Pix BR Codes
│   ├── App.svelte                   # Root layout, client-side routing & data orchestration
│   ├── types.ts                     # Domain TypeScript interfaces
│   ├── app.css                      # Tailwind CSS v4 entrypoint
│   └── main.ts                      # Application mount point
├── index.html                       # Document metadata, Open Graph & Twitter Card tags
└── vite.config.ts                   # Vite 8 config with /api reverse proxy & optional SSL
```

---

## Development Scripts

| Command | Description |
| :--- | :--- |
| `npm run dev` | Starts the Vite dev server on `http://localhost:5173` (accessible on LAN via `host: true`). |
| `npm run dev:https` | Starts the dev server with a self-signed local SSL certificate (`@vitejs/plugin-basic-ssl`). |
| `npm run check` | Runs `svelte-check --tsconfig ./tsconfig.app.json` and Node TypeScript verification. |
| `npm run build` | Builds the production bundle to `frontend/dist/`. |
| `npm run preview` | Locally previews the compiled production bundle. |

---

## Mobile Testing with HTTPS

To test camera-based NFC-e QR scanning from a physical smartphone on your local network:

```bash
npm run dev:https -- --host
```

> [!IMPORTANT]
> Mobile browsers (iOS Safari, Android Chrome) restrict `navigator.mediaDevices.getUserMedia` to secure contexts (`localhost` or `https://`). The `dev:https` script provisions a local self-signed certificate so LAN devices can access the camera.

---

## API Configuration & Deployment

### Local Development Proxy

`vite.config.ts` proxies all `/api` requests directly to the local Go backend (`http://127.0.0.1:8080`), preventing CORS issues while keeping client requests relative (`/api/v1/...`).

### Production Deployment (Cloudflare Pages)

In production, `src/lib/auth.svelte.ts` reads `VITE_API_URL` (falling back to `/api/v1`):

```env
VITE_API_URL=https://pechincha-api.fly.dev/api/v1
```

Configure `VITE_API_URL` in your Cloudflare Pages environment variables, build with `npm run build` (output directory `dist`), and whitelist the frontend origin in the backend's `CORS_ALLOWED_ORIGINS`.
