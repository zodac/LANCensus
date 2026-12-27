package untrusted

import (
	"fmt"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestHost(t *testing.T) {
	for raw, want := range map[string]string{
		"iPad.local": "iPad.local", " my_pc-1.lan\n": "my_pc-1.lan", "iPad\u200b.local\x00": "iPad.local",
		strings.Repeat("a", Longest): strings.Repeat("a", Longest),
		"":                           "", "a b": "", "a\r\nb": "", "a..b": "", ".": "", "<script>alert(1)</script>": "", "$(reboot)": "",
		"x'; DROP TABLE device; --": "",
		"http://a":                  "", "\xff": "", strings.Repeat("a", Longest+1): "", "p\u0430ypal.com": "", // with a Cyrillic letter
	} {
		if got := New(raw).Host(); got != want {
			t.Errorf("%q became %q, not %q", raw, got, want)
		}
	}
}

func TestLine(t *testing.T) {
	for raw, want := range map[string]string{
		"TP-Link Systems Inc": "TP-Link Systems Inc", " a\r\n\tb\u2028c ": "a b c", "\x1b[31mred\x07": "[31mred", "": "",
		strings.Repeat("ë", 5000): strings.Repeat("ë", Longest-1) + "…",
	} {
		if got := New(raw).Line(); got != want {
			t.Errorf("%q became %q, not %q", raw, got, want)
		}
	}
}

func TestATextIsNeverShownByAccident(t *testing.T) {
	if shown := fmt.Sprintf("%s %v", New("secret"), New("secret")); strings.Contains(shown, "secret") {
		t.Error(shown)
	}
}

func TestReadable(t *testing.T) {
	for name, test := range map[string]struct{ raw, want string }{
		"UTF-8 read as Windows-1252": {"ZoÃ«â€™s iPad", "Zoë’s iPad"},
		"and that twice":             {"ZoÃƒÂ«", "Zoë"},
		"UTF-8 read as ISO 8859-1":   {"Zo\u00c3\u00ab\u00e2\u0080\u0099s", "Zoë’s"},
		"a separate accent":          {"Zoe\u0308", "Zoë"},
		"wrong UTF-8":                {"a\xffb\xc3", "ab"},
		"replacement characters":     {"a\ufffdb", "ab"},
		"control characters":         {"a\x00\x1b\u0085b", "ab"},
		"turned direction":           {"\u202egnp.exe\u2066", "gnp.exe"},
		"invisible characters":       {"a\u200b\u00ad\ufeff\u2060\u3164\u200db", "ab"},
		"private characters":         {"\ue000a\U000f0000\ufffe", "a"},
		"hidden tags":                {"a\U000e0041\U000e0042", "a"},
		"a pile of accents":          {"x" + strings.Repeat("\u0338", 500) + "y", "x" + strings.Repeat("\u0338", mostMarks) + "y"},
		"an accent on nothing":       {"\u0338a \u0338b", "a b"},
		"line ends and spaces":       {"a\r\nb\rc\u00a0d\te", "a\nb\nc d\te"},
	} {
		if got := Readable(test.raw); got != test.want {
			t.Errorf("%s: %q became %q, not %q", name, test.raw, got, test.want)
		}
	}
	for _, right := range []string{
		"", "Zoë's iPad", "Größe: 5 × 3 m²", "Ünïcödé", "café – “déjà vu” €5", "日本語", "한국어", "Tiếng Việt", "สวัสดี", "हिन्दी", "שָׁלוֹם", "العربية",
		"می\u200cخواهم", "क्\u200dष", "👨\u200d👩\u200d👧", "👍🏽", "1️⃣", "❤️", "🇳🇿", "a\nb\tc",
		"🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f",
	} {
		if got := Readable(right); got != right {
			t.Errorf("%q became %q", right, got)
		}
	}
}

func FuzzReadable(f *testing.F) {
	f.Add("ZoÃ«\u202e\xff\u200d")
	f.Fuzz(func(t *testing.T, raw string) {
		text := Readable(raw)
		if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool {
			return (unicode.IsControl(r) && r != '\n' && r != '\t') || unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError
		}) {
			t.Errorf("%q became %q", raw, text)
		}
		if name := New(raw).Host(); name != "" && !IsHost(name) {
			t.Errorf("%q isn't a host", name)
		}
		if utf8.RuneCountInString(New(raw).Line()) > Longest {
			t.Errorf("%q is too long", raw)
		}
	})
}
