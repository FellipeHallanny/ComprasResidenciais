import { Platform } from 'react-native';
import Constants from 'expo-constants';
import * as FileSystem from 'expo-file-system/legacy';
import { storage } from './storage';
import type {
  GlobalSummaryView,
  Purchase,
  UploadReceiptResponse,
  DeletePurchaseResponse,
  DeletePurchaseItemResponse,
  PantryItemView,
  PantryItemStatus,
  HouseholdBalanceView,
  SettlementTransfer,
  CreateTransferRequest,
  UpdateUserSplitConfigRequest,
  Store,
  CNPJDetails,
  CEPDetails,
  User,
  LoginResponse,
  AuthStatusResponse,
  CanonicalProduct,
  CatalogItemView,
  PriceComparisonView,
  MonthlyPriceOscillation,
} from '../types';

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

async function handleUnauthorized(): Promise<void> {
  await storage.removeToken();
  unauthorizedHandler?.();
}

function normalizeBaseUrl(url: string): string {
  return url.trim().replace(/\/+$/, '');
}

// Descobre o endereço do backend sem depender de IP pessoal hardcoded
export async function getBaseUrl(): Promise<string> {
  const custom = await storage.getCustomApiUrl();
  if (custom && custom.trim() !== '') {
    return normalizeBaseUrl(custom);
  }

  const envUrl = process.env.EXPO_PUBLIC_API_URL;
  if (envUrl && envUrl.trim() !== '') {
    return normalizeBaseUrl(envUrl);
  }

  if (Platform.OS === 'web') {
    return 'http://localhost:8080/api/v1';
  }

  const hostUri = Constants.expoConfig?.hostUri;
  if (hostUri) {
    const host = hostUri.split(':')[0];
    if (host) {
      return `http://${host}:8080/api/v1`;
    }
  }

  if (typeof __DEV__ !== 'undefined' && __DEV__) {
    return Platform.OS === 'android'
      ? 'http://10.0.2.2:8080/api/v1'
      : 'http://localhost:8080/api/v1';
  }

  return '';
}

async function requireBaseUrl(): Promise<string> {
  const baseUrl = await getBaseUrl();
  if (!baseUrl) {
    throw new Error(
      'URL do servidor não configurada. Toque no endereço do servidor para informar a API do Pechincha.'
    );
  }
  return baseUrl;
}

async function request<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
  const baseUrl = await requireBaseUrl();
  const token = await storage.getToken();

  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...((options.headers as Record<string, string>) || {}),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  if (!(options.body instanceof FormData) && !headers['Content-Type']) {
    headers['Content-Type'] = 'application/json';
  }

  const url = `${baseUrl}${endpoint}`;

  let response: Response;
  try {
    response = await fetch(url, {
      ...options,
      headers,
    });
  } catch (netErr: unknown) {
    const msg = netErr instanceof Error ? netErr.message : String(netErr);
    console.error(`[API Network Error] ${url}:`, msg);
    throw new Error(
      `Falha de conexão em ${url}. Verifique se o servidor Go está ativo e acessível.`
    );
  }

  if (response.status === 401) {
    await handleUnauthorized();
    throw new Error('Sessão expirada. Faça login novamente.');
  }

  const contentType = response.headers.get('content-type');
  const isJson = Boolean(contentType && contentType.includes('application/json'));

  if (!response.ok) {
    let errorMsg = `Erro HTTP ${response.status}`;
    if (isJson) {
      try {
        const errJson = await response.json();
        errorMsg = errJson.error || errorMsg;
      } catch {}
    } else {
      const text = await response.text();
      errorMsg = text || errorMsg;
    }
    throw new Error(errorMsg);
  }

  if (isJson) {
    return response.json();
  }
  return {} as T;
}

export function isPurchaseResponse(resp: UploadReceiptResponse | null | undefined): resp is Purchase {
  return Boolean(resp && 'id' in resp && typeof resp.id === 'string' && resp.id.length > 0);
}

