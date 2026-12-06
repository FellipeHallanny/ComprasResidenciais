import { Stack } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native';
import { AuthProvider, useAuth } from '../contexts/auth';
import { AuthScreen } from '../components/AuthScreen';
import '../global.css';

// Configura o modo escuro por classe para compatibilidade com NativeWind / react-native-css-interop
if (typeof (StyleSheet as any).setFlag === 'function') {
  (StyleSheet as any).setFlag('darkMode', 'class');
}

function AuthenticatedNavigator() {
  const { isLoading, isAuthenticated } = useAuth();

  if (isLoading) {
    return (
      <View className="flex-1 bg-dark-900 items-center justify-center">
        <ActivityIndicator size="large" color="#10b981" />
        <Text className="text-slate-400 text-xs mt-3">Carregando Pechincha…</Text>
      </View>
    );
  }

  if (!isAuthenticated) {
    return <AuthScreen />;
  }

  return (
    <Stack
      screenOptions={{
        headerStyle: {
          backgroundColor: '#090d16',
        },
        headerTintColor: '#fff',
        headerTitleStyle: {
          fontWeight: 'bold',
        },
        contentStyle: {
          backgroundColor: '#090d16',
        },
      }}
    >
      <Stack.Screen name="(tabs)" options={{ headerShown: false }} />
      <Stack.Screen
        name="modal/voice"
        options={{
          presentation: 'modal',
          title: 'Gravar Cupom por Voz',
          headerTintColor: '#10b981',
        }}
      />
      <Stack.Screen
        name="modal/confirm-purchase"
        options={{
          presentation: 'modal',
          title: 'Revisar e Confirmar Compra',
          headerTintColor: '#10b981',
        }}
      />
      <Stack.Screen
        name="modal/purchase-detail"
        options={{
          presentation: 'modal',
          title: 'Detalhes da Compra',
          headerTintColor: '#10b981',
        }}
      />
      <Stack.Screen
        name="modal/new-purchase"
        options={{
          presentation: 'modal',
          title: 'Nova Compra Manual',
          headerTintColor: '#10b981',
        }}
      />
      <Stack.Screen
        name="modal/price-search"
        options={{
          presentation: 'modal',
          title: 'Comparador de Preços',
          headerTintColor: '#10b981',
        }}
      />
      <Stack.Screen
        name="modal/manage-household"
        options={{
          presentation: 'modal',
          title: 'Lojas & Moradores',
          headerTintColor: '#10b981',
        }}
      />
    </Stack>
  );
}

export default function RootLayout() {
  return (
    <SafeAreaProvider>
      <StatusBar style="light" />
      <AuthProvider>
        <AuthenticatedNavigator />
      </AuthProvider>
    </SafeAreaProvider>
  );
}
