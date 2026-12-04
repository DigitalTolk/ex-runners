package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestArrayArg(t *testing.T) {
	row := map[string]any{"type": "text", "text": "hi"}
	cases := []struct {
		name    string
		val     any
		want    []any
		wantErr bool
	}{
		{"missing", nil, nil, false},
		{"array", []any{row}, []any{row}, false},
		{"empty array", []any{}, nil, false},
		{"json string", `[{"type":"text","text":"hi"}]`, []any{row}, false},
		{"blank string", "  \n ", nil, false},
		{"empty json array string", "[]", nil, false},
		{"invalid json string", "[{", nil, true},
		{"json object string", `{"type":"text"}`, nil, true},
		{"wrong type", float64(3), nil, true},
		{"object", map[string]any{"type": "text"}, nil, true},
	}
	for _, c := range cases {
		args := map[string]any{}
		if c.val != nil {
			args["cards"] = c.val
		}
		got, err := arrayArg(args, "cards")
		if c.wantErr {
			if err == nil || err.Error() != "cards must be a JSON array of objects" {
				t.Errorf("%s: err = %v, want one naming cards", c.name, err)
			}
			if got != nil {
				t.Errorf("%s: got %v alongside an error", c.name, got)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: arrayArg = (%v, %v), want %v", c.name, got, err, c.want)
		}
	}
}

func TestLayoutArg(t *testing.T) {
	block := map[string]any{"type": "header", "text": "Done"}
	card := map[string]any{"title": "Build", "color": "good"}

	layout, err := layoutArg(map[string]any{"body": "x"})
	if layout != nil || err != nil {
		t.Errorf("no blocks or cards: layout = (%v, %v), want nil", layout, err)
	}
	layout, err = layoutArg(map[string]any{"blocks": []any{}, "cards": " "})
	if layout != nil || err != nil {
		t.Errorf("empty blocks and cards: layout = (%v, %v), want nil", layout, err)
	}

	layout, err = layoutArg(map[string]any{"blocks": []any{block}})
	if err != nil || !reflect.DeepEqual(layout, map[string]any{"blocks": []any{block}}) {
		t.Errorf("blocks only: layout = (%v, %v)", layout, err)
	}
	layout, err = layoutArg(map[string]any{"cards": `[{"title":"Build","color":"good"}]`})
	if err != nil || !reflect.DeepEqual(layout, map[string]any{"cards": []any{card}}) {
		t.Errorf("cards only: layout = (%v, %v)", layout, err)
	}
	layout, err = layoutArg(map[string]any{"blocks": []any{block}, "cards": []any{card}})
	if err != nil || !reflect.DeepEqual(layout, map[string]any{"blocks": []any{block}, "cards": []any{card}}) {
		t.Errorf("both: layout = (%v, %v)", layout, err)
	}

	// A bad value fails with its own key named, whichever of the two it is.
	if _, err := layoutArg(map[string]any{"blocks": "nope", "cards": []any{card}}); err == nil || err.Error() != "blocks must be a JSON array of objects" {
		t.Errorf("bad blocks: err = %v", err)
	}
	if _, err := layoutArg(map[string]any{"blocks": []any{block}, "cards": true}); err == nil || err.Error() != "cards must be a JSON array of objects" {
		t.Errorf("bad cards: err = %v", err)
	}
}

func TestWithLayout(t *testing.T) {
	payload := map[string]any{"body": "hi"}
	if got := withLayout(payload, nil); !reflect.DeepEqual(got, map[string]any{"body": "hi"}) {
		t.Errorf("nil layout changed the payload: %v", got)
	}
	got := withLayout(payload, map[string]any{"blocks": []any{"b"}, "cards": []any{"c"}})
	want := map[string]any{"body": "hi", "blocks": []any{"b"}, "cards": []any{"c"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("withLayout = %v, want %v", got, want)
	}
}

// Every posting tool forwards blocks and cards in its payload, posts with
// only a layout and no body, and rejects a malformed layout before calling
// the backend.
func TestPostingToolsForwardBlocksAndCards(t *testing.T) {
	block := map[string]any{"type": "header", "text": "Done"}
	card := map[string]any{"title": "Build", "color": "good"}
	tools := []struct {
		tool string
		base map[string]any
		key  string
		want string
	}{
		{"post_message", map[string]any{}, "POST /api/v1/agent/run/messages", "posted (messageID=m1"},
		{"post_to_channel", map[string]any{"channelID": "c1"}, "POST /api/v1/agent/run/channels/c1/messages", "posted (messageID=m1"},
		{"send_dm", map[string]any{"userID": "u1"}, "POST /api/v1/agent/run/dm", "sent (messageID=m1"},
		{"notify_owner", map[string]any{}, "POST /api/v1/agent/run/notify", "notified your creator"},
	}
	with := func(base map[string]any, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	for _, tc := range tools {
		// Body plus both layouts, the cards sent as a JSON string.
		b := newBackend(t)
		b.on(tc.key, answer{200, `{"messageID":"m1","remainingPosts":3}`})
		s := testServer(t, b, nil)
		expect(t, s, tc.tool, with(tc.base, map[string]any{"body": "hi", "blocks": []any{block}, "cards": `[{"title":"Build","color":"good"}]`}), false, tc.want)
		calls := b.to(tc.key)
		if len(calls) != 1 {
			t.Fatalf("%s: calls = %d", tc.tool, len(calls))
		}
		got := calls[0].body
		if got["body"] != "hi" || !reflect.DeepEqual(got["blocks"], []any{block}) || !reflect.DeepEqual(got["cards"], []any{card}) {
			t.Errorf("%s: payload = %v", tc.tool, got)
		}

		// Cards alone are enough to post.
		b = newBackend(t)
		b.on(tc.key, answer{200, `{"messageID":"m1","remainingPosts":3}`})
		s = testServer(t, b, nil)
		expect(t, s, tc.tool, with(tc.base, map[string]any{"cards": []any{card}}), false, tc.want)
		calls = b.to(tc.key)
		if len(calls) != 1 || !reflect.DeepEqual(calls[0].body["cards"], []any{card}) {
			t.Errorf("%s: cards-only payload = %v", tc.tool, calls)
		} else if _, has := calls[0].body["blocks"]; has {
			t.Errorf("%s: blocks sent though none were given: %v", tc.tool, calls[0].body)
		}

		// Without a layout the payload carries neither key.
		b = newBackend(t)
		b.on(tc.key, answer{200, `{"messageID":"m1","remainingPosts":3}`})
		s = testServer(t, b, nil)
		expect(t, s, tc.tool, with(tc.base, map[string]any{"body": "hi"}), false, tc.want)
		if calls = b.to(tc.key); len(calls) != 1 {
			t.Errorf("%s: plain calls = %d", tc.tool, len(calls))
		} else {
			for _, k := range []string{"blocks", "cards"} {
				if _, has := calls[0].body[k]; has {
					t.Errorf("%s: plain post carries %s: %v", tc.tool, k, calls[0].body)
				}
			}
		}

		// A malformed layout fails naming the key, and nothing is posted.
		b = newBackend(t)
		s = testServer(t, b, nil)
		expect(t, s, tc.tool, with(tc.base, map[string]any{"body": "hi", "blocks": "not json"}), true, "blocks must be a JSON array of objects")
		expect(t, s, tc.tool, with(tc.base, map[string]any{"body": "hi", "cards": float64(1)}), true, "cards must be a JSON array of objects")
		if len(b.calls) != 0 {
			t.Errorf("%s: a malformed layout reached the backend", tc.tool)
		}
	}
}

func TestUpdateMessage(t *testing.T) {
	const path = "PATCH /api/v1/agent/run/messages/m1"
	runRest(t, []restCase{
		{"update_message", map[string]any{"body": "hi"}, "", ok200, true, "update_message requires messageID and a body, blocks or cards"},
		{"update_message", map[string]any{"messageID": "m1", "body": " \n\n "}, "", ok200, true, "update_message requires messageID and a body, blocks or cards"},
		{"update_message", map[string]any{"messageID": "m1", "blocks": []any{}, "cards": ""}, "", ok200, true, "update_message requires messageID and a body, blocks or cards"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x", "cards": "{"}, "", ok200, true, "cards must be a JSON array of objects"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x", "blocks": 7.0}, "", ok200, true, "blocks must be a JSON array of objects"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x"}, path, answer{403, `{}`}, true, "not permitted"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x"}, path, answer{404, `{"message":"not your message"}`}, true, "failed: not your message"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x"}, path, answer{409, `{"error":"run_closed","message":"closed"}`}, true, "run is closed"},
		{"update_message", map[string]any{"messageID": "m1", "body": "x"}, path, ok200, false,
			"updated (messageID=m1). It stays your reply and its report: finish in it; no follow-up post that repeats or summarises it."},
	})

	// Markers are stripped from every id, the body's blank runs collapse,
	// and blocks and cards ride along.
	b := newBackend(t)
	s := testServer(t, b, nil)
	card := map[string]any{"title": "Build", "color": "good"}
	expect(t, s, "update_message", map[string]any{
		"messageID": "[m:m1]", "body": "a\n\n\n\nb", "cards": []any{card}, "blocks": `[{"type":"divider"}]`,
		"channelID": "[ch:c1]", "userID": " u:u2 ",
	}, false, "updated (messageID=m1)")
	calls := b.to(path)
	if len(calls) != 1 {
		t.Fatalf("calls = %d", len(calls))
	}
	want := map[string]any{
		"body": "a\n\nb", "cards": []any{card}, "blocks": []any{map[string]any{"type": "divider"}},
		"channelID": "c1", "userID": "u2",
	}
	if !reflect.DeepEqual(calls[0].body, want) {
		t.Errorf("payload = %v, want %v", calls[0].body, want)
	}

	// A layout alone updates; channelID and userID stay out unless given.
	b = newBackend(t)
	s = testServer(t, b, nil)
	expect(t, s, "update_message", map[string]any{"messageID": "m:m1", "cards": []any{card}}, false, "updated (messageID=m1)")
	calls = b.to(path)
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].body, map[string]any{"body": "", "cards": []any{card}}) {
		t.Errorf("layout-only payload = %v", calls)
	}

	// The id is escaped into the path, never trusted as a path segment.
	var escaped string
	raw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escaped = r.Method + " " + r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(raw.Close)
	s = testServer(t, newBackend(t), func(e *Env) { e.BaseURL = raw.URL })
	expect(t, s, "update_message", map[string]any{"messageID": "a/b", "body": "x"}, false, "updated (messageID=a/b)")
	if escaped != "PATCH /api/v1/agent/run/messages/a%2Fb" {
		t.Errorf("escaped call = %q", escaped)
	}
}

// tools.json declares update_message and the cards argument on every
// posting tool with the schema shape the backend expects.
func TestToolsJSONDeclaresCardsAndUpdateMessage(t *testing.T) {
	type prop struct {
		Type     string         `json:"type"`
		Items    map[string]any `json:"items"`
		MaxItems int            `json:"maxItems"`
	}
	type schema struct {
		Properties map[string]prop `json:"properties"`
		Required   []string        `json:"required"`
	}
	byName := map[string]schema{}
	for _, tl := range allTools {
		var sc schema
		if err := json.Unmarshal(tl.InputSchema, &sc); err != nil {
			t.Fatalf("%s: %v", tl.Name, err)
		}
		byName[tl.Name] = sc
	}
	upd, ok := byName["update_message"]
	if !ok {
		t.Fatal("update_message missing from tools.json")
	}
	if !reflect.DeepEqual(upd.Required, []string{"messageID"}) {
		t.Errorf("update_message required = %v", upd.Required)
	}
	for _, k := range []string{"messageID", "body", "channelID", "userID"} {
		if upd.Properties[k].Type != "string" {
			t.Errorf("update_message.%s = %+v", k, upd.Properties[k])
		}
	}
	for _, name := range []string{"post_message", "post_to_channel", "send_dm", "notify_owner", "update_message"} {
		p := byName[name].Properties
		if c := p["cards"]; c.Type != "array" || c.Items["type"] != "object" || c.MaxItems != 10 {
			t.Errorf("%s.cards = %+v", name, c)
		}
		if bl := p["blocks"]; bl.Type != "array" || bl.Items["type"] != "object" || bl.MaxItems != 50 {
			t.Errorf("%s.blocks = %+v", name, bl)
		}
	}
}
