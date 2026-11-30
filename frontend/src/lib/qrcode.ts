import QRCode from 'qrcode';

export interface QRCodeSVGOptions {
  size?: number;
  margin?: number;
  color?: string;
  backgroundColor?: string;
  errorCorrectionLevel?: 'L' | 'M' | 'Q' | 'H';
}

/**
 * Gera SVG de QR Code 100% aderente ao padrão ISO/IEC 18004 utilizando a biblioteca qrcode.
 * Garante compatibilidade universal com leitores de bancos (Pix BR Code Bacen).
 */
export function generateQRCodeSVG(text: string, options: QRCodeSVGOptions = {}): string {
  if (!text || text.trim() === '') {
    return '';
  }

  const {
    size = 280,
    margin = 4, // 4 módulos de margem (quiet zone) é o mínimo obrigatório na norma ISO/IEC 18004
    color = '#000000',
    backgroundColor = '#ffffff',
    errorCorrectionLevel = 'M',
  } = options;

  let svgOutput = '';

  try {
    QRCode.toString(
      text,
      {
        type: 'svg',
        width: size,
        margin: margin,
        errorCorrectionLevel: errorCorrectionLevel,
        color: {
          dark: color,
          light: backgroundColor,
        },
      },
      (err, svg) => {
        if (!err && svg) {
          svgOutput = svg;
        } else if (err) {
          console.error('Erro ao gerar SVG do QR Code:', err);
        }
      }
    );
  } catch (err) {
    console.error('Exceção ao gerar QR Code:', err);
  }

  return svgOutput;
}
