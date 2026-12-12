// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package lang knows the languages of the speech engine: their codes as the
// engine, file names, MKV and MP4 write them, and their names in English
// and German.
package lang

import "strings"

// Language is one spoken language the engine knows.
type Language struct {
	Code    string // the engine's code, mostly ISO 639-1: "de"
	ISO3    string // ISO 639-2/T, as an MP4 stores it: "deu"
	ISO3B   string // ISO 639-2/B where it differs ("ger"), else ""
	English string
	German  string
}

// table: the 100 languages of Whisper, in the engine's order (the most
// spoken first). Code|ISO3|ISO3B|English|German.
const table = `en|eng||English|Englisch
zh|zho|chi|Chinese|Chinesisch
de|deu|ger|German|Deutsch
es|spa||Spanish|Spanisch
ru|rus||Russian|Russisch
ko|kor||Korean|Koreanisch
fr|fra|fre|French|Französisch
ja|jpn||Japanese|Japanisch
pt|por||Portuguese|Portugiesisch
tr|tur||Turkish|Türkisch
pl|pol||Polish|Polnisch
ca|cat||Catalan|Katalanisch
nl|nld|dut|Dutch|Niederländisch
ar|ara||Arabic|Arabisch
sv|swe||Swedish|Schwedisch
it|ita||Italian|Italienisch
id|ind||Indonesian|Indonesisch
hi|hin||Hindi|Hindi
fi|fin||Finnish|Finnisch
vi|vie||Vietnamese|Vietnamesisch
he|heb||Hebrew|Hebräisch
uk|ukr||Ukrainian|Ukrainisch
el|ell|gre|Greek|Griechisch
ms|msa|may|Malay|Malaiisch
cs|ces|cze|Czech|Tschechisch
ro|ron|rum|Romanian|Rumänisch
da|dan||Danish|Dänisch
hu|hun||Hungarian|Ungarisch
ta|tam||Tamil|Tamil
no|nor||Norwegian|Norwegisch
th|tha||Thai|Thailändisch
ur|urd||Urdu|Urdu
hr|hrv||Croatian|Kroatisch
bg|bul||Bulgarian|Bulgarisch
lt|lit||Lithuanian|Litauisch
la|lat||Latin|Latein
mi|mri|mao|Maori|Maori
ml|mal||Malayalam|Malayalam
cy|cym|wel|Welsh|Walisisch
sk|slk|slo|Slovak|Slowakisch
te|tel||Telugu|Telugu
fa|fas|per|Persian|Persisch
lv|lav||Latvian|Lettisch
bn|ben||Bengali|Bengalisch
sr|srp||Serbian|Serbisch
az|aze||Azerbaijani|Aserbaidschanisch
sl|slv||Slovenian|Slowenisch
kn|kan||Kannada|Kannada
et|est||Estonian|Estnisch
mk|mkd|mac|Macedonian|Mazedonisch
br|bre||Breton|Bretonisch
eu|eus|baq|Basque|Baskisch
is|isl|ice|Icelandic|Isländisch
hy|hye|arm|Armenian|Armenisch
ne|nep||Nepali|Nepali
mn|mon||Mongolian|Mongolisch
bs|bos||Bosnian|Bosnisch
kk|kaz||Kazakh|Kasachisch
sq|sqi|alb|Albanian|Albanisch
sw|swa||Swahili|Suaheli
gl|glg||Galician|Galicisch
mr|mar||Marathi|Marathi
pa|pan||Punjabi|Panjabi
si|sin||Sinhala|Singhalesisch
km|khm||Khmer|Khmer
sn|sna||Shona|Shona
yo|yor||Yoruba|Yoruba
so|som||Somali|Somali
af|afr||Afrikaans|Afrikaans
oc|oci||Occitan|Okzitanisch
ka|kat|geo|Georgian|Georgisch
be|bel||Belarusian|Belarussisch
tg|tgk||Tajik|Tadschikisch
sd|snd||Sindhi|Sindhi
gu|guj||Gujarati|Gujarati
am|amh||Amharic|Amharisch
yi|yid||Yiddish|Jiddisch
lo|lao||Lao|Laotisch
uz|uzb||Uzbek|Usbekisch
fo|fao||Faroese|Färöisch
ht|hat||Haitian Creole|Haitianisch
ps|pus||Pashto|Paschtu
tk|tuk||Turkmen|Turkmenisch
nn|nno||Nynorsk|Nynorsk
mt|mlt||Maltese|Maltesisch
sa|san||Sanskrit|Sanskrit
lb|ltz||Luxembourgish|Luxemburgisch
my|mya|bur|Myanmar|Birmanisch
bo|bod|tib|Tibetan|Tibetisch
tl|tgl||Tagalog|Tagalog
mg|mlg||Malagasy|Malagasy
as|asm||Assamese|Assamesisch
tt|tat||Tatar|Tatarisch
haw|haw||Hawaiian|Hawaiisch
ln|lin||Lingala|Lingala
ha|hau||Hausa|Hausa
ba|bak||Bashkir|Baschkirisch
jw|jav||Javanese|Javanisch
su|sun||Sundanese|Sundanesisch
yue|yue||Cantonese|Kantonesisch`

