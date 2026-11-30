import { Platform } from 'react-native';
import Constants from 'expo-constants';
import * as FileSystem from 'expo-file-system/legacy';
import { storage } from './storage';
import type {
  GlobalSummaryView,
  Purchase,
  PantryItemView,
  PantryItemStatus,
  HouseholdBalanceView,
  SettlementTransfer,
  Store,
  User,
  LoginResponse,
  AuthStatusResponse,
} from '../types';

// Descobre o IP do host da máquina onde o Expo está rodando
function getDevHostIp(): string {
  const hostUri = Constants.expoConfig?.hostUri;
  if (hostUri) {
    return hostUri.split(':')[0];
  }
  return '192.168.68.113';
}

export async function getBaseUrl(): Promise<string> {
  const custom = await storage.getCustomApiUrl();
  if (custom && custom.trim() !== '') {
    return custom;
  }
  if (process.env.EXPO_PUBLIC_API_URL) {
    return process.env.EXPO_PUBLIC_API_URL;
  }
  if (Platform.OS === 'web') {
    return 'http://localhost:8080/api/v1';
  }
  const ip = getDevHostIp();
  return `http://${ip}:8080/api/v1`;
}

async function request<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
  const baseUrl = await getBaseUrl();
  const token = await storage.getToken();

  const headers: Record<string, string> = {
    'Accept': 'application/json',
    ...(options.headers as Record<string, string> || {}),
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
  } catch (netErr: any) {
    console.error(`[API Network Error] ${url}:`, netErr?.message);
    throw new Error(`Falha de conexão em ${url}. Verifique se o servidor Go está ativo e na mesma rede Wi-Fi.`);
  }

  if (response.status === 401) {
    await storage.removeToken();
    throw new Error('401');
  }

  const contentType = response.headers.get('content-type');
  const isJson = contentType && contentType.includes('application/json');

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

export const api = {
  // Auth
  async getAuthStatus(): Promise<AuthStatusResponse> {
    return request<AuthStatusResponse>('/auth/status');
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

  // Users (para join de nomes dos moradores)
  async getUsers(): Promise<User[]> {
    const data = await request<User[]>('/users');
    return Array.isArray(data) ? data : [];
  },

  // Stores (para join dos nomes dos estabelecimentos)
  async getStores(): Promise<Store[]> {
    const data = await request<Store[]>('/stores');
    return Array.isArray(data) ? data : [];
  },

  // Dashboard / Analytics
  async getSummary(): Promise<GlobalSummaryView> {
    return request<GlobalSummaryView>('/analytics/summary');
  },

  // Compras
  async getPurchases(limit = 50, offset = 0): Promise<Purchase[]> {
    const data = await request<Purchase[]>(`/purchases?limit=${limit}&offset=${offset}`);
    return Array.isArray(data) ? data : [];
  },

  async getPurchase(id: string): Promise<Purchase> {
    return request<Purchase>(`/purchases/${id}`);
  },

  // Leitura NFC-e via Chave de Acesso / URL da SEFAZ
  async processFiscalKey(fiscalKey: string): Promise<Purchase> {
    return request<Purchase>('/purchases/sefaz', {
      method: 'POST',
      body: JSON.stringify({ fiscal_key: fiscalKey }),
    });
  },

  // Upload de Recibo / Áudio (compatível com a New Architecture do React Native 0.88 / Expo SDK 58)
  async uploadReceipt(fileUri: string, mimeType = 'audio/m4a'): Promise<Purchase> {
    const baseUrl = await getBaseUrl();
    const token = await storage.getToken();
    const url = `${baseUrl}/purchases/upload`;

    const headers: Record<string, string> = {
      'Accept': 'application/json',
    };
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }

    console.log(`[Upload] Enviando arquivo ${fileUri} para ${url}`);

    // Na New Architecture do mobile, o FileSystem.uploadAsync faz streaming nativo sem quebrar o FormData
    if (Platform.OS !== 'web' && typeof FileSystem.uploadAsync === 'function') {
      const res = await FileSystem.uploadAsync(url, fileUri, {
        httpMethod: 'POST',
        uploadType: FileSystem.FileSystemUploadType.MULTIPART,
        fieldName: 'file',
        mimeType: mimeType,
        headers,
      });

      if (res.status >= 200 && res.status < 300) {
        return JSON.parse(res.body);
      }

      let errorMsg = `Erro ${res.status}`;
      try {
        const json = JSON.parse(res.body);
        errorMsg = json.error || errorMsg;
      } catch {}
      throw new Error(errorMsg);
    }

    // Fallback via Blob (Web ou runtime com Blob WHATWG)
    const fileResp = await fetch(fileUri);
    const blob = await fileResp.blob();
    const formData = new FormData();
    const filename = fileUri.split('/').pop() || 'recording.m4a';
    formData.append('file', blob, filename);

    return request<Purchase>('/purchases/upload', {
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

  // Rateio & Balanço Doméstico (SplitWise Pix)
  async getHouseholdBalance(): Promise<HouseholdBalanceView> {
    return request<HouseholdBalanceView>('/settlements/balance');
  },

  async getSettlementTransfers(limit = 20): Promise<SettlementTransfer[]> {
    const data = await request<SettlementTransfer[]>(`/settlements/transfers?limit=${limit}`);
    return Array.isArray(data) ? data : [];
  },
};
