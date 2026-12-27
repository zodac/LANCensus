package untrusted

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	mostPasses = 8 // over a text, as what one removes can bring together what the next repairs
	mostMarks  = 4 // on one letter. No language needs more, and further ones would cover the lines around it

	zeroWidthNonJoiner = '\u200c'
	zeroWidthJoiner    = '\u200d'
	blackFlag          = '\U0001f3f4'
	lastOfLatin        = '\u024f'
	firstTag, lastTag  = '\U000e0020', '\U000e007f'
	firstC1, lastC1    = 0x80, 0x9f
	lastOfLatin1       = 0xff
)

// windows1252 has the characters of the bytes 0x80 to 0x9F, or nothing for the five that have none. The other bytes are as in Unicode.
var windows1252 = [...]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

// blank are characters without any looks that Unicode doesn't call a format or control character.
var blank = map[rune]bool{
	'\u034f': true, '\u115f': true, '\u1160': true, '\u17b4': true, '\u17b5': true, '\u3164': true, '\uffa0': true, utf8.RuneError: true,
}

// Readable returns a text as people should see it. It repairs UTF-8 that was once read as Windows-1252 ("ZoÃ«"), puts letters and their accents
// together, and removes what can't be drawn, can't be seen, turns the direction of the text or piles up on a letter. Lines, tabs, every
// language and emoji stay.
func Readable(text string) string {
	for range mostPasses {
		if isPlain(text) {
			return text
		}
		cleaned := norm.NFC.String(visible(repaired(strings.ToValidUTF8(text, ""))))
		if cleaned == text {
			return text
		}
		text = cleaned
	}
	return text
}

// isPlain tells whether there is only ordinary ASCII, as in nearly every text.
func isPlain(text string) bool {
	for i := range len(text) {
		if c := text[i]; (c < ' ' && c != '\n' && c != '\t') || c >= unicode.MaxASCII {
			return false
		}
	}
	return true
}

// repaired undoes reading UTF-8 as Windows-1252. That the whole text happens to be right UTF-8 again is next to impossible otherwise.
func repaired(text string) string {
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		b, ok := windowsByte(r)
		if !ok {
			return text
		}
		raw = append(raw, b)
	}
	if !utf8.Valid(raw) {
		return text
	}
	return string(raw)
}

func windowsByte(r rune) (byte, bool) {
	if r <= lastOfLatin1 { // also 0x80 to 0x9F themselves, as ISO 8859-1 has them
		return byte(r & lastOfLatin1), true
	}
	for i, known := range windows1252 {
		if r == known {
			return byte((firstC1 + i) & lastOfLatin1), true
		}
	}
	return 0, false
}

// visible leaves out every character that shows nothing or only disturbs others.
func visible(text string) string {
	runes := []rune(strings.Map(ordinarySpace, strings.ReplaceAll(text, "\r\n", "\n")))
	var kept strings.Builder
	before, marks, inFlag := ' ', 0, false
	for i, r := range runes {
		inFlag = r == blackFlag || (inFlag && isTag(r)) // the flags of England, Scotland and Wales are spelt with tags
		isMark := unicode.Is(unicode.M, r)
		if isMark {
			marks++
		}
		if !inFlag && !isShown(r, before, runes[i+1:]) || isMark && marks > mostMarks {
			continue
		}
		if !isMark {
			marks = 0
		}
		before = r
		kept.WriteRune(r)
	}
	return kept.String()
}

// ordinarySpace replaces the many kinds of spaces and line ends.
func ordinarySpace(r rune) rune {
	switch {
	case r == '\r' || r == '\u2028' || r == '\u2029':
		return '\n'
	case unicode.Is(unicode.Zs, r):
		return ' '
	default:
		return r
	}
}

// isShown tells whether a character does something between those around it.
func isShown(r, before rune, after []rune) bool {
	switch {
	case r == '\n' || r == '\t':
		return true
	case r == zeroWidthJoiner || r == zeroWidthNonJoiner:
		return joins(before, after)
	case unicode.Is(unicode.M, r) && unicode.IsSpace(before):
		return false // an accent on nothing
	default:
		return !isInvisible(r)
	}
}

func isTag(r rune) bool { return r >= firstTag && r <= lastTag }

// isInvisible is about control characters, formats such as those that turn the direction, private characters, which no font knows, and those
// that Unicode will never use.
func isInvisible(r rune) bool {
	const lastOfPlane = 0xfffe
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Noncharacter_Code_Point) || r&lastOfPlane == lastOfPlane || blank[r]
}

// joins tells whether a joiner is between two characters that it can change, as in Persian, Hindi and many emoji.
func joins(before rune, after []rune) bool {
	return before > lastOfLatin && len(after) > 0 && after[0] > lastOfLatin && !unicode.IsSpace(after[0]) && !isInvisible(after[0])
}