var (
	all    []Language
	byCode = map[string]*Language{}
)

func init() {
	for _, line := range strings.Split(table, "\n") {
		f := strings.Split(line, "|")
		all = append(all, Language{Code: f[0], ISO3: f[1], ISO3B: f[2], English: f[3], German: f[4]})
	}
	for i := range all {
		l := &all[i]
		for _, k := range []string{l.Code, l.ISO3, l.ISO3B, strings.ToLower(l.English), strings.ToLower(l.German)} {
			if k != "" {
				if _, taken := byCode[k]; !taken {
					byCode[k] = l
				}
			}
		}
	}
	// Spellings files and players use besides the table's.
	for k, v := range map[string]string{"jv": "jw", "nb": "no", "nob": "no", "iw": "he", "in": "id", "fil": "tl", "cmn": "zh"} {
		byCode[k] = byCode[v]
	}
}

// All lists every language in the engine's order.
func All() []Language { return append([]Language(nil), all...) }

// Find takes any usual spelling ("de", "DE", "deu", "ger", "de-AT",
// "German", "Deutsch") and returns the language, or false.
func Find(s string) (Language, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "und" || s == "unknown" || s == "zxx" || s == "mul" {
		return Language{}, false
	}
	if l, ok := byCode[s]; ok {
		return *l, true
	}
	if i := strings.IndexAny(s, "-_"); i > 0 { // "en-US", "pt_BR"
		if l, ok := byCode[s[:i]]; ok {
			return *l, true
		}
	}
	return Language{}, false
}

// Code is the engine's code for s, or "" when s is no known language.
func Code(s string) string {
	l, ok := Find(s)
	if !ok {
		return ""
	}
	return l.Code
}

// TrackTag is the language tag of a new track, three letters as players
// expect them: ISO 639-2/T in an MP4 (FFmpeg writes a two letter code into
// an MP4 as "undefined"), ISO 639-2/B in an MKV (Matroska's language
// element). "und" for an unknown language.
func TrackTag(code string, mp4 bool) string {
	if code == "mul" {
		return "mul" // several languages (ISO 639-2), the original track
	}
	l, ok := Find(code)
	if !ok {
		return "und"
	}
	if !mp4 && l.ISO3B != "" {
		return l.ISO3B
	}
	return l.ISO3
}

// Name is the language's name in English, or in German when german is true;
// the code itself when it is unknown.
func Name(code string, german bool) string {
	l, ok := Find(code)
	if !ok {
		return code
	}
	if german {
		return l.German
	}
	return l.English
}
