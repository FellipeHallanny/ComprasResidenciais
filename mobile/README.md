# Pechincha Mobile 📱

Aplicativo nativo para **Android** e **iOS** desenvolvido com **React Native**, **Expo SDK 58**, **Expo Router** e **NativeWind (Tailwind CSS)**, alinhado às funcionalidades do frontend web e integrado à API REST em Go do Pechincha.

---

## 🚀 Funcionalidades Mobile

1. **Autenticação & Configuração Inicial**: Login global protegendo todas as abas, setup do administrador inicial (`/auth/setup-admin`), validação automática de sessão (`/auth/me`) e configuração da URL da API direto no app.
2. **Scanner NFC-e & Foto de Cupom (IA)**: Leitura de QR Code de cupons fiscais (com validação IBGE + módulo 11) e captura de foto do cupom via `expo-camera`, com tela dedicada de conferência e confirmação de rascunho (`DRAFT` → `CONFIRMED`).
3. **Compras por Voz (IA Gemini) & Cadastro Manual**: Gravação de áudio via `expo-audio` enviada para extração multimodal no backend, além de cadastro manual, detalhes da nota, alternância de rateio (`is_shared`) e exclusão administrativa.
4. **Comparador de Preços, Lojas & Moradores**: Busca semântica (`pgvector`), card de menor preço/economia e oscilação mensal, além de gestão de estabelecimentos (com consulta de CNPJ/CEP) e moradores.
5. **Lista de Compras Inteligente (Offline-First)**: Integrada ao catálogo real (`/analytics/catalog-prices`) e aos alertas da despensa, com cache local no `AsyncStorage` para uso sem sinal no supermercado, agrupamento por loja mais barata e compartilhamento.
6. **Despensa Inteligente**: Monitoramento ativo por produto, previsão de dias restantes, busca, filtros por status/categoria, recálculo sob demanda e envio direto para a lista de compras.
7. **Divisão de Despesas & Acertos Pix**: Balanço líquido da casa, configuração de chave Pix e peso de rateio, cópia direta para a área de transferência (`expo-clipboard`), QR Code Pix em SVG, registro de pagamentos e histórico de quitações.

---

## 🛠️ Como Executar Localmente

### 1. Instalar as Dependências

No terminal, navegue até a pasta `mobile` e execute:

```bash
cd mobile
npm install
```

> **Dica**: No Windows com PowerShell restrito, use `npm.cmd install` ou `cmd /c npm install`.

---

### 2. Configurar a Conexão com o Backend Go

A ordem de resolução da URL da API é:

1. **URL customizada no app** (toque no endereço do servidor na tela de login ou no topo da tela inicial).
2. Variável de ambiente `EXPO_PUBLIC_API_URL` (em `mobile/.env.local`):
   ```env
   EXPO_PUBLIC_API_URL=http://SEU_IP_LOCAL:8080/api/v1
   ```
3. Detecção automática em desenvolvimento: host do Expo (`hostUri`), `http://10.0.2.2:8080/api/v1` no emulador Android ou `http://localhost:8080/api/v1` no iOS/Web.

---

### 3. Iniciar o Servidor Expo

```bash
npx expo start
```

* **Celular físico**: abra o app **Expo Go** (Google Play / App Store) e escaneie o QR Code do terminal.
* **Emulador Android**: pressione `a`.
* **Simulador iOS (Mac)**: pressione `i`.

---

## 🧪 Verificações e Testes

Dentro da pasta `mobile/`:

```bash
npx tsc --noEmit
npm test
```

---

## 📦 Gerando Builds Oficiais para as Lojas (EAS Build)

Com o **EAS (Expo Application Services)** você compila **Android (APK / AAB)** e **iOS (IPA)** na nuvem:

```bash
npm install -g eas-cli
eas login
eas build:configure
eas build -p android --profile preview
eas build --platform all
```
