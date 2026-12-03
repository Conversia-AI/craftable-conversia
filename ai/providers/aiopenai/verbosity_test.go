package aiopenai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Conversia-AI/craftable-conversia/ai/llm"
	"github.com/openai/openai-go/v3/option"
)

// TestResponsesVerbosity: la verbosidad viaja como text.verbosity, convive con
// el format del JSONMode y un valor vacío o desconocido no manda "text".
func TestResponsesVerbosity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		opts       []llm.Option
		wantText   bool
		wantVerb   string
		wantFormat string
	}{
		{name: "low", opts: []llm.Option{llm.WithVerbosity("low")}, wantText: true, wantVerb: "low"},
		{name: "normaliza mayúsculas y espacios", opts: []llm.Option{llm.WithVerbosity(" HIGH ")}, wantText: true, wantVerb: "high"},
		{name: "con JSONMode conserva el format", opts: []llm.Option{llm.WithJSONMode(), llm.WithVerbosity("medium")}, wantText: true, wantVerb: "medium", wantFormat: "json_object"},
		{name: "vacío no se envía", opts: []llm.Option{llm.WithVerbosity("")}, wantText: false},
		{name: "desconocido no se envía", opts: []llm.Option{llm.WithVerbosity("short")}, wantText: false},
		{name: "JSONMode sin verbosidad no lleva verbosity", opts: []llm.Option{llm.WithJSONMode()}, wantText: true, wantFormat: "json_object"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeResponsesServer(t, respFinalMessage)
			opts := append([]llm.Option{llm.WithModel("gpt-6-luna")}, tc.opts...)
			if _, err := f.provider().Chat(context.Background(), []llm.Message{llm.NewUserMessage("hola")}, opts...); err != nil {
				t.Fatalf("Chat() error = %v", err)
			}
			body := f.body(0)
			text, ok := body["text"].(map[string]any)
			if ok != tc.wantText {
				t.Fatalf("text presente = %v, want %v (body: %s)", ok, tc.wantText, f.rawBody(0))
			}
			if !ok {
				return
			}
			verb, hasVerb := text["verbosity"]
			if tc.wantVerb == "" {
				if hasVerb {
					t.Fatalf("text.verbosity = %v, no debería viajar", verb)
				}
			} else if verb != tc.wantVerb {
				t.Fatalf("text.verbosity = %v, want %q", verb, tc.wantVerb)
			}
			if tc.wantFormat != "" {
				format, _ := text["format"].(map[string]any)
				if format["type"] != tc.wantFormat {
					t.Fatalf("text.format.type = %v, want %q", format["type"], tc.wantFormat)
				}
			}
		})
	}
}

// TestChatVerbosity: en chat/completions la verbosidad es top-level.
func TestChatVerbosity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		value    string
		wantVerb string
	}{
		{name: "medium", value: "medium", wantVerb: "medium"},
		{name: "desconocido no se envía", value: "corto", wantVerb: ""},
		{name: "vacío no se envía", value: "", wantVerb: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			bodyCh := make(chan []byte, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				bodyCh <- raw
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"id":"chatcmpl-test","object":"chat.completion","created":0,"model":"gpt-6-luna",`+
					`"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}],`+
					`"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
			}))
			defer srv.Close()

			provider := NewOpenAIProvider("test-key", option.WithBaseURL(srv.URL+"/"), option.WithMaxRetries(0))
			if _, err := provider.Chat(context.Background(), []llm.Message{llm.NewUserMessage("hola")},
				llm.WithModel("gpt-6-luna"),
				llm.WithVerbosity(tc.value),
			); err != nil {
				t.Fatalf("Chat() error = %v", err)
			}
			var body map[string]any
			if err := json.Unmarshal(<-bodyCh, &body); err != nil {
				t.Fatalf("body no es JSON: %v", err)
			}
			verb, has := body["verbosity"]
			if tc.wantVerb == "" {
				if has {
					t.Fatalf("verbosity = %v, no debería viajar", verb)
				}
				return
			}
			if verb != tc.wantVerb {
				t.Fatalf("verbosity = %v, want %q", verb, tc.wantVerb)
			}
		})
	}
}
