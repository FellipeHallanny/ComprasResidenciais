import { useState, useEffect } from 'react';
import {
  Modal,
  View,
  Text,
  TextInput,
  TouchableOpacity,
  ActivityIndicator,
  Alert,
} from 'react-native';
import { Server, X } from 'lucide-react-native';
import * as Updates from 'expo-updates';
import { useAuth } from '../contexts/auth';

interface Props {
  visible: boolean;
  onClose: () => void;
}

// Mostra qual JS está rodando: o do APK (embutido) ou um update OTA, para conferir com o painel do EAS.
function updateLabel(): string {
  if (!Updates.isEnabled) return 'desenvolvimento (sem OTA)';
  const origin = Updates.isEmbeddedLaunch
    ? 'código do APK'
    : `update ${Updates.updateId?.slice(0, 8)} de ${Updates.createdAt?.toLocaleString('pt-BR') ?? '?'}`;
  return `canal ${Updates.channel ?? '?'} · runtime ${Updates.runtimeVersion ?? '?'} · ${origin}`;
}

export function ServerUrlModal({ visible, onClose }: Props) {
  const { apiUrl, saveApiUrl } = useAuth();
  const [urlInput, setUrlInput] = useState(apiUrl);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (visible) {
      setUrlInput(apiUrl);
    }
  }, [visible, apiUrl]);

  const handleSave = async () => {
    const trimmed = urlInput.trim().replace(/\/+$/, '');
    if (trimmed && !/^https?:\/\/.+/i.test(trimmed)) {
      Alert.alert(
        'URL inválida',
        'Informe um endereço começando com http:// ou https:// (ex: https://api.seudominio.com/api/v1).'
      );
      return;
    }

    setSaving(true);
    try {
      await saveApiUrl(trimmed);
      onClose();
    } finally {
      setSaving(false);
    }
  };

  const handleReset = async () => {
    setSaving(true);
    try {
      await saveApiUrl('');
      onClose();
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal visible={visible} transparent animationType="fade" onRequestClose={onClose}>
      <View className="flex-1 bg-black/70 items-center justify-center px-5">
        <View className="w-full max-w-md bg-dark-800 border border-dark-700 rounded-2xl p-5">
          <View className="flex-row items-center justify-between mb-3">
            <View className="flex-row items-center">
              <Server size={18} color="#10b981" />
              <Text className="text-white font-bold text-base ml-2">Servidor da API</Text>
            </View>
            <TouchableOpacity onPress={onClose} className="p-1" accessibilityLabel="Fechar">
              <X size={18} color="#94a3b8" />
            </TouchableOpacity>
          </View>

          <Text className="text-slate-400 text-xs mb-3">
            Informe a URL base do backend Go (incluindo /api/v1). Deixe vazio ou use &ldquo;Padrão&rdquo; para detecção automática.
          </Text>

          <TextInput
            value={urlInput}
            onChangeText={setUrlInput}
            placeholder="https://seu-servidor/api/v1"
            placeholderTextColor="#64748b"
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="url"
            className="bg-dark-900 border border-dark-700 text-white rounded-xl px-3.5 py-3 text-xs font-mono mb-4"
          />

          <View className="flex-row items-center justify-between gap-2">
            <TouchableOpacity
              onPress={handleReset}
              disabled={saving}
              className="px-3.5 py-2.5 rounded-xl bg-dark-900 border border-dark-700"
            >
              <Text className="text-slate-300 text-xs font-semibold">Usar padrão</Text>
            </TouchableOpacity>

            <View className="flex-row items-center gap-2">
              <TouchableOpacity
                onPress={onClose}
                disabled={saving}
                className="px-3.5 py-2.5 rounded-xl"
              >
                <Text className="text-slate-400 text-xs font-semibold">Cancelar</Text>
              </TouchableOpacity>

              <TouchableOpacity
                onPress={handleSave}
                disabled={saving}
                className="px-4 py-2.5 rounded-xl bg-emerald-500 flex-row items-center justify-center min-w-[84px]"
              >
                {saving ? (
                  <ActivityIndicator size="small" color="#ffffff" />
                ) : (
                  <Text className="text-white text-xs font-bold">Salvar</Text>
                )}
              </TouchableOpacity>
            </View>
          </View>

          <Text selectable className="text-slate-500 text-[10px] font-mono mt-4 text-center">
            {updateLabel()}
          </Text>
        </View>
      </View>
    </Modal>
  );
}
