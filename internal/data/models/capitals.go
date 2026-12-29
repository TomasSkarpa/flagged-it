package models

// capitalNames translates capitals whose local name differs from the English
// one in the data. Anything missing here falls back to the English name.
var capitalNames = map[string]map[string]string{
	"cs": {
		"Abu Dhabi": "Abú Zabí", "Accra": "Akkra", "Addis Ababa": "Addis Abeba",
		"Algiers": "Alžír", "Amman": "Ammán", "Ashgabat": "Ašchabad", "Asmara": "Asmara",
		"Athens": "Athény", "Baghdad": "Bagdád", "Beijing": "Peking", "Beirut": "Bejrút",
		"Belgrade": "Bělehrad", "Berlin": "Berlín", "Bishkek": "Biškek", "Brussels": "Brusel",
		"Bucharest": "Bukurešť", "Budapest": "Budapešť", "Cairo": "Káhira", "Chișinău": "Kišiněv",
		"City of San Marino": "San Marino", "Copenhagen": "Kodaň", "Damascus": "Damašek",
		"Dhaka": "Dháka", "Djibouti": "Džibuti", "Doha": "Dauhá", "Dushanbe": "Dušanbe",
		"Guatemala City": "Ciudad de Guatemala", "Hanoi": "Hanoj", "Havana": "Havana",
		"Helsinki": "Helsinky", "Islamabad": "Islámábád", "Jerusalem": "Jeruzalém", "Juba": "Džuba",
		"Kabul": "Kábul", "Kathmandu": "Káthmándú", "Khartoum": "Chartúm", "Kuwait City": "Kuvajt",
		"Kyiv": "Kyjev", "Lisbon": "Lisabon", "Ljubljana": "Lublaň", "London": "Londýn",
		"Luxembourg": "Lucemburk", "Malé": "Male", "Manama": "Manáma", "Mexico City": "Mexiko",
		"Mogadishu": "Mogadišo", "Monaco": "Monako", "Moscow": "Moskva", "Muscat": "Maskat",
		"N'Djamena": "Ndžamena", "Naypyidaw": "Neipyijto", "New Delhi": "Nové Dillí",
		"Nicosia": "Nikósie", "Nouakchott": "Nuakšott", "Panama City": "Panamá", "Paris": "Paříž",
		"Phnom Penh": "Phnompenh", "Prague": "Praha", "Pristina": "Priština",
		"Pyongyang": "Pchjongjang", "Reykjavik": "Reykjavík", "Riyadh": "Rijád", "Rome": "Řím",
		"Sana'a": "San'á", "Seoul": "Soul", "Singapore": "Singapur", "Sofia": "Sofie",
		"South Tarawa": "Jižní Tarawa", "Taipei": "Tchaj-pej", "Tallinn": "Tallinn",
		"Tashkent": "Taškent", "Tehran": "Teherán", "Thimphu": "Thimbú", "Tirana": "Tirana",
		"Tokyo": "Tokio", "Tripoli": "Tripolis", "Tunis": "Tunis", "Ulan Bator": "Ulánbátar",
		"Vatican City": "Vatikán", "Vienna": "Vídeň", "Warsaw": "Varšava",
		"Washington, D.C.": "Washington", "Yerevan": "Jerevan", "Zagreb": "Záhřeb",
		"Baku": "Baku", "Cape Town": "Kapské Město", "Brazzaville": "Brazzaville",
		"Saint John's": "Saint John's", "Port of Spain": "Port of Spain",
	},
}

// CapitalName returns the name of a capital (as written in the data) in locale.
func CapitalName(capital, locale string) string {
	if n, ok := capitalNames[locale][capital]; ok {
		return n
	}
	return capital
}

// TranslatedCapital returns the country's main capital in locale, or "".
func (c *Country) TranslatedCapital(locale string) string {
	if len(c.Capital) == 0 {
		return ""
	}
	return CapitalName(c.Capital[0], locale)
}
