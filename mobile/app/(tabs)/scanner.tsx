import { useState } from 'react';
import { View, Text, StyleSheet, TouchableOpacity, Alert, ActivityIndicator } from 'react-native';
import { CameraView, useCameraPermissions } from 'expo-camera';
import { Flashlight, RefreshCw, QrCode } from 'lucide-react-native';
import { api } from '../../services/api';
import { extractFiscalKey } from '../../services/nfce';

export default function ScannerScreen() {
  const [permission, requestPermission] = useCameraPermissions();
  const [scanned, setScanned] = useState(false);
  const [torch, setTorch] = useState(false);
  const [processing, setProcessing] = useState(false);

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
          Para escanear notas fiscais e cupons NFC-e instantaneamente, precisamos de acesso à câmera do seu aparelho.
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
    if (scanned || processing) return;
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
      // Envia a chave fiscal de 44 dígitos para o endpoint /purchases/sefaz do Go
      const purchase = await api.processFiscalKey(fiscalKey);
      Alert.alert(
        'Cupom Fiscal Importado!',
        `Compra de R$ ${(purchase.total_amount ?? 0).toFixed(2)} importada e auditada com sucesso no Pechincha.`,
        [{ text: 'OK', onPress: () => setScanned(false) }]
      );
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Falha ao processar QR Code';
      Alert.alert('Erro ao Processar', msg, [
        { text: 'Tentar Novamente', onPress: () => setScanned(false) },
      ]);
    } finally {
      setProcessing(false);
    }
  };

  return (
    <View className="flex-1 bg-black">
      <CameraView
        style={StyleSheet.absoluteFill}
        facing="back"
        enableTorch={torch}
        barcodeScannerSettings={{
          barcodeTypes: ['qr'],
        }}
        onBarcodeScanned={scanned ? undefined : handleBarcodeScanned}
      >
        <View className="flex-1 bg-black/50 justify-between items-center py-12 px-6">
          <View className="items-center">
            <Text className="text-white text-lg font-bold">Escanear Cupom NFC-e</Text>
            <Text className="text-slate-300 text-xs mt-1 text-center">
              Aponte a câmera para o QR Code impresso no cupom fiscal
            </Text>
          </View>

          <View className="w-64 h-64 border-2 border-emerald-400/80 rounded-3xl relative items-center justify-center bg-transparent">
            {processing && (
              <View className="bg-black/80 p-4 rounded-2xl items-center">
                <ActivityIndicator size="large" color="#10b981" />
                <Text className="text-white text-xs font-semibold mt-2">
                  Consultando SEFAZ...
                </Text>
              </View>
            )}
          </View>

          <View className="flex-row items-center justify-around w-full px-8">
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

            {scanned && !processing && (
              <TouchableOpacity
                onPress={() => setScanned(false)}
                className="bg-emerald-500 px-5 py-3 rounded-full flex-row items-center"
              >
                <RefreshCw size={18} color="#ffffff" className="mr-2" />
                <Text className="text-white font-semibold text-sm">Ler Outro Cupom</Text>
              </TouchableOpacity>
            )}
          </View>
        </View>
      </CameraView>
    </View>
  );
}
