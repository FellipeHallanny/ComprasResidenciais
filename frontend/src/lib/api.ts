import type {
  User,
  LoginResponse,
  AuthStatusResponse,
  Store,
  CNPJDetails,
  CEPDetails,
  Purchase,
  CanonicalProduct,
  PriceComparisonView,
  MonthlyPriceOscillation,
  GlobalSummaryView,
  CatalogItemView,
  DeletePurchaseResponse,
  DeletePurchaseItemResponse,
  PantryItemStatus,
  PantryItemView,
  HouseholdBalanceView,
  SettlementTransfer,
  CreateTransferRequest,
  UpdateUserSplitConfigRequest,
} from '../types';
import { auth } from './auth.svelte';

const API_BASE = '/api/v1';

async function handleResponse<T>(res: Response): Promise<T> {
  if (res.status === 401) {
    auth.logout();
    throw new Error('Sessão expirada. Faça login novamente.');
  }

  const contentType = res.headers.get('content-type');
  const isJson = contentType && contentType.includes('application/json');

  if (!res.ok) {
    if (isJson) {
      const err = await res.json();
      throw new Error(err.error || `Erro HTTP ${res.status}`);
    }
    const text = await res.text();
    throw new Error(text || `Erro HTTP ${res.status}`);
  }

  if (isJson) {
    return res.json();
  }
  return {} as T;
}

function authHeaders(): HeadersInit {
  const token = auth.token;
  if (token) {
    return {
      Authorization: `Bearer ${token}`,
    };
  }
  return {};
}

async function authFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const headers = new Headers(init?.headers);
  const authH = authHeaders() as Record<string, string>;
  for (const [k, v] of Object.entries(authH)) {
    headers.set(k, v);
  }
  return fetch(input, {
    ...init,
    headers,
  });
}

