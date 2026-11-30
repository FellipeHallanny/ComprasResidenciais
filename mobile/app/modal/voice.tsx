import { useState } from 'react';
import { View, Text, TouchableOpacity, ActivityIndicator, Alert } from 'react-native';
import { useRouter } from 'expo-router';
import {
  useAudioRecorder,
  RecordingPresets,
  requestRecordingPermissionsAsync,
  getRecordingPermissionsAsync,
  setAudioModeAsync,
} from 'expo-audio';
import { Mic, Square, Sparkles } from 'lucide-react-native';
import { api } from '../../services/api';

export default function VoiceModal() {
  const router = useRouter();
  const [isRecording, setIsRecording] = useState(false);
  const [processing, setProcessing] = useState(false);

  // Hook canônico e gerenciado pelo Expo SDK 58
  const recorder = useAudioRecorder(RecordingPresets.HIGH_QUALITY, (status) => {
    if (status.isFinished) {
      setIsRecording(false);
    }
  });

  const handleStartRecording = async () => {
    try {
      // 1. Validação ou solicitação de permissão de microfone
      const currentPerm = await getRecordingPermissionsAsync();
      if (!currentPerm.granted) {
        const req = await requestRecordingPermissionsAsync();
        if (!req.granted) {
          Alert.alert('Permissão Necessária', 'Permita o acesso ao microfone nas configurações para usar o comando de voz.');
          return;
        }
      }

      // 2. Configura modo de áudio para gravação
      await setAudioModeAsync({
        allowsRecording: true,
        playsInSilentMode: true,
      });

      // 3. Prepara e inicia a gravação de áudio
      await recorder.prepareToRecordAsync();
      recorder.record();
      setIsRecording(true);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao iniciar microfone';
      console.error('[Audio Error]', msg);
      Alert.alert('Erro ao Gravar', msg);
    }
  };

  const handleStopRecordingAndSend = async () => {
    setProcessing(true);
    try {
      await recorder.stop();
      setIsRecording(false);

      const uri = recorder.uri;
      if (!uri) {
        throw new Error('O arquivo de áudio gravado não foi encontrado no dispositivo.');
      }

      // Envia o áudio gravado para o backend Go (que aciona o Gemini 3.8 Flash via /purchases/upload)
      const purchase = await api.uploadReceipt(uri, 'audio/m4a');

      Alert.alert(
        'Áudio Processado pela IA!',
        `Compra de R$ ${(purchase.total_amount ?? 0).toFixed(2)} cadastrada com sucesso pelo Gemini.`,
        [{ text: 'OK', onPress: () => router.back() }]
      );
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao enviar áudio';
      console.error('[Voice Upload Error]', msg);
      Alert.alert('Falha no Envio', msg);
    } finally {
      setProcessing(false);
    }
  };

  return (
    <View className="flex-1 bg-dark-900 items-center justify-center p-6">
      <View className="items-center mb-10">
        <View className="bg-emerald-500/10 p-3 rounded-full mb-3 flex-row items-center border border-emerald-500/20">
          <Sparkles size={18} color="#10b981" />
          <Text className="text-emerald-400 text-xs font-semibold ml-1.5">
            Google Gemini 3.8 Flash Multimodal
          </Text>
        </View>
        <Text className="text-white text-2xl font-bold text-center">
          Diga o que você comprou
        </Text>
        <Text className="text-slate-400 text-xs text-center mt-2 px-6 leading-relaxed">
          Exemplo: "Comprei dois pacotes de arroz tipo 1 por trinta reais e um leite integral por cinco reais no Carrefour"
        </Text>
      </View>

      {/* Botão de Gravação */}
      <View className="items-center justify-center mb-8">
        {processing ? (
          <View className="w-28 h-28 rounded-full bg-dark-800 border-2 border-emerald-500/50 items-center justify-center">
            <ActivityIndicator size="large" color="#10b981" />
            <Text className="text-emerald-400 text-[11px] font-semibold mt-2">
              Gemini Analisando...
            </Text>
          </View>
        ) : isRecording ? (
          <TouchableOpacity
            onPress={handleStopRecordingAndSend}
            className="w-28 h-28 rounded-full bg-rose-600 items-center justify-center shadow-lg shadow-rose-500/50"
          >
            <Square size={36} color="#ffffff" fill="#ffffff" />
          </TouchableOpacity>
        ) : (
          <TouchableOpacity
            onPress={handleStartRecording}
            className="w-28 h-28 rounded-full bg-emerald-500 items-center justify-center shadow-lg shadow-emerald-500/40"
          >
            <Mic size={42} color="#ffffff" />
          </TouchableOpacity>
        )}
      </View>

      <Text className="text-slate-300 text-sm font-medium text-center">
        {processing
          ? 'Extraindo produtos, quantidades e valores...'
          : isRecording
          ? 'Gravando... Toque no botão quadrado para finalizar'
          : 'Toque no microfone para começar a falar'}
      </Text>
    </View>
  );
}