export const api = {
  // Auth
  async getAuthStatus(): Promise<AuthStatusResponse> {
    return request<AuthStatusResponse>('/auth/status');
  },

  async setupInitialAdmin(name: string, email: string, password: string): Promise<LoginResponse> {
    const data = await request<LoginResponse>('/auth/setup-admin', {
      method: 'POST',
      body: JSON.stringify({ name, email, password }),
    });
    if (data.token) {
      await storage.setToken(data.token);
    }
    return data;
  },

  async login(email: string, password: string): Promise<LoginResponse> {
    const data = await request<LoginResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
    if (data.token) {
      await storage.setToken(data.token);
    }
    return data;
  },

  async getMe(): Promise<User> {
    return request<User>('/auth/me');
  },

  async logout(): Promise<void> {
    await storage.removeToken();
  },

  // Users
  async getUsers(): Promise<User[]> {
    const data = await request<User[]>('/users');
    return Array.isArray(data) ? data : [];
  },

  async createUser(payload: {
    name: string;
    email?: string;
    phone?: string;
    role: 'ADMIN' | 'MEMBER';
    password?: string;
  }): Promise<User> {
    return request<User>('/users', {
      method: 'POST',
      body: JSON.stringify({
        name: payload.name,
        email: payload.email || '',
        phone: payload.phone || '',
        role: payload.role || 'MEMBER',
        password: payload.password || '',
      }),
    });
  },

  async updateUser(
    id: string,
    payload: {
      name: string;
      email?: string;
      phone?: string;
      role: 'ADMIN' | 'MEMBER';
      is_blocked?: boolean;
      new_password?: string;
    }
  ): Promise<User> {
    return request<User>(`/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify({
        name: payload.name,
        email: payload.email || '',
        phone: payload.phone || '',
        role: payload.role,
        is_blocked: Boolean(payload.is_blocked),
        new_password: payload.new_password,
      }),
    });
  },

  async deleteUser(id: string): Promise<{ action: string; message: string; user_id: string }> {
    return request(`/users/${id}`, { method: 'DELETE' });
  },

  // Stores, CNPJ & CEP
  async getStores(): Promise<Store[]> {
    const data = await request<Store[]>('/stores');
    return Array.isArray(data) ? data : [];
  },

  async createStore(name: string, cnpj?: string, address?: string): Promise<Store> {
    return request<Store>('/stores', {
      method: 'POST',
      body: JSON.stringify({ name, cnpj: cnpj || '', address: address || '' }),
    });
  },

  async updateStore(id: string, data: { name: string; cnpj?: string; address?: string }): Promise<Store> {
    return request<Store>(`/stores/${id}`, {
      method: 'PUT',
      body: JSON.stringify({ name: data.name, cnpj: data.cnpj || '', address: data.address || '' }),
    });
  },

  async deleteStore(id: string): Promise<{ message: string; id: string }> {
    return request(`/stores/${id}`, { method: 'DELETE' });
  },

  async lookupCNPJ(cnpj: string): Promise<CNPJDetails> {
    const clean = cnpj.replace(/\D/g, '');
    return request<CNPJDetails>(`/cnpj/${clean}`);
  },

  async lookupCEP(cep: string): Promise<CEPDetails> {
    const clean = cep.replace(/\D/g, '');
    return request<CEPDetails>(`/cep/${clean}`);
  },

  // Dashboard / Analytics / Catálogo
  async getSummary(): Promise<GlobalSummaryView> {
    return request<GlobalSummaryView>('/analytics/summary');
  },

  async searchProducts(query: string): Promise<CanonicalProduct[]> {
    const data = await request<CanonicalProduct[]>(
      `/analytics/search-products?q=${encodeURIComponent(query)}`
    );
    return Array.isArray(data) ? data : [];
  },

  async getCatalogWithPrices(): Promise<CatalogItemView[]> {
    const data = await request<CatalogItemView[]>('/analytics/catalog-prices');
    return Array.isArray(data) ? data : [];
  },

  async getPriceComparison(productId: string): Promise<PriceComparisonView> {
    return request<PriceComparisonView>(`/analytics/price-comparison/${productId}`);
  },

  async getMonthlyOscillation(productId: string): Promise<MonthlyPriceOscillation> {
    return request<MonthlyPriceOscillation>(`/analytics/price-oscillation/${productId}`);
  },

  // Compras
  async getPurchases(limit = 50, offset = 0): Promise<Purchase[]> {
    const data = await request<Purchase[]>(`/purchases?limit=${limit}&offset=${offset}`);
    return Array.isArray(data) ? data : [];
  },

  async getPurchase(id: string): Promise<Purchase> {
    return request<Purchase>(`/purchases/${id}`);
  },

  async createManualPurchase(purchase: Partial<Purchase>): Promise<Purchase> {
    return request<Purchase>('/purchases/manual', {
      method: 'POST',
      body: JSON.stringify(purchase),
    });
  },

  async confirmPurchase(id: string, purchase: Partial<Purchase>): Promise<Purchase> {
    return request<Purchase>(`/purchases/${id}/confirm`, {
      method: 'PUT',
      body: JSON.stringify(purchase),
    });
  },

  async updatePurchase(id: string, purchase: Partial<Purchase>): Promise<Purchase> {
    return request<Purchase>(`/purchases/${id}`, {
      method: 'PUT',
      body: JSON.stringify(purchase),
    });
  },

  async deletePurchase(id: string): Promise<DeletePurchaseResponse> {
    return request<DeletePurchaseResponse>(`/purchases/${id}`, { method: 'DELETE' });
  },

  async deletePurchaseItem(purchaseId: string, itemId: string): Promise<DeletePurchaseItemResponse> {
    return request<DeletePurchaseItemResponse>(`/purchases/${purchaseId}/items/${itemId}`, {
      method: 'DELETE',
    });
  },

  async updatePurchaseShared(id: string, isShared: boolean): Promise<{ status: string; message: string }> {
    return request(`/purchases/${id}/shared`, {
      method: 'PATCH',
      body: JSON.stringify({ is_shared: isShared }),
    });
  },

  // Leitura NFC-e via Chave de Acesso / URL da SEFAZ (cria rascunho DRAFT)
  async processFiscalKey(fiscalKey: string): Promise<Purchase> {
    return request<Purchase>('/purchases/sefaz', {
      method: 'POST',
      body: JSON.stringify({ fiscal_key: fiscalKey }),
    });
  },

  // Upload de Recibo (Foto/PDF) ou Áudio
  async uploadReceipt(fileUri: string, mimeType = 'audio/m4a'): Promise<UploadReceiptResponse> {
    const baseUrl = await requireBaseUrl();
    const token = await storage.getToken();
    const url = `${baseUrl}/purchases/upload`;

    const headers: Record<string, string> = {
      Accept: 'application/json',
    };
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }

    if (Platform.OS !== 'web' && typeof FileSystem.uploadAsync === 'function') {
      let res: FileSystem.FileSystemUploadResult;
      try {
        res = await FileSystem.uploadAsync(url, fileUri, {
          httpMethod: 'POST',
          uploadType: FileSystem.FileSystemUploadType.MULTIPART,
          fieldName: 'file',
          mimeType,
          headers,
        });
      } catch (netErr: unknown) {
        const msg = netErr instanceof Error ? netErr.message : String(netErr);
        console.error(`[API Upload Error] ${url}:`, msg);
        throw new Error(
          `Falha de conexão em ${url}. Verifique se o servidor Go está ativo e acessível.`
        );
      }

      if (res.status === 401) {
        await handleUnauthorized();
        throw new Error('Sessão expirada. Faça login novamente.');
      }

      if (res.status >= 200 && res.status < 300) {
        return JSON.parse(res.body) as UploadReceiptResponse;
      }

      let errorMsg = `Erro HTTP ${res.status}`;
      try {
        const json = JSON.parse(res.body);
        errorMsg = json.error || errorMsg;
      } catch {}
      throw new Error(errorMsg);
    }

    // Fallback via Blob (Web)
    const fileResp = await fetch(fileUri);
    const blob = await fileResp.blob();
    const formData = new FormData();
    const filename = fileUri.split('/').pop() || 'upload.bin';
    formData.append('file', blob, filename);

    return request<UploadReceiptResponse>('/purchases/upload', {
      method: 'POST',
      body: formData,
    });
  },

  // Despensa Inteligente
  async getPantryItems(): Promise<PantryItemView[]> {
    const data = await request<PantryItemView[]>('/pantry');
    return Array.isArray(data) ? data : [];
  },

  async updatePantryStatus(id: string, status: PantryItemStatus): Promise<void> {
    await request(`/pantry/${id}/status`, {
      method: 'PATCH',
      body: JSON.stringify({ status }),
    });
  },

  async togglePantryMonitored(id: string, isMonitored: boolean): Promise<void> {
    await request(`/pantry/${id}/monitor`, {
      method: 'PATCH',
      body: JSON.stringify({ is_monitored: isMonitored }),
    });
  },

  async recalculatePantry(): Promise<{ message: string }> {
    return request<{ message: string }>('/pantry/recalculate', {
      method: 'POST',
    });
  },

  // Rateio & Balanço Doméstico (SplitWise Pix)
  async getHouseholdBalance(): Promise<HouseholdBalanceView> {
    return request<HouseholdBalanceView>('/settlements/balance');
  },

  async createSettlementTransfer(data: CreateTransferRequest): Promise<SettlementTransfer> {
    return request<SettlementTransfer>('/settlements/transfers', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  },

  async updateUserSplitConfig(
    id: string,
    data: UpdateUserSplitConfigRequest
  ): Promise<{ status: string; message: string }> {
    return request(`/users/${id}/split-config`, {
      method: 'PATCH',
      body: JSON.stringify(data),
    });
  },
};
