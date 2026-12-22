import portuguese from './editorial-pt.json';

const translations: Readonly<Record<string, string>> = portuguese;

export function editorial(lang: string, text: string): string {
  return lang === 'pt-BR' && Object.hasOwn(translations, text) ? translations[text] : text;
}
