package ecs

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"testing"
)

type embeddedEntity struct {
	Entity
	Name string
}

type embeddedEntityJSON struct {
	Entity Entity
	Name   string
}

func (e embeddedEntity) MarshalJSONTo(encoder *jsontext.Encoder) error {
	return jsonv2.MarshalEncode(encoder, embeddedEntityJSON{Entity: e.Entity, Name: e.Name})
}

func (e *embeddedEntity) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	var value embeddedEntityJSON
	if err := jsonv2.UnmarshalDecode(decoder, &value); err != nil {
		return err
	}
	e.Entity, e.Name = value.Entity, value.Name
	return nil
}

func TestEntityJSONStreaming(t *testing.T) {
	var _ jsonv2.MarshalerTo = Entity{}
	var _ jsonv2.UnmarshalerFrom = &Entity{}

	for _, entity := range []Entity{{}, {1, 0}, {2, 3}, {^entityID(0), ^uint32(0)}} {
		expected, err := entity.MarshalJSON()
		expectNil(t, err)
		for name, marshal := range map[string]func() ([]byte, error){
			"v1": func() ([]byte, error) { return json.Marshal(entity) },
			"v2": func() ([]byte, error) { return jsonv2.Marshal(entity) },
		} {
			data, err := marshal()
			expectNil(t, err)
			if string(data) != string(expected) {
				t.Errorf("%s: got %s, want %s", name, data, expected)
			}
		}
	}

	type holder struct {
		Targets []Entity
		Parent  Entity
	}
	original := holder{Targets: []Entity{{2, 3}, {4, 5}}, Parent: Entity{6, 7}}
	data, err := json.MarshalIndent(original, "", "  ")
	expectNil(t, err)
	var decoded holder
	expectNil(t, json.Unmarshal(data, &decoded))
	expectEqual(t, original.Parent, decoded.Parent)
	expectEqual(t, original.Targets[0], decoded.Targets[0])
	expectEqual(t, original.Targets[1], decoded.Targets[1])
}

// The streaming decoder must accept and reject the same input as UnmarshalJSON.
func TestEntityJSONStreamingMatchesUnmarshalJSON(t *testing.T) {
	for _, input := range []string{
		"[2,3]", " [ 2 ,\n\t3 ] ", "[4294967295,0]",
		"null", "[]", "[1]", "[1,2,3]", "[null,1]", "[2,null]", "[-1,0]", "[-0,0]", "[1.5,0]", "[1e0,0]",
		"[0,4294967296]", "{}", "[0,true]", `["1",2]`, `"1,2"`, "[1,[2,3]]", "[[1,2],3]", "[1,2", "pft", "",
	} {
		original := Entity{9, 7}
		expected, actual := original, original
		expectedErr := expected.UnmarshalJSON([]byte(input))
		actualErr := json.Unmarshal([]byte(input), &actual)
		if (expectedErr == nil) != (actualErr == nil) || expected != actual {
			t.Errorf("%q: got %v (%v), want %v (%v)", input, actual, actualErr, expected, expectedErr)
		}
		if actualErr != nil && actual != original {
			t.Errorf("%q: receiver modified on error", input)
		}
	}
}

// Covers the documented way to serialize a type that embeds an entity.
func TestEmbeddedEntityJSON(t *testing.T) {
	original := embeddedEntity{Entity: Entity{2, 3}, Name: "player"}
	data, err := json.Marshal(original)
	expectNil(t, err)
	if string(data) != `{"Entity":[2,3],"Name":"player"}` {
		t.Fatalf("unexpected JSON %s", data)
	}
	var decoded embeddedEntity
	expectNil(t, json.Unmarshal(data, &decoded))
	expectEqual(t, original, decoded)
}

func BenchmarkEntityMarshalJSON_1000(b *testing.B) {
	entities := make([]Entity, 1000)
	for i := range entities {
		entities[i] = Entity{entityID(i), 3}
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := json.Marshal(entities); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEntityUnmarshalJSON_1000(b *testing.B) {
	entities := make([]Entity, 1000)
	for i := range entities {
		entities[i] = Entity{entityID(i), 3}
	}
	data, err := json.Marshal(entities)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := json.Unmarshal(data, &entities); err != nil {
			b.Fatal(err)
		}
	}
}
