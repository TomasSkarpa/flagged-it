import { t } from '$lib/translations';

/** UN codes of the subregions in our data; the browser knows their local names. */
const SUBREGION_CODES: Record<string, string> = {
	'Australia and New Zealand': '053',
	Caribbean: '029',
	'Central America': '013',
	'Central Asia': '143',
	'Eastern Africa': '014',
	'Eastern Asia': '030',
	'Eastern Europe': '151',
	Melanesia: '054',
	Micronesia: '057',
	'Middle Africa': '017',
	'North America': '021',
	'Northern Africa': '015',
	'Northern Europe': '154',
	Polynesia: '061',
	'South America': '005',
	'South-Eastern Asia': '035',
	'Southern Africa': '018',
	'Southern Asia': '034',
	'Southern Europe': '039',
	'Western Africa': '011',
	'Western Asia': '145',
	'Western Europe': '155'
};

/** Subregions the browser doesn't know. */
const SUBREGION_KEYS: Record<string, string> = {
	'Central Europe': 'region.central_europe',
	'Southeast Europe': 'region.southeast_europe'
};

function browserName(type: 'region' | 'language', code: string, locale: string): string | undefined {
	try {
		return new Intl.DisplayNames([locale], { type, fallback: 'none' }).of(code);
	} catch {
		return undefined;
	}
}

/** Name of a subregion in the page language; the English one when there is none. */
export function subregionName(name: string, locale: string): string {
	if (locale === 'en') return name;
	if (SUBREGION_KEYS[name]) return t(SUBREGION_KEYS[name], undefined, locale);
	return (SUBREGION_CODES[name] && browserName('region', SUBREGION_CODES[name], locale)) || name;
}

/** Name of a language (ISO 639-3 code) in the page language; `english` when there is none. */
export function languageName(code: string, english: string, locale: string): string {
	return locale === 'en' ? english : browserName('language', code, locale) || english;
}
