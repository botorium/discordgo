package discordgo

import (
	"encoding/json"
	"reflect"
	"testing"
)

// A modal submit carrying the three modal-only choice components, each in a Label.
const modalChoiceSubmit = `{
	"id": "1",
	"application_id": "2",
	"type": 5,
	"token": "t",
	"version": 1,
	"data": {
		"custom_id": "form",
		"components": [
			{"type": 18, "id": 1, "component": {"type": 21, "id": 2, "custom_id": "class", "value": "warrior"}},
			{"type": 18, "id": 3, "component": {"type": 21, "id": 4, "custom_id": "optional_class", "value": null}},
			{"type": 18, "id": 5, "component": {"type": 22, "id": 6, "custom_id": "events", "values": ["a", "c"]}},
			{"type": 18, "id": 7, "component": {"type": 22, "id": 8, "custom_id": "no_events", "values": []}},
			{"type": 18, "id": 9, "component": {"type": 23, "id": 10, "custom_id": "agree", "value": true}},
			{"type": 18, "id": 11, "component": {"type": 23, "id": 12, "custom_id": "subscribe", "value": false}}
		]
	}
}`

func TestModalSubmit_ChoiceComponents(t *testing.T) {
	var i Interaction
	if err := json.Unmarshal([]byte(modalChoiceSubmit), &i); err != nil {
		t.Fatalf("unmarshal modal submit: %v", err)
	}
	data := i.ModalSubmitData()
	if len(data.Components) != 6 {
		t.Fatalf("got %d components, want 6", len(data.Components))
	}

	child := func(n int) MessageComponent {
		t.Helper()
		label, ok := data.Components[n].(*Label)
		if !ok {
			t.Fatalf("component %d is %T, want *Label", n, data.Components[n])
		}
		return label.Component
	}

	warrior := "warrior"
	want := []MessageComponent{
		&RadioGroup{ID: 2, CustomID: "class", Value: &warrior},
		&RadioGroup{ID: 4, CustomID: "optional_class"},
		&CheckboxGroup{ID: 6, CustomID: "events", Values: []string{"a", "c"}},
		&CheckboxGroup{ID: 8, CustomID: "no_events", Values: []string{}},
		&Checkbox{ID: 10, CustomID: "agree", Value: true},
		&Checkbox{ID: 12, CustomID: "subscribe"},
	}
	for n, w := range want {
		if got := child(n); !reflect.DeepEqual(got, w) {
			t.Errorf("component %d = %#v, want %#v", n, got, w)
		}
	}
}

// A received modal submit survives ModalSubmitInteractionData's marshal and
// unmarshal. Nothing chosen (null, [], false) comes back without the key and
// still reads as nothing chosen; Values turns from empty to nil.
func TestModalSubmit_ChoiceComponentsRoundTrip(t *testing.T) {
	var i Interaction
	if err := json.Unmarshal([]byte(modalChoiceSubmit), &i); err != nil {
		t.Fatalf("unmarshal modal submit: %v", err)
	}
	b, err := json.Marshal(i.ModalSubmitData())
	if err != nil {
		t.Fatalf("marshal modal submit data: %v", err)
	}
	var data ModalSubmitInteractionData
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}

	warrior := "warrior"
	want := []MessageComponent{
		&RadioGroup{ID: 2, CustomID: "class", Value: &warrior},
		&RadioGroup{ID: 4, CustomID: "optional_class"},
		&CheckboxGroup{ID: 6, CustomID: "events", Values: []string{"a", "c"}},
		&CheckboxGroup{ID: 8, CustomID: "no_events"},
		&Checkbox{ID: 10, CustomID: "agree", Value: true},
		&Checkbox{ID: 12, CustomID: "subscribe"},
	}
	if len(data.Components) != len(want) {
		t.Fatalf("got %d components, want %d", len(data.Components), len(want))
	}
	for n, w := range want {
		label, ok := data.Components[n].(*Label)
		if !ok {
			t.Fatalf("component %d is %T, want *Label", n, data.Components[n])
		}
		if !reflect.DeepEqual(label.Component, w) {
			t.Errorf("component %d = %#v, want %#v", n, label.Component, w)
		}
	}
}

func TestChoiceComponents_Marshal(t *testing.T) {
	optional := false
	minValues := 0
	tests := []struct {
		name string
		c    MessageComponent
		want string
	}{
		{
			name: "radio group",
			c: RadioGroup{CustomID: "class", Required: &optional, Options: []RadioGroupOption{
				{Value: "w", Label: "Warrior", Description: "Melee", Default: true},
				{Value: "m", Label: "Mage"},
			}},
			want: `{"custom_id":"class","options":[{"value":"w","label":"Warrior","description":"Melee","default":true},{"value":"m","label":"Mage"}],"required":false,"type":21}`,
		},
		{
			name: "checkbox group",
			c: CheckboxGroup{CustomID: "events", MinValues: &minValues, MaxValues: 2, Required: &optional, Options: []CheckboxGroupOption{
				{Value: "a", Label: "A"},
			}},
			want: `{"custom_id":"events","options":[{"value":"a","label":"A"}],"min_values":0,"max_values":2,"required":false,"type":22}`,
		},
		{
			name: "checkbox group with Discord defaults",
			c:    CheckboxGroup{CustomID: "events", Options: []CheckboxGroupOption{{Value: "a", Label: "A"}}},
			want: `{"custom_id":"events","options":[{"value":"a","label":"A"}],"type":22}`,
		},
		{
			name: "checkbox",
			c:    Checkbox{CustomID: "agree", Default: true},
			want: `{"custom_id":"agree","default":true,"type":23}`,
		},
		{
			name: "inside label",
			c:    Label{Label: "Pick", Component: Checkbox{CustomID: "agree"}},
			want: `{"label":"Pick","component":{"custom_id":"agree","type":23},"type":18}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.c)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

// A component round-trips through MessageComponentFromJSON with its type.
func TestChoiceComponents_RoundTrip(t *testing.T) {
	warrior := "warrior"
	for _, c := range []MessageComponent{
		&RadioGroup{CustomID: "class", Value: &warrior},
		&CheckboxGroup{CustomID: "events", Values: []string{"a"}},
		&Checkbox{CustomID: "agree", Value: true},
	} {
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("marshal %T: %v", c, err)
		}
		got, err := MessageComponentFromJSON(b)
		if err != nil {
			t.Fatalf("unmarshal %s: %v", b, err)
		}
		if !reflect.DeepEqual(got, c) {
			t.Errorf("round trip of %s = %#v, want %#v", b, got, c)
		}
	}
}
