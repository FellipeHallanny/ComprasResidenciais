import { useState, useCallback, useRef } from 'react';
import { View, Text, StyleSheet, TouchableOpacity, Alert, ActivityIndicator } from 'react-native';
import { useRouter, useFocusEffect } from 'expo-router';
import { CameraView, useCameraPermissions } from 'expo-camera';
import { Flashlight, RefreshCw, QrCode, Camera } from 'lucide-react-native';
import { api, isPurchaseResponse } from '../../services/api';
import { extractFiscalKey } from '../../services/nfce';

type CaptureMode = 'qr' | 'photo';

export default function ScannerScreen() {
  const router = useRouter();
  const cameraRef = useRef<CameraView>(null);
  const [permission, requestPermission] = useCameraPermissions();
  const [mode, setMode] = useState<CaptureMode>('photo');
  const [scanned, setScanned] = useState(false);
  const [torch, setTorch] = useState(false);
  const [processing, setProcessing] = useState(false);

  useFocusEffect(
    useCallback(() => {
      setScanned(false);
    }, [])
  );

  if (!permission) {
    return <View className="flex-1 bg-dark-900" />;
  }

  if (!permission.granted) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center p-6 text-center">
        <QrCode size={56} color="#10b981" className="mb-4" />
        <Text className="text-white text-xl font-bold mb-2 text-center">
          Permissão de Câmera Necessária
        </Text>
        <Text className="text-slate-400 text-sm text-center mb-6">
          Para escanear cupons NFC-e ou fotografar notas fiscais, precisamos de acesso à câmera do aparelho.
        </Text>
        <TouchableOpacity
          onPress={requestPermission}
          className="bg-emerald-500 px-6 py-3 rounded-xl"
        >
          <Text className="text-white font-semibold">Conceder Acesso</Text>
        </TouchableOpacity>
      </View>
    );
  }

  const handleBarcodeScanned = async ({ data }: { data: string }) => {
    if (mode !== 'qr' || scanned || processing) return;
    setScanned(true);

    const fiscalKey = extractFiscalKey(data);
    if (!fiscalKey) {
      Alert.alert(
        'QR Code Inválido',
        'Não foi possível identificar uma chave de acesso NFC-e válida de 44 dígitos neste QR Code.',
        [{ text: 'Tentar Novamente', onPress: () => setScanned(false) }]
      );
      return;
    }

    setProcessing(true);
    try {
      const draft = await api.processFiscalKey(fiscalKey);
      router.push({ pathname: '/modal/confirm-purchase', params: { id: draft.id } });
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao processar QR Code';
      Alert.alert('Erro ao Processar', msg, [
        { text: 'Tentar Novamente', onPress: () => setScanned(false) },
      ]);
    } finally {
      setProcessing(false);
    }
  };

  const handleCaptureReceiptPhoto = async () => {
    if (processing || !cameraRef.current) return;
    setProcessing(true);
    try {
      const photo = await cameraRef.current.takePictureAsync({ quality: 0.7 });
      if (!photo?.uri) {
        throw new Error('Não foi possível capturar a foto do cupom.');
      }

      const result = await api.uploadReceipt(photo.uri, 'image/jpeg');
      if (!isPurchaseResponse(result)) {
        Alert.alert(
          'Cupom não reconhecido',
          result?.message || 'Não foi possível extrair itens da foto. Tente em um local mais iluminado.'
        );
        return;
      }

      router.push({ pathname: '/modal/confirm-purchase', params: { id: result.id } });
    } catch (err: unknown) {
      Alert.alert(
        'Erro ao Processar Foto',
        err instanceof Error ? err.message : 'Falha ao enviar a imagem do cupom.'
      );
    } finally {
      setProcessing(false);
    }
  };

  return (
    <View className="flex-1 bg-black">
      <CameraView
        ref={cameraRef}
        style={StyleSheet.absoluteFill}
        facing="back"
        enableTorch={torch}
        barcodeScannerSettings={{
          barcodeTypes: ['qr'],
        }}
        onBarcodeScanned={mode === 'qr' && !scanned ? handleBarcodeScanned : undefined}
      >
        <View className="flex-1 bg-black/45 justify-between items-center py-8 px-6">
          {/* Seletor QR vs Foto */}
          <View className="items-center w-full">
            <View className="flex-row bg-dark-900/90 border border-dark-700 rounded-xl p-1 mb-3">
              <TouchableOpacity
                onPress={() => {
                  setMode('qr');
                  setScanned(false);
                }}
                className={`px-4 py-2 rounded-lg flex-row items-center ${
                  mode === 'qr' ? 'bg-emerald-500' : ''
                }`}
              >
                <QrCode size={14} color={mode === 'qr' ? '#ffffff' : '#94a3b8'} />
                <Text className={`text-xs font-bold ml-1.5 ${mode === 'qr' ? 'text-white' : 'text-slate-300'}`}>
                  QR NFC-e
                </Text>
              </TouchableOpacity>

              <TouchableOpacity
                onPress={() => setMode('photo')}
                className={`px-4 py-2 rounded-lg flex-row items-center ${
                  mode === 'photo' ? 'bg-emerald-500' : ''
                }`}
              >
                <Camera size={14} color={mode === 'photo' ? '#ffffff' : '#94a3b8'} />
                <Text className={`text-xs font-bold ml-1.5 ${mode === 'photo' ? 'text-white' : 'text-slate-300'}`}>
                  Foto Cupom (IA)
                </Text>
              </TouchableOpacity>
            </View>

            <Text className="text-slate-200 text-xs text-center">
              {mode === 'qr'
                ? 'Aponte a câmera para o QR Code do cupom fiscal'
                : 'Enquadre a nota fiscal completa e toque no botão para extrair com IA'}
            </Text>
          </View>

          <View
            className={`border-2 border-emerald-400/80 rounded-3xl items-center justify-center bg-transparent ${
              mode === 'qr' ? 'w-64 h-64' : 'w-72 h-96'
            }`}
          >
            {processing && (
              <View className="bg-black/80 p-4 rounded-2xl items-center">
                <ActivityIndicator size="large" color="#10b981" />
                <Text className="text-white text-xs font-semibold mt-2">
                  {mode === 'qr' ? 'Consultando SEFAZ...' : 'IA Gemini lendo cupom...'}
                </Text>
              </View>
            )}
          </View>

          <View className="flex-row items-center justify-around w-full px-6">
            <TouchableOpacity
              onPress={() => setTorch(!torch)}
              accessibilityRole="button"
              accessibilityLabel={torch ? 'Desligar lanterna da câmera' : 'Ligar lanterna da câmera'}
              accessibilityState={{ selected: torch }}
              className={`w-14 h-14 rounded-full items-center justify-center ${
                torch ? 'bg-emerald-500' : 'bg-dark-800/80 border border-dark-700'
              }`}
            >
              <Flashlight size={24} color="#ffffff" />
            </TouchableOpacity>

            {mode === 'photo' ? (
              <TouchableOpacity
                onPress={handleCaptureReceiptPhoto}
                disabled={processing}
                accessibilityRole="button"
                accessibilityLabel="Fotografar cupom fiscal"
                className="w-16 h-16 rounded-full bg-emerald-500 border-4 border-white items-center justify-center"
              >
                <Camera size={26} color="#ffffff" />
              </TouchableOpacity>
            ) : (
              scanned &&
              !processing && (
                <TouchableOpacity
                  onPress={() => setScanned(false)}
                  className="bg-emerald-500 px-5 py-3 rounded-full flex-row items-center"
                >
                  <RefreshCw size={18} color="#ffffff" className="mr-2" />
                  <Text className="text-white font-semibold text-sm">Ler Outro Cupom</Text>
                </TouchableOpacity>
              )
            )}
          </View>
        </View>
      </CameraView>
    </View>
  );
}
