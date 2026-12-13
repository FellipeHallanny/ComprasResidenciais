import { useEffect, useState } from 'react';
import { TextInput, TextInputProps } from 'react-native';

type Props = Omit<TextInputProps, 'value' | 'keyboardType'> & { value: number };

const toNumber = (t: string) => Number(t.replace(',', '.')) || 0;

// Guarda o texto digitado: derivar o texto de String(número) apaga "12," / "1.0" antes dos centavos.
export function DecimalInput({ value, onChangeText, ...rest }: Props) {
  const [text, setText] = useState(value ? String(value) : '');

  // Só ressincroniza quando o valor muda por fora (ex.: autopreenchimento), não por digitação.
  useEffect(() => {
    setText((prev) => (toNumber(prev) === value ? prev : value ? String(value) : ''));
  }, [value]);

  return (
    <TextInput
      {...rest}
      value={text}
      keyboardType="decimal-pad"
      onChangeText={(t) => {
        setText(t);
        onChangeText?.(t);
      }}
    />
  );
}
