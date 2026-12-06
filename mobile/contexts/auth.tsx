import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react';
import { api, getBaseUrl, setUnauthorizedHandler } from '../services/api';
import { storage } from '../services/storage';
import type { User } from '../types';

interface AuthContextValue {
  user: User | null;
  token: string | null;
  hasAdmin: boolean;
  isLoading: boolean;
  isAuthenticated: boolean;
  isAdmin: boolean;
  apiUrl: string;
  initError: string | null;
  refreshAuth: () => Promise<void>;
  login: (email: string, password: string) => Promise<User>;
  setupInitialAdmin: (name: string, email: string, password: string) => Promise<User>;
  logout: () => Promise<void>;
  saveApiUrl: (url: string) => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [hasAdmin, setHasAdmin] = useState(true);
  const [isLoading, setIsLoading] = useState(true);
  const [apiUrl, setApiUrl] = useState('');
  const [initError, setInitError] = useState<string | null>(null);

  const clearSession = useCallback(() => {
    setToken(null);
    setUser(null);
  }, []);

  const refreshAuth = useCallback(async () => {
    setIsLoading(true);
    setInitError(null);

    try {
      const resolvedUrl = await getBaseUrl();
      setApiUrl(resolvedUrl);

      if (!resolvedUrl) {
        setInitError('Configure a URL do servidor Pechincha para continuar.');
        clearSession();
        return;
      }

      // 1. Verifica se o sistema já possui administrador cadastrado (igual ao frontend)
      const status = await api.getAuthStatus();
      setHasAdmin(status.has_admin);

      // 2. Se há token salvo, valida e carrega o perfil em /auth/me
      const storedToken = await storage.getToken();
      if (!storedToken) {
        clearSession();
        return;
      }

      try {
        const me = await api.getMe();
        setToken(storedToken);
        setUser(me);
      } catch {
        // Token expirado/inválido: 401 já limpou storage via handleUnauthorized
        clearSession();
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Não foi possível conectar ao servidor.';
      setInitError(msg);
      clearSession();
    } finally {
      setIsLoading(false);
    }
  }, [clearSession]);

  useEffect(() => {
    setUnauthorizedHandler(clearSession);
    refreshAuth();
    return () => setUnauthorizedHandler(null);
  }, [clearSession, refreshAuth]);

  const login = useCallback(async (email: string, password: string): Promise<User> => {
    const resp = await api.login(email, password);
    setToken(resp.token);
    setUser(resp.user);
    setHasAdmin(true);
    setInitError(null);
    return resp.user;
  }, []);

  const setupInitialAdmin = useCallback(
    async (name: string, email: string, password: string): Promise<User> => {
      const resp = await api.setupInitialAdmin(name, email, password);
      setToken(resp.token);
      setUser(resp.user);
      setHasAdmin(true);
      setInitError(null);
      return resp.user;
    },
    []
  );

  const logout = useCallback(async () => {
    await api.logout();
    clearSession();
  }, [clearSession]);

  const saveApiUrl = useCallback(
    async (url: string) => {
      const clean = url.trim().replace(/\/+$/, '');
      if (clean) {
        await storage.setCustomApiUrl(clean);
      } else {
        await storage.clearCustomApiUrl();
      }
      await refreshAuth();
    },
    [refreshAuth]
  );

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        hasAdmin,
        isLoading,
        isAuthenticated: Boolean(token && user),
        isAdmin: user?.role === 'ADMIN',
        apiUrl,
        initError,
        refreshAuth,
        login,
        setupInitialAdmin,
        logout,
        saveApiUrl,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth deve ser usado dentro de AuthProvider');
  }
  return ctx;
}
