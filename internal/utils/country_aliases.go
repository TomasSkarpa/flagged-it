package utils

// countryAliases are everyday names that the country data doesn't have, in
// English and Czech. The value is the CCA2 code.
var countryAliases = normalizeKeys(map[string]string{
	"Amerika": "US", "America": "US", "Spojené státy": "US", "United States of America": "US", "The United States": "US",
	"Velká Británie": "GB", "Británie": "GB", "Anglie": "GB", "England": "GB", "Great Britain": "GB", "Britain": "GB", "UK": "GB",
	"Česká republika": "CZ", "Czech Republic": "CZ",
	"Slovenská republika": "SK",
	"Holandsko":           "NL", "Holland": "NL", "The Netherlands": "NL",
	"Jižní Afrika": "ZA", "Jihoafrická republika": "ZA", "JAR": "ZA",
	"Barma": "MM", "Burma": "MM",
	"Bosna": "BA", "Bosnia": "BA", "Bosna a Hercegovina": "BA",
	"Makedonie": "MK", "Macedonia": "MK",
	"Jižní Korea": "KR", "Korea": "KR", "Severní Korea": "KP",
	"Pobřeží slonoviny": "CI", "Ivory Coast": "CI",
	"Demokratická republika Kongo": "CD", "Konžská demokratická republika": "CD", "DR Congo": "CD", "DRC": "CD",
	"Kongo": "CG", "Congo": "CG",
	"Emiráty": "AE", "Spojené arabské emiráty": "AE", "UAE": "AE", "Emirates": "AE",
	"Svazijsko": "SZ", "Swaziland": "SZ",
	"Východní Timor": "TL", "East Timor": "TL",
	"Kapverdy": "CV", "Cape Verde": "CV",
	"Vatikán": "VA", "Vatican": "VA",
	"Turkey": "TR", "Bílorusko": "BY", "Kirgizie": "KG", "Kirgízie": "KG", "Turkménie": "TM",
	"Středoafrická republika": "CF", "Dominikánská republika": "DO",
	"Trinidad": "TT", "Antigua": "AG", "Papua": "PG", "Gambia": "GM", "Bahamas": "BS", "Bahamy": "BS",
})

func normalizeKeys(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for name, code := range in {
		out[NormalizeAnswerForCompare(name)] = code
	}
	return out
}