export const api = {
  // Auth
  getAuthStatus: async (): Promise<AuthStatusResponse> => {
    const res = await fetch(`${API_BASE}/auth/status`);
    return handleResponse<AuthStatusResponse>(res);
  },

  setupInitialAdmin: async (name: string, email: string, password: string): Promise<LoginResponse> => {
    const res = await fetch(`${API_BASE}/auth/setup-admin`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, email, password }),
    });
    return handleResponse<LoginResponse>(res);
  },

  login: async (email: string, password: string): Promise<LoginResponse> => {
    const res = await fetch(`${API_BASE}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email, password }),
    });
    return handleResponse<LoginResponse>(res);
  },

  getMe: async (): Promise<User> => {
    const res = await authFetch(`${API_BASE}/auth/me`);
    return handleResponse<User>(res);
  },

  // Users
  getUsers: async (): Promise<User[]> => {
    const res = await authFetch(`${API_BASE}/users`);
    const data = await handleResponse<User[]>(res);
    return Array.isArray(data) ? data : [];
  },

  createUser: async (
    nameOrData: string | { name: string; email?: string; phone?: string; role: 'ADMIN' | 'MEMBER'; password?: string },
    email?: string,
    phone?: string,
    password?: string,
    role?: 'ADMIN' | 'MEMBER'
  ): Promise<User> => {
    let payload: { name: string; email: string; phone: string; role: string; password: string };
    if (typeof nameOrData === 'object') {
      payload = {
        name: nameOrData.name,
        email: nameOrData.email || '',
        phone: nameOrData.phone || '',
        role: nameOrData.role || 'MEMBER',
        password: nameOrData.password || '',
      };
    } else {
      payload = {
        name: nameOrData,
        email: email || '',
        phone: phone || '',
        password: password || '',
        role: role || 'MEMBER',
      };
    }

    const res = await authFetch(`${API_BASE}/users`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    return handleResponse<User>(res);
  },

  updateUser: async (id: string, data: { name: string; email?: string; phone?: string; role: 'ADMIN' | 'MEMBER'; is_blocked?: boolean; new_password?: string }): Promise<User> => {
    const res = await authFetch(`${API_BASE}/users/${id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: data.name,
        email: data.email || '',
        phone: data.phone || '',
        role: data.role,
        is_blocked: !!data.is_blocked,
        new_password: data.new_password,
      }),
    });
    return handleResponse<User>(res);
  },

  deleteUser: async (id: string): Promise<{ action: string; message: string; user_id: string }> => {
    const res = await authFetch(`${API_BASE}/users/${id}`, {
      method: 'DELETE',
    });
    return handleResponse<{ action: string; message: string; user_id: string }>(res);
  },

  generateTelegramToken: async (id: string): Promise<{ token: string; expires_in_minutes: number; instructions: string }> => {
    const res = await authFetch(`${API_BASE}/users/${id}/telegram-token`, {
      method: 'POST',
    });
    return handleResponse<{ token: string; expires_in_minutes: number; instructions: string }>(res);
  },

  unlinkTelegram: async (id: string): Promise<{ message: string }> => {
    const res = await authFetch(`${API_BASE}/users/${id}/telegram`, {
      method: 'DELETE',
    });
    return handleResponse<{ message: string }>(res);
  },

  // Stores
  getStores: async (): Promise<Store[]> => {
    const res = await authFetch(`${API_BASE}/stores`);
    const data = await handleResponse<Store[]>(res);
    return Array.isArray(data) ? data : [];
  },

  createStore: async (name: string, cnpj?: string, address?: string): Promise<Store> => {
    const res = await authFetch(`${API_BASE}/stores`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, cnpj: cnpj || '', address: address || '' }),
    });
    return handleResponse<Store>(res);
  },

  updateStore: async (id: string, data: { name: string; cnpj?: string; address?: string }): Promise<Store> => {
    const res = await authFetch(`${API_BASE}/stores/${id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: data.name,
        cnpj: data.cnpj || '',
        address: data.address || '',
      }),
    });
    return handleResponse<Store>(res);
  },

  deleteStore: async (id: string): Promise<{ message: string; id: string }> => {
    const res = await authFetch(`${API_BASE}/stores/${id}`, {
      method: 'DELETE',
    });
    return handleResponse<{ message: string; id: string }>(res);
  },

  // CNPJ Lookup via OpenCNPJ
  lookupCNPJ: async (cnpj: string, signal?: AbortSignal): Promise<CNPJDetails> => {
    const clean = cnpj.replace(/\D/g, '');
    const res = await authFetch(`${API_BASE}/cnpj/${clean}`, { signal });
    return handleResponse<CNPJDetails>(res);
  },

  // CEP Lookup via ViaCEP
  lookupCEP: async (cep: string, signal?: AbortSignal): Promise<CEPDetails> => {
    const clean = cep.replace(/\D/g, '');
    const res = await authFetch(`${API_BASE}/cep/${clean}`, { signal });
    return handleResponse<CEPDetails>(res);
  },

  // Purchases
  getPurchases: async (limit = 20, offset = 0): Promise<Purchase[]> => {
    const res = await authFetch(`${API_BASE}/purchases?limit=${limit}&offset=${offset}`);
    const data = await handleResponse<Purchase[]>(res);
    return Array.isArray(data) ? data : [];
  },

  getPurchase: async (id: string): Promise<Purchase> => {
    const res = await authFetch(`${API_BASE}/purchases/${id}`);
    return handleResponse<Purchase>(res);
  },

  uploadReceipt: async (file: File): Promise<Purchase> => {
    const formData = new FormData();
    formData.append('file', file);
    const res = await authFetch(`${API_BASE}/purchases/upload`, {
      method: 'POST',
      body: formData,
    });
    return handleResponse<Purchase>(res);
  },

  processFiscalKey: async (fiscalKey: string): Promise<Purchase> => {
    const res = await authFetch(`${API_BASE}/purchases/sefaz`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ fiscal_key: fiscalKey }),
    });
    return handleResponse<Purchase>(res);
  },

  createManualPurchase: async (data: Partial<Purchase>): Promise<Purchase> => {
    const res = await authFetch(`${API_BASE}/purchases/manual`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data),
    });
    return handleResponse<Purchase>(res);
  },

  confirmPurchase: async (id: string, purchase: Purchase | Partial<Purchase>): Promise<Purchase> => {
    const res = await authFetch(`${API_BASE}/purchases/${id}/confirm`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(purchase),
    });
    return handleResponse<Purchase>(res);
  },

  updatePurchase: async (id: string, purchase: Purchase | Partial<Purchase>): Promise<Purchase> => {
    const res = await authFetch(`${API_BASE}/purchases/${id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(purchase),
    });
    return handleResponse<Purchase>(res);
  },

  deletePurchase: async (id: string): Promise<DeletePurchaseResponse> => {
    if (!id) {
      throw new Error('ID da compra é obrigatório para exclusão.');
    }
    const res = await authFetch(`${API_BASE}/purchases/${id}`, {
      method: 'DELETE',
    });
    return handleResponse<DeletePurchaseResponse>(res);
  },

  deletePurchaseItem: async (purchaseId: string, itemId: string): Promise<DeletePurchaseItemResponse> => {
    if (!purchaseId || !itemId) {
      throw new Error('ID da compra e ID do item são obrigatórios.');
    }
    const res = await authFetch(`${API_BASE}/purchases/${purchaseId}/items/${itemId}`, {
      method: 'DELETE',
    });
    return handleResponse<DeletePurchaseItemResponse>(res);
  },

  // Analytics
  searchProducts: async (query: string): Promise<CanonicalProduct[]> => {
    const res = await authFetch(`${API_BASE}/analytics/search-products?q=${encodeURIComponent(query)}`);
    const data = await handleResponse<CanonicalProduct[]>(res);
    return Array.isArray(data) ? data : [];
  },

  getCatalogWithPrices: async (): Promise<CatalogItemView[]> => {
    const res = await authFetch(`${API_BASE}/analytics/catalog-prices`);
    const data = await handleResponse<CatalogItemView[]>(res);
    return Array.isArray(data) ? data : [];
  },

  getPriceComparison: async (productId: string): Promise<PriceComparisonView> => {
    const res = await authFetch(`${API_BASE}/analytics/price-comparison/${productId}`);
    return handleResponse<PriceComparisonView>(res);
  },

  getMonthlyOscillation: async (productId: string): Promise<MonthlyPriceOscillation> => {
    const res = await authFetch(`${API_BASE}/analytics/price-oscillation/${productId}`);
    return handleResponse<MonthlyPriceOscillation>(res);
  },

  getGlobalSummary: async (): Promise<GlobalSummaryView> => {
    const res = await authFetch(`${API_BASE}/analytics/summary`);
    return handleResponse<GlobalSummaryView>(res);
  },

  // Alias para retrocompatibilidade
  getSummary: async (): Promise<GlobalSummaryView> => {
    const res = await authFetch(`${API_BASE}/analytics/summary`);
    return handleResponse<GlobalSummaryView>(res);
  },

  // Notificações / Lista de Compras
  sendShoppingListEmail: async (toEmail: string, subjectOrItems: string | any[], text?: string): Promise<{ message: string }> => {
    let listItems: any[] = [];
    if (Array.isArray(subjectOrItems)) {
      listItems = subjectOrItems;
    } else {
      listItems = [{ description: subjectOrItems, details: text || '' }];
    }

    const res = await authFetch(`${API_BASE}/shopping-list/send-email`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ to_email: toEmail, list_items: listItems }),
    });
    return handleResponse<{ message: string }>(res);
  },

  // Despensa Inteligente & Previsão de Reabastecimento (Pantry Predictor)
  getPantryItems: async (): Promise<PantryItemView[]> => {
    const res = await authFetch(`${API_BASE}/pantry`);
    const data = await handleResponse<PantryItemView[]>(res);
    return Array.isArray(data) ? data : [];
  },

  updatePantryStatus: async (id: string, status: PantryItemStatus): Promise<void> => {
    const res = await authFetch(`${API_BASE}/pantry/${id}/status`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status }),
    });
    await handleResponse<{ status: string; message: string }>(res);
  },

  togglePantryMonitored: async (id: string, isMonitored: boolean): Promise<void> => {
    const res = await authFetch(`${API_BASE}/pantry/${id}/monitor`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ is_monitored: isMonitored }),
    });
    await handleResponse<{ status: string; message: string }>(res);
  },

  recalculatePantry: async (): Promise<{ message: string }> => {
    const res = await authFetch(`${API_BASE}/pantry/recalculate`, {
      method: 'POST',
    });
    return handleResponse<{ message: string }>(res);
  },

  // Settlements & SplitWise Pix
  getHouseholdBalance: async (): Promise<HouseholdBalanceView> => {
    const res = await authFetch(`${API_BASE}/settlements/balance`);
    return handleResponse<HouseholdBalanceView>(res);
  },

  createSettlementTransfer: async (data: CreateTransferRequest): Promise<SettlementTransfer> => {
    const res = await authFetch(`${API_BASE}/settlements/transfers`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data),
    });
    return handleResponse<SettlementTransfer>(res);
  },

  getSettlementTransfers: async (limit = 20): Promise<SettlementTransfer[]> => {
    const res = await authFetch(`${API_BASE}/settlements/transfers?limit=${limit}`);
    return handleResponse<SettlementTransfer[]>(res);
  },

  updateUserSplitConfig: async (id: string, data: UpdateUserSplitConfigRequest): Promise<{ status: string; message: string }> => {
    const res = await authFetch(`${API_BASE}/users/${id}/split-config`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data),
    });
    return handleResponse<{ status: string; message: string }>(res);
  },

  updatePurchaseShared: async (id: string, isShared: boolean): Promise<{ status: string; message: string }> => {
    const res = await authFetch(`${API_BASE}/purchases/${id}/shared`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ is_shared: isShared }),
    });
    return handleResponse<{ status: string; message: string }>(res);
  },

  // Admin
  resetDatabase: async (): Promise<{ message: string }> => {
    const res = await authFetch(`${API_BASE}/admin/reset-database`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ confirm: true }),
    });
    return handleResponse<{ message: string }>(res);
  },
};
