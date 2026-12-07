package ass

import (
	"bytes"
	"reflect"
	"testing"
)

func FuzzDecodeSource(f *testing.F) {
	for _, seed := range [][]byte{
		[]byte(""),
		[]byte("abc"),
		[]byte("[Events]\r\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,x\r\n"),
		{0xef, 0xbb, 0xbf, 'a', 'b', 'c'},
		{0xff, 0xfe, 'a', 0, 'b', 0},
		{0xfe, 0xff, 0, 'a', 0, 'b'},
		{0xff, 0xfe, 0, 0xd8, 0, 0xdc},
		{0xff, 0xfe, 0x00},
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<16 {
			t.Skip()
		}
		source, err := DecodeSource(data)
		if err != nil {
			return
		}
		encoded := source.Encode(source.Text)
		decoded, err := DecodeSource(encoded)
		if err != nil {
			t.Fatalf("re-decode failed for %d encoded bytes: %v", len(encoded), err)
		}
		if decoded.Text != source.Text {
			t.Fatalf("decode is not stable: %q -> %q", source.Text, decoded.Text)
		}
		if !source.utf16 && !bytes.Equal(encoded, data) && !bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
			t.Fatalf("plain source did not round-trip: %d bytes -> %d bytes", len(data), len(encoded))
		}
	})
}

func FuzzRecognizeParsed(f *testing.F) {
	for _, seed := range []string{
		"",
		"abc",
		"[Events]\nDialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,x\n",
		"[Script Info]\nScriptType: v4.00+\n",
		"[V4+ Styles]\nFormat: Name\nStyle: Default\n",
		"WEBVTT\n00:00:00.000 --> 00:00:01.000\nx\n",
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nComment: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,x\n",
		"[Events]\nDialogue: broken\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<15 {
			t.Skip()
		}
		parsed := ParseSource(source)
		first := RecognizeParsed(parsed)
		second := RecognizeParsed(parsed)
		switch first.Class {
		case Recognized, Tentative, Rejected:
		default:
			t.Fatalf("unknown classification %q", first.Class)
		}
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("recognition is not deterministic: %#v vs %#v", first, second)
		}
		for _, evidence := range first.Evidence {
			if evidence.Line < 0 {
				t.Fatalf("negative evidence line: %#v", evidence)
			}
		}
	})
}
