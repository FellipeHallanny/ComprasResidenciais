import QRCode from 'qrcode';

/**
 * Gera SVG de QR Code ISO/IEC 18004 (mesma biblioteca e padrão do frontend)
 * pronto para renderização via <SvgXml> do react-native-svg.
 */
export function generateQRCodeSVG(text: string, margin = 2): string {
  if (!text || text.trim() === '') return '';

  let svgOutput = '';
  try {
    QRCode.toString(
      text,
      {
        type: 'svg',
        margin,
        errorCorrectionLevel: 'M',
        color: {
          dark: '#000000',
          light: '#ffffff',
        },
      },
      (err, svg) => {
        if (!err && svg) {
          svgOutput = svg;
        }
      }
    );
  } catch {
    return '';
  }

  return svgOutput;
}
