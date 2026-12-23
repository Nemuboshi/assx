package ass

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

type Source struct {
	Text         string
	bom          []byte
	utf16        bool
	littleEndian bool
}

func DecodeSource(data []byte) (Source, error) {
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		little := data[0] == 0xff
		if (len(data)-2)%2 != 0 {
			return Source{}, errors.New("UTF-16 input has an incomplete code unit")
		}
		words := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i < len(data); i += 2 {
			if little {
				words = append(words, binary.LittleEndian.Uint16(data[i:i+2]))
			} else {
				words = append(words, binary.BigEndian.Uint16(data[i:i+2]))
			}
		}
		return Source{Text: string(utf16.Decode(words)), bom: append([]byte(nil), data[:2]...), utf16: true, littleEndian: little}, nil
	}
	if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
		return Source{Text: string(data[3:]), bom: append([]byte(nil), data[:3]...)}, nil
	}
	return Source{Text: string(data)}, nil
}

func (s Source) Encode(text string) []byte {
	if !s.utf16 {
		return append(append([]byte(nil), s.bom...), []byte(text)...)
	}
	words := utf16.Encode([]rune(text))
	out := make([]byte, len(s.bom)+2*len(words))
	copy(out, s.bom)
	for i, word := range words {
		if s.littleEndian {
			binary.LittleEndian.PutUint16(out[len(s.bom)+2*i:], word)
		} else {
			binary.BigEndian.PutUint16(out[len(s.bom)+2*i:], word)
		}
	}
	return out
}

func hasFormatName(format []string, name string) bool {
	for _, field := range format {
		if field == name {
			return true
		}
	}
	return false
}

// ParseFormat returns the normalized field names in a Style or Events Format line.
func ParseFormat(format string) []string {
	columns := strings.Split(format, ",")
	for i := range columns {
		columns[i] = strings.ToLower(strings.TrimSpace(columns[i]))
	}
	return columns
}
