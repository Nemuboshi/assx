package lsp

import (
	"context"
	"fmt"
	"net/url"
	"unicode/utf16"
	"unicode/utf8"

	"assx/internal/ass"
	"assx/internal/ass/renderer"
	"assx/internal/sourcepos"
)

type Change struct {
	Range       *sourcepos.Range `json:"range,omitempty"`
	RangeLength *int             `json:"rangeLength,omitempty"`
	Text        string           `json:"text"`
}

type document struct {
	uri     string
	text    string
	version int
	index   sourcepos.Index
	parsed  ass.Parsed
}

type documentState struct {
	version            int
	settingsGeneration int
	view               renderer.View
	index              *symbolIndex
}

func (server *Server) stateFor(ctx context.Context, doc document) (*documentState, error) {
	if server.states == nil {
		server.states = make(map[string]*documentState)
	}
	if state := server.states[doc.uri]; state != nil && state.version == doc.version && state.settingsGeneration == server.settingsGeneration {
		return state, nil
	}
	view, err := server.settings.Options.Targets.Primary.View(ctx, doc.parsed)
	if err != nil {
		return nil, err
	}
	state := &documentState{version: doc.version, settingsGeneration: server.settingsGeneration, view: view}
	server.states[doc.uri] = state
	return state, nil
}

func newDocument(uri, text string, version int) (document, error) {
	index, err := sourcepos.New(text)
	if err != nil {
		return document{}, err
	}
	parsed := ass.ParseSource(text)
	return document{uri: uri, text: text, version: version, index: index, parsed: parsed}, nil
}

// Documents keeps current, unsaved text. A session owns its store.
type Documents struct {
	items map[string]document
}

func validURI(uri string) bool {
	parsed, err := url.Parse(uri)
	return err == nil && parsed.Scheme != "" && (parsed.Opaque != "" || parsed.Path != "") && parsed.Fragment == ""
}

func (store *Documents) Open(uri string, version int, text string) error {
	if !validURI(uri) || !utf8.ValidString(text) || len(text) > maxMessageBytes {
		return fmt.Errorf("invalid document URI or text")
	}
	if store.items == nil {
		store.items = make(map[string]document)
	}
	if _, exists := store.items[uri]; exists {
		return fmt.Errorf("document %q is already open", uri)
	}
	current, err := newDocument(uri, text, version)
	if err != nil {
		return err
	}
	store.items[uri] = current
	return nil
}

// Change applies all edits to a copy and commits only a valid, newer version.
func (store *Documents) Change(uri string, version int, changes []Change) error {
	current, exists := store.items[uri]
	if !exists || version <= current.version || len(changes) == 0 {
		return fmt.Errorf("unknown document, stale version, or empty change")
	}
	text := current.text
	index := current.index
	for _, change := range changes {
		if !utf8.ValidString(change.Text) {
			return fmt.Errorf("change text is not valid UTF-8")
		}
		if change.Range == nil {
			text = change.Text
		} else {
			start, err := index.Offset(change.Range.Start)
			if err != nil {
				return err
			}
			end, err := index.Offset(change.Range.End)
			if err != nil || end < start {
				return fmt.Errorf("invalid change range")
			}
			if change.RangeLength != nil && len(utf16.Encode([]rune(text[start:end]))) != *change.RangeLength {
				return fmt.Errorf("change rangeLength does not match the source")
			}
			text = text[:start] + change.Text + text[end:]
		}
		if len(text) > maxMessageBytes {
			return fmt.Errorf("document exceeds the size limit")
		}
		var err error
		index, err = sourcepos.New(text)
		if err != nil {
			return err
		}
	}
	parsed := ass.ParseSource(text)
	store.items[uri] = document{uri: uri, text: text, version: version, index: index, parsed: parsed}
	return nil
}

func (store *Documents) Snapshot(uri string) (string, int, bool) {
	current, exists := store.items[uri]
	return current.text, current.version, exists
}

func (store *Documents) Close(uri string) {
	delete(store.items, uri)
}
