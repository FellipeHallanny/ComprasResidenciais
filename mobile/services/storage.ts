import AsyncStorage from '@react-native-async-storage/async-storage';

const TOKEN_KEY = '@pechincha_token';
const USER_KEY = '@pechincha_user';
const API_URL_KEY = '@pechincha_custom_api_url';
const SHOPPING_LIST_KEY = '@pechincha_offline_shopping_list';

export const storage = {
  async getToken(): Promise<string | null> {
    try {
      return await AsyncStorage.getItem(TOKEN_KEY);
    } catch {
      return null;
    }
  },

  async setToken(token: string): Promise<void> {
    await AsyncStorage.setItem(TOKEN_KEY, token);
  },

  async removeToken(): Promise<void> {
    await AsyncStorage.removeItem(TOKEN_KEY);
    await AsyncStorage.removeItem(USER_KEY);
  },

  async getCustomApiUrl(): Promise<string | null> {
    try {
      return await AsyncStorage.getItem(API_URL_KEY);
    } catch {
      return null;
    }
  },

  async setCustomApiUrl(url: string): Promise<void> {
    await AsyncStorage.setItem(API_URL_KEY, url);
  },

  async getOfflineShoppingList<T>(): Promise<T | null> {
    try {
      const data = await AsyncStorage.getItem(SHOPPING_LIST_KEY);
      return data ? JSON.parse(data) : null;
    } catch {
      return null;
    }
  },

  async setOfflineShoppingList<T>(data: T): Promise<void> {
    await AsyncStorage.setItem(SHOPPING_LIST_KEY, JSON.stringify(data));
  }
};
