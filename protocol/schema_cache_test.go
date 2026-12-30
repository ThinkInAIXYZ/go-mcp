package protocol

import (
	"encoding/json"
	"testing"
)

// searchArgs and deleteArgs each declare their own type named request.
func searchArgs() (named, anonymous any) {
	type request struct {
		Query string `json:"query"`
	}
	return &request{}, &struct {
		Item request `json:"item"`
	}{}
}

func deleteArgs() (named, anonymous any) {
	type request struct {
		ID int `json:"id"`
	}
	return &request{}, &struct {
		Item request `json:"item"`
	}{}
}

func TestNewToolTypesWithTheSameName(t *testing.T) {
	searchNamed, searchAnonymous := searchArgs()
	deleteNamed, deleteAnonymous := deleteArgs()

	for _, tt := range []struct {
		name          string
		first, second any
		want, args    string
	}{
		{
			"local types", searchNamed, deleteNamed,
			`{"id":{"type":"integer"}}`,
			`{"id":1}`,
		},
		{
			"anonymous structs with a local type", searchAnonymous, deleteAnonymous,
			`{"item":{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}}`,
			`{"item":{"id":1}}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewTool("search", "", tt.first); err != nil {
				t.Fatalf("NewTool() error = %v", err)
			}
			tool, err := NewTool("delete", "", tt.second)
			if err != nil {
				t.Fatalf("NewTool() error = %v", err)
			}

			got, err := json.Marshal(tool.InputSchema.Properties)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("second tool has properties %s, want %s", got, tt.want)
			}
			if err := VerifyAndUnmarshal([]byte(tt.args), tt.second); err != nil {
				t.Errorf("VerifyAndUnmarshal(%s) error = %v", tt.args, err)
			}
		})
	}
}
