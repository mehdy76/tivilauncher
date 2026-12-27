package news

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"
)

var declared = regexp.MustCompile(`(?i)(?:encoding|charset)\s*=\s*["']?([a-z0-9_-]+)`)

// windows1252 are the characters of 0x80 to 0x9F, where ISO-8859-1 only has
// controls: what calls itself the latter nearly always means these.
var windows1252 = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8D, 'Ž', 0x8F,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9D, 'ž', 'Ÿ',
}

// toUTF8 converts a document, told by itself or else by the server. The result
// holds no character that XML forbids.
func toUTF8(data []byte, contentType string) []byte {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	charset := ""
	if m := declared.FindSubmatch(data[:min(len(data), 300)]); m != nil {
		charset = string(m[1])
	} else if m := declared.FindStringSubmatch(contentType); m != nil {
		charset = m[1]
	}
	latin := false
	switch strings.ToLower(charset) {
	case "iso-8859-1", "iso-8859-15", "windows-1252", "cp1252", "latin1", "us-ascii":
		// Some say so and send UTF-8.
		latin = !utf8.Valid(data)
	case "":
		latin = !utf8.Valid(data)
	}
	out := make([]byte, 0, len(data)+len(data)/8)
	for i := 0; i < len(data); {
		r, size := rune(data[i]), 1
		if latin {
			if r >= 0x80 && r < 0xA0 {
				r = windows1252[r-0x80]
			}
		} else {
			r, size = utf8.DecodeRune(data[i:])
		}
		i += size
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
			continue
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}
