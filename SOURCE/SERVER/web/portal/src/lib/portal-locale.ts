import portuguese from './portal-pt';

type Values = Record<string, string | number>;
const translations: Readonly<Record<string, string>> = portuguese;

export function portalLocale(pathname: string) {
  const isPortuguese = pathname === '/pt' || pathname.startsWith('/pt/');
  const lang = isPortuguese ? 'pt-BR' : 'en';
  const numberLocale = isPortuguese ? 'pt-BR' : 'en-US';
  const href = (path: string) => isPortuguese ? '/pt' + path : path;
  const alternatePath = isPortuguese ? pathname.slice(3) || '/' : '/pt' + pathname;
  function t(english: string, values: Values = {}): string {
    const message = isPortuguese && Object.hasOwn(translations, english) ? translations[english] : english;
    return message.replace(/\{(\w+)\}/g, (match, key: string) => Object.hasOwn(values, key) ? String(values[key]) : match);
  }
  return { lang, numberLocale, href, alternatePath, t };
}

export function activePortalLocale() {
  return portalLocale(typeof document !== 'undefined' && document.documentElement?.lang === 'pt-BR' ? '/pt/' : '/');
}
