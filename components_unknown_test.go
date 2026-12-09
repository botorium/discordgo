package discordgo

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// A user message sharing a Discord Checkpoint card: component type 20, which
// Discord does not document for bots. Shape follows the community docs at
// https://docs.discord.food/resources/components; the values are made up.
const checkpointCardMessage = `{
	"id": "100",
	"channel_id": "200",
	"guild_id": "300",
	"type": 0,
	"content": "",
	"author": {"id": "400", "username": "someone"},
	"components": [
		{"type": 20, "id": 1, "checkpoint_data": {"version": 2, "card_id": "abc", "power_level": 42, "num_messages_sent": 1234}}
	]
}`

func TestUnknownComponent_MessageCreateDecodes(t *testing.T) {
	var m MessageCreate
	if err := json.Unmarshal([]byte(checkpointCardMessage), &m); err != nil {
		t.Fatalf("unmarshal MESSAGE_CREATE: %v", err)
	}
	if m.Message == nil || m.ID != "100" || m.ChannelID != "200" || m.GuildID != "300" {
		t.Fatalf("message fields not decoded: %#v", m.Message)
	}
	if m.Author == nil || m.Author.ID != "400" {
		t.Fatalf("author not decoded: %#v", m.Author)
	}
	if len(m.Components) != 1 {
		t.Fatalf("got %d components, want 1", len(m.Components))
	}
	u, ok := m.Components[0].(*UnknownComponent)
	if !ok {
		t.Fatalf("component is %T, want *UnknownComponent", m.Components[0])
	}
	if u.Type() != 20 {
		t.Errorf("Type() = %d, want 20", u.Type())
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(u.Raw, &raw); err != nil {
		t.Fatalf("Raw is not valid JSON: %v", err)
	}
	if _, ok := raw["checkpoint_data"]; !ok {
		t.Errorf("Raw lost checkpoint_data: %s", u.Raw)
	}
}

func TestUnknownComponent_MessageUpdateDecodes(t *testing.T) {
	var m MessageUpdate
	if err := json.Unmarshal([]byte(checkpointCardMessage), &m); err != nil {
		t.Fatalf("unmarshal MESSAGE_UPDATE: %v", err)
	}
	if m.Message == nil || m.ID != "100" || m.Author == nil {
		t.Fatalf("message fields not decoded: %#v", m.Message)
	}
}

// Unknown types nested in every container that decodes children must not fail
// the enclosing component either.
func TestUnknownComponent_Nested(t *testing.T) {
	const msg = `{
		"id": "1",
		"components": [
			{"type": 1, "components": [{"type": 99, "x": 1}]},
			{"type": 17, "components": [{"type": 98}]},
			{"type": 9, "components": [{"type": 10, "content": "hi"}], "accessory": {"type": 97}},
			{"type": 18, "label": "l", "component": {"type": 96}}
		]
	}`
	var m Message
	if err := json.Unmarshal([]byte(msg), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []ComponentType{99, 98, 97, 96}
	nested := []MessageComponent{
		m.Components[0].(*ActionsRow).Components[0],
		m.Components[1].(*Container).Components[0],
		m.Components[2].(*Section).Accessory,
		m.Components[3].(*Label).Component,
	}
	for i, c := range nested {
		u, ok := c.(*UnknownComponent)
		if !ok {
			t.Errorf("nested %d is %T, want *UnknownComponent", i, c)
			continue
		}
		if u.Type() != want[i] || len(u.Raw) == 0 {
			t.Errorf("nested %d = type %d raw %s, want type %d", i, u.Type(), u.Raw, want[i])
		}
	}
	if _, ok := m.Components[2].(*Section).Components[0].(*TextDisplay); !ok {
		t.Errorf("known sibling decoded as %T, want *TextDisplay", m.Components[2].(*Section).Components[0])
	}
}

// Re-marshaling a received MESSAGE_CREATE (as a gateway forwarding events
// does) keeps unknown components' JSON, top-level and nested, and decoding
// that again gives the same.
func TestUnknownComponent_RoundTrip(t *testing.T) {
	const src = `{
		"id": "100",
		"author": {"id": "400"},
		"components": [
			{"type": 20, "id": 1, "checkpoint_data": {"card_id": "abc", "big": 12345678901234567890123}},
			{"type": 1, "components": [{"type": 99, "x": "a<b"}]}
		]
	}`
	var m MessageCreate
	if err := json.Unmarshal([]byte(src), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	b, err := json.Marshal(&m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var again MessageCreate
	if err := json.Unmarshal(b, &again); err != nil {
		t.Fatalf("unmarshal again: %v", err)
	}
	if again.Author == nil || again.Author.ID != "400" {
		t.Fatalf("author lost: %#v", again.Author)
	}
	pairs := [][2]MessageComponent{
		{m.Components[0], again.Components[0]},
		{m.Components[1].(*ActionsRow).Components[0], again.Components[1].(*ActionsRow).Components[0]},
	}
	for i, p := range pairs {
		first, second := p[0].(*UnknownComponent), p[1].(*UnknownComponent)
		if second.ComponentType != first.ComponentType || !jsonEqual(t, first.Raw, second.Raw) {
			t.Errorf("pair %d: round trip changed component: %s -> %s", i, first.Raw, second.Raw)
		}
	}
	if !bytes.Contains(again.Components[0].(*UnknownComponent).Raw, []byte("12345678901234567890123")) {
		t.Errorf("large number not kept verbatim: %s", again.Components[0].(*UnknownComponent).Raw)
	}
}

func TestUnknownComponent_ModalSubmit(t *testing.T) {
	const src = `{"id": "1", "type": 5, "token": "t", "data": {"custom_id": "form",
		"components": [{"type": 18, "id": 1, "component": {"type": 99, "id": 2, "custom_id": "new"}}]}}`
	var i Interaction
	if err := json.Unmarshal([]byte(src), &i); err != nil {
		t.Fatalf("unmarshal modal submit: %v", err)
	}
	c := i.ModalSubmitData().Components[0].(*Label).Component
	if u, ok := c.(*UnknownComponent); !ok || u.Type() != 99 {
		t.Fatalf("label child = %#v, want *UnknownComponent type 99", c)
	}
}

// The fallback covers new types only: malformed components still fail, as
// they did before it existed.
func TestUnknownComponent_MalformedStillFails(t *testing.T) {
	for name, src := range map[string]string{
		"null element":          `{"id": "1", "components": [null]}`,
		"missing type":          `{"id": "1", "components": [{"foo": 1}]}`,
		"null accessory":        `{"id": "1", "components": [{"type": 9, "components": [], "accessory": null}]}`,
		"known type, bad field": `{"id": "1", "components": [{"type": 2, "style": "x"}]}`,
	} {
		var m Message
		if err := json.Unmarshal([]byte(src), &m); err == nil {
			t.Errorf("%s: decoded without error: %#v", name, m.Components)
		}
	}
}

func TestUnknownComponent_FromJSON(t *testing.T) {
	src := []byte(`{"type": 20, "id": 5}`)
	c, err := MessageComponentFromJSON(src)
	if err != nil {
		t.Fatalf("MessageComponentFromJSON: %v", err)
	}
	u, ok := c.(*UnknownComponent)
	if !ok || u.Type() != 20 || !bytes.Equal(u.Raw, src) {
		t.Fatalf("got %#v", c)
	}
	// Raw must not alias the caller's buffer.
	src[1] = 'X'
	if u.Raw[1] == 'X' {
		t.Error("Raw aliases the input buffer")
	}

	if _, err := MessageComponentFromJSON([]byte(`{"type": "x"}`)); err == nil {
		t.Error("malformed type decoded without error")
	}
}

func TestUnknownComponent_MarshalWithoutRaw(t *testing.T) {
	b, err := json.Marshal(UnknownComponent{ComponentType: 20})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(b) != `{"type":20}` {
		t.Errorf("got %s", b)
	}
}

func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y interface{}
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("decode %s: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}
