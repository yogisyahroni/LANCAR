import { customerApiUrl } from './runtimeConfig';

/** Resolve a public API upload path for customer web rendering. */
export const resolveCustomerMediaUrl = (value: string | null | undefined): string => {
  const source = String(value || '').trim();
  if (!source) return '';
  if (/^https:\/\//i.test(source)) return source;
  const origin = customerApiUrl.replace(/\/api\/v1\/?$/, '').replace(/\/$/, '');
  return `${origin}/${source.replace(/^\//, '')}`;
};

const RESPONSIVE_WIDTHS = [320, 640, 960, 1280];

/**
 * srcSet for upload URLs. Only WebP uploads have server-generated width
 * variants (admin-service `/uploads/...?w=`); anything else returns undefined
 * so the <img> keeps its single src.
 */
export const uploadSrcSet = (value: string | null | undefined): string | undefined => {
  const source = String(value || '').trim();
  if (!/\.webp(\?|$)/i.test(source)) return undefined;
  const base = source.split('?')[0];
  return RESPONSIVE_WIDTHS.map((width) => `${base}?w=${width} ${width}w`).join(', ');
};
