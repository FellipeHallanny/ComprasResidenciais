import QRCode from 'qrcode';

export interface QRCodeSVGOptions {
  size?: number;
  margin?: number;
  color?: string;
  backgroundColor?: string;
  errorCorrectionLevel?: 'L' | 'M' | 'Q' | 'H';
  /** Texto alternativo acessível (WCAG 1.1.1) para QR Codes informativos */
  alt?: string;
  /** Marca o SVG como decorativo quando o container já possui rótulo acessível */
  decorative?: boolean;
}

function escapeXml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&apos;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

function applySvgAccessibility(svg: string, options: { alt?: string; decorative?: boolean }): string {
  if (!svg) return svg;

  if (options.decorative) {
    return svg.replace('<svg ', '<svg aria-hidden="true" focusable="false" ');
  }

  const altText = options.alt?.trim();
  if (!altText) {
    return svg;
  }

  const escapedAlt = escapeXml(altText);
  return svg
    .replace('<svg ', `<svg role="img" aria-label="${escapedAlt}" focusable="false" `)
    .replace(/(<svg\b[^>]*>)/, `$1<title>${escapedAlt}</title>`);
}

/**
 * Gera SVG de QR Code 100% aderente ao padrão ISO/IEC 18004 utilizando a biblioteca qrcode.
 * Garante compatibilidade universal com leitores de bancos (Pix BR Code Bacen) e acessibilidade WCAG.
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
    alt,
    decorative = false,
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
          svgOutput = applySvgAccessibility(svg, { alt, decorative });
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
