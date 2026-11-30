# Pechincha Mobile 📱

Aplicativo nativo para **Android** e **iOS** desenvolvido com **React Native**, **Expo SDK 52**, **Expo Router** e **NativeWind (Tailwind CSS)**, totalmente integrado à API REST em Go do Pechincha.

---

## 🚀 Funcionalidades Mobile

1. **Scanner NFC-e de Alta Performance**: Leitor de QR Code de cupons fiscais integrado com a câmera nativa e Google ML Kit.
2. **Entrada de Compras por Voz (IA Gemini)**: Gravação de áudio compactado enviada diretamente para a IA multimodal no backend Go.
3. **Modo Supermercado Offline-First**: Lista de compras e conferência de itens com cache local, funcionando mesmo em áreas sem sinal 4G/5G dentro de atacarejos.
4. **Controle de Despensa Doméstica**: Ajuste rápido de quantidades de mantimentos e monitoramento de estoque mínimo.
5. **Divisão de Despesas & Acertos PIX**: Cálculo automático de quem deve para quem na casa e geração/cópia de código PIX (BRCode).

---

## 🛠️ Como Executar Localmente

### 1. Instalar as Dependências

No terminal, navegue até a pasta `mobile` e execute:

```bash
cd mobile
npm install
```

> **Dica**: No Windows com PowerShell restrito, use `cmd /c npm install` se necessário.

---

### 2. Configurar a Conexão com o Backend Go

Por padrão, o app detecta automaticamente:
* Emulador Android: `http://10.0.2.2:8080/api/v1`
* Simulador iOS: `http://localhost:8080/api/v1`

Se for rodar no **seu celular físico conectado na mesma rede Wi-Fi**, crie um arquivo `mobile/.env.local`:

```env
EXPO_PUBLIC_API_URL=http://SEU_IP_LOCAL:8080/api/v1
```
*(Substitua `SEU_IP_LOCAL` pelo IP do seu computador na rede local, por exemplo `192.168.1.15`).*

---

### 3. Iniciar o Servidor Expo

```bash
npx expo start
```

* **No Celular Físico**: Baixe o aplicativo **Expo Go** (disponível gratuitamente na [Google Play Store](https://play.google.com/store/apps/details?id=host.exp.exponent) e na [Apple App Store](https://apps.apple.com/app/expo-go/id982107779)). Abra a câmera do celular ou o app Expo Go e aponte para o QR Code gerado no terminal!
* **No Emulador Android**: Pressione `a` no terminal.
* **No Simulador iOS** (se estiver em Mac): Pressione `i` no terminal.

---

## 📦 Gerando Builds Oficiais para as Lojas (EAS Build)

Com o **EAS (Expo Application Services)**, você pode compilar tanto para **Android (APK / AAB)** quanto para **iOS (IPA para App Store)** diretamente na nuvem da Expo, sem precisar de um Mac físico na sua máquina:

1. Instale o CLI do EAS:
   ```bash
   npm install -g eas-cli
   ```
2. Faça login na sua conta Expo:
   ```bash
   eas login
   ```
3. Configure o projeto:
   ```bash
   eas build:configure
   ```
4. Gere o build:
   * **Android APK de teste**: `eas build -p android --profile preview`
   * **iOS (na nuvem)**: `eas build -p ios --profile preview`
   * **Produção (Google Play / App Store)**: `eas build --platform all`
