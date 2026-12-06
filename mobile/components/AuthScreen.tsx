import { useState } from 'react';
import {
  View,
  Text,
  TextInput,
  TouchableOpacity,
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  ScrollView,
} from 'react-native';
import { Lock, ShieldCheck, Server, RefreshCw, AlertCircle } from 'lucide-react-native';
import { useAuth } from '../contexts/auth';
import { ServerUrlModal } from './ServerUrlModal';

export function AuthScreen() {
  const { hasAdmin, apiUrl, initError, refreshAuth, login, setupInitialAdmin } = useAuth();
  const isSetupMode = !hasAdmin;

  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [serverModalOpen, setServerModalOpen] = useState(false);

  const handleSubmit = async () => {
    setErrorMsg(null);

    if (isSetupMode) {
      if (!name.trim()) {
        setErrorMsg('Informe o nome completo do administrador.');
        return;
      }
      if (!email.trim()) {
        setErrorMsg('Informe um e-mail válido.');
        return;
      }
      if (password.length < 6) {
        setErrorMsg('A senha deve conter pelo menos 6 caracteres.');
        return;
      }
      if (password !== confirmPassword) {
        setErrorMsg('A confirmação de senha não confere.');
        return;
      }
    } else if (!email.trim() || !password) {
      setErrorMsg('Informe seu e-mail e senha para continuar.');
      return;
    }

    setSubmitting(true);
    try {
      if (isSetupMode) {
        await setupInitialAdmin(name.trim(), email.trim(), password);
      } else {
        await login(email.trim(), password);
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : 'Falha ao autenticar no sistema.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <KeyboardAvoidingView
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      className="flex-1 bg-dark-900"
    >
      <ScrollView
        contentContainerStyle={{ flexGrow: 1, justifyContent: 'center', padding: 20 }}
        keyboardShouldPersistTaps="handled"
      >
        <View className="w-full max-w-md self-center bg-dark-800 border border-dark-700 rounded-2xl p-6">
          {/* Cabeçalho */}
          <View className="items-center mb-5">
            <View className="bg-emerald-500/15 border border-emerald-500/30 p-3.5 rounded-2xl mb-3">
              {isSetupMode ? (
                <ShieldCheck size={26} color="#10b981" />
              ) : (
                <Lock size={26} color="#10b981" />
              )}
            </View>
            <Text className="text-white text-2xl font-bold">Pechincha</Text>
            <Text className="text-slate-400 text-xs text-center mt-1">
              {isSetupMode
                ? 'Configuração inicial do administrador'
                : 'Compras inteligentes e economia doméstica'}
            </Text>
          </View>

          {/* Servidor configurado (clicável para editar) */}
          <TouchableOpacity
            onPress={() => setServerModalOpen(true)}
            className="flex-row items-center justify-between bg-dark-900 border border-dark-700 rounded-xl px-3 py-2.5 mb-4"
          >
            <View className="flex-row items-center flex-1 mr-2">
              <Server size={14} color="#10b981" />
              <Text className="text-slate-300 text-xs ml-2 font-mono" numberOfLines={1}>
                {apiUrl || 'Servidor não configurado'}
              </Text>
            </View>
            <Text className="text-emerald-400 text-xs font-semibold">Alterar</Text>
          </TouchableOpacity>

          {/* Erro de conectividade inicial */}
          {initError && (
            <View className="bg-rose-500/10 border border-rose-500/30 rounded-xl p-3.5 mb-4">
              <View className="flex-row items-start mb-2">
                <AlertCircle size={15} color="#fb7185" />
                <Text className="text-rose-300 text-xs ml-2 flex-1">{initError}</Text>
              </View>
              <TouchableOpacity
                onPress={refreshAuth}
                className="flex-row items-center self-start bg-rose-500/20 px-3 py-1.5 rounded-lg"
              >
                <RefreshCw size={12} color="#fda4af" />
                <Text className="text-rose-200 text-xs font-semibold ml-1.5">Tentar novamente</Text>
              </TouchableOpacity>
            </View>
          )}

          {/* Erro de formulário */}
          {errorMsg && (
            <View className="bg-rose-500/10 border border-rose-500/30 rounded-xl p-3 mb-4 flex-row items-center">
              <AlertCircle size={15} color="#fb7185" />
              <Text className="text-rose-300 text-xs ml-2 flex-1">{errorMsg}</Text>
            </View>
          )}

          {isSetupMode && (
            <View className="bg-dark-900 border border-dark-700 rounded-xl p-3 mb-4">
              <Text className="text-slate-300 text-xs">
                Nenhum morador cadastrado ainda. Configure o administrador principal da residência.
              </Text>
            </View>
          )}

          {isSetupMode && (
            <TextInput
              value={name}
              onChangeText={setName}
              placeholder="Nome completo"
              placeholderTextColor="#64748b"
              autoCapitalize="words"
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-3"
            />
          )}

          <TextInput
            value={email}
            onChangeText={setEmail}
            placeholder={isSetupMode ? 'E-mail do administrador' : 'E-mail de morador'}
            placeholderTextColor="#64748b"
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="email-address"
            className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-3"
          />

          <TextInput
            value={password}
            onChangeText={setPassword}
            placeholder={isSetupMode ? 'Senha (mínimo 6 caracteres)' : 'Senha de acesso'}
            placeholderTextColor="#64748b"
            secureTextEntry
            onSubmitEditing={!isSetupMode ? handleSubmit : undefined}
            className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-3"
          />

          {isSetupMode && (
            <TextInput
              value={confirmPassword}
              onChangeText={setConfirmPassword}
              placeholder="Confirmar senha"
              placeholderTextColor="#64748b"
              secureTextEntry
              onSubmitEditing={handleSubmit}
              className="bg-dark-900 border border-dark-700 text-white rounded-xl px-4 py-3 text-sm mb-3"
            />
          )}

          <TouchableOpacity
            onPress={handleSubmit}
            disabled={submitting}
            className="bg-emerald-500 py-3.5 rounded-xl items-center justify-center mt-1"
          >
            {submitting ? (
              <ActivityIndicator size="small" color="#ffffff" />
            ) : (
              <Text className="text-white font-bold text-sm">
                {isSetupMode ? 'Criar Administrador e Iniciar' : 'Entrar na Residência'}
              </Text>
            )}
          </TouchableOpacity>

          {!isSetupMode && (
            <Text className="text-slate-500 text-[11px] text-center mt-4">
              Novo morador? Solicite seu acesso ao administrador da casa.
            </Text>
          )}
        </View>
      </ScrollView>

      <ServerUrlModal visible={serverModalOpen} onClose={() => setServerModalOpen(false)} />
    </KeyboardAvoidingView>
  );
}
