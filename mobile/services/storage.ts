import AsyncStorage from '@react-native-async-storage/async-storage';
import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

const TOKEN_KEY = 'pechincha_token'; // SecureStore não aceita "@" na chave
const LEGACY_TOKEN_KEY = '@pechincha_token';
const API_URL_KEY = '@pechincha_custom_api_url';
const SHOPPING_LIST_KEY = '@pechincha_offline_shopping_list';
const CATALOG_CACHE_KEY = '@pechincha_offline_catalog';

// Token no Keychain/Keystore; na web não há SecureStore, então fica no AsyncStorage (localStorage)
const isWeb = Platform.OS === 'web';

export const storage = {
  async getToken(): Promise<string | null> {
    try {
      if (isWeb) return await AsyncStorage.getItem(TOKEN_KEY);
      const token = await SecureStore.getItemAsync(TOKEN_KEY);
      if (token) return token;
      // Migra o token de versões antigas, que ficava em texto puro no AsyncStorage
      const legacy = await AsyncStorage.getItem(LEGACY_TOKEN_KEY);
      if (legacy) {
        await SecureStore.setItemAsync(TOKEN_KEY, legacy);
        await AsyncStorage.removeItem(LEGACY_TOKEN_KEY);
      }
      return legacy;
    } catch {
      return null;
    }
  },

  async setToken(token: string): Promise<void> {
    if (isWeb) await AsyncStorage.setItem(TOKEN_KEY, token);
    else await SecureStore.setItemAsync(TOKEN_KEY, token);
  },

  async removeToken(): Promise<void> {
    if (isWeb) await AsyncStorage.removeItem(TOKEN_KEY);
    else await SecureStore.deleteItemAsync(TOKEN_KEY);
    await AsyncStorage.removeItem(LEGACY_TOKEN_KEY);
  },

  async getCustomApiUrl(): Promise<string | null> {
    try {
      return await AsyncStorage.getItem(API_URL_KEY);
    } catch {
      return null;
    }
  },

  async setCustomApiUrl(url: string): Promise<void> {
    const clean = url.trim().replace(/\/+$/, '');
    if (!clean) {
      await AsyncStorage.removeItem(API_URL_KEY);
      return;
    }
    await AsyncStorage.setItem(API_URL_KEY, clean);
  },

  async clearCustomApiUrl(): Promise<void> {
    await AsyncStorage.removeItem(API_URL_KEY);
  },

  async getOfflineShoppingList<T>(): Promise<T | null> {
    try {
      const data = await AsyncStorage.getItem(SHOPPING_LIST_KEY);
      return data !== null ? (JSON.parse(data) as T) : null;
    } catch {
      return null;
    }
  },

  async setOfflineShoppingList<T>(data: T): Promise<void> {
    await AsyncStorage.setItem(SHOPPING_LIST_KEY, JSON.stringify(data));
  },

  async getOfflineCatalog<T>(): Promise<T | null> {
    try {
      const data = await AsyncStorage.getItem(CATALOG_CACHE_KEY);
      return data !== null ? (JSON.parse(data) as T) : null;
    } catch {
      return null;
    }
  },

  async setOfflineCatalog<T>(data: T): Promise<void> {
    await AsyncStorage.setItem(CATALOG_CACHE_KEY, JSON.stringify(data));
  },
};
