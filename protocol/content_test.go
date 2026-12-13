package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestReadResourceResultUnmarshalBlob(t *testing.T) {
	data := []byte(`{"contents":[` +
		`{"uri":"file:///a.bin","mimeType":"application/octet-stream","blob":"AAEC"},` +
		`{"uri":"file:///a.txt","text":"hi"}]}`)
	var r ReadResourceResult
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	blob, isBlob := r.Contents[0].(*BlobResourceContents)
	if !isBlob {
		t.Fatalf("contents[0] is %T, want *BlobResourceContents", r.Contents[0])
	}
	if !bytes.Equal(blob.Blob, []byte{0, 1, 2}) || blob.URI != "file:///a.bin" {
		t.Fatalf("contents[0] = %+v", blob)
	}
	if text, ok := r.Contents[1].(*TextResourceContents); !ok || text.Text != "hi" {
		t.Fatalf("contents[1] = %#v, want text \"hi\"", r.Contents[1])
	}
}

func TestUnmarshalResourceContentsEmptyFields(t *testing.T) {
	tests := []struct {
		name     string
		fields   string
		wantBlob bool
		want     string
	}{
		{"text, no blob", `"text":"hi"`, false, "hi"},
		{"text, null blob", `"text":"hi","blob":null`, false, "hi"},
		{"text, empty blob", `"text":"hi","blob":""`, false, "hi"},
		{"empty text, no blob", `"text":""`, false, ""},
		{"empty text, null blob", `"text":"","blob":null`, false, ""},
		{"empty text, empty blob", `"text":"","blob":""`, true, ""},
		{"empty text, blob", `"text":"","blob":"AAEC"`, true, "\x00\x01\x02"},
		{"null text, no blob", `"text":null`, false, ""},
		{"null text, null blob", `"text":null,"blob":null`, true, ""},
		{"null text, empty blob", `"text":null,"blob":""`, true, ""},
		{"null text, blob", `"text":null,"blob":"AAEC"`, true, "\x00\x01\x02"},
		{"no text, no blob", `"mimeType":"text/plain"`, false, ""},
		{"no text, null blob", `"blob":null`, true, ""},
		{"no text, empty blob", `"blob":""`, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource := `{"uri":"file:///a",` + tt.fields + `}`

			var read ReadResourceResult
			if err := json.Unmarshal([]byte(`{"contents":[`+resource+`]}`), &read); err != nil {
				t.Fatalf("ReadResourceResult: %v", err)
			}
			checkResourceContents(t, "ReadResourceResult", read.Contents[0], tt.wantBlob, tt.want)

			var embedded EmbeddedResource
			if err := json.Unmarshal([]byte(`{"type":"resource","resource":`+resource+`}`), &embedded); err != nil {
				t.Fatalf("EmbeddedResource: %v", err)
			}
			checkResourceContents(t, "EmbeddedResource", embedded.Resource, tt.wantBlob, tt.want)
		})
	}
}

func checkResourceContents(t *testing.T, reader string, got ResourceContents, wantBlob bool, want string) {
	t.Helper()
	switch c := got.(type) {
	case *TextResourceContents:
		if wantBlob || c.Text != want {
			t.Errorf("%s decoded text %q, want blob %t, content %q", reader, c.Text, wantBlob, want)
		}
	case *BlobResourceContents:
		if !wantBlob || string(c.Blob) != want {
			t.Errorf("%s decoded blob %q, want blob %t, content %q", reader, c.Blob, wantBlob, want)
		}
	default:
		t.Errorf("%s decoded %T", reader, got)
	}
}

func TestCallToolResultUnmarshalContentByType(t *testing.T) {
	data := []byte(`{"content":[` +
		`{"type":"image","data":"AAEC","mimeType":"image/png"},` +
		`{"type":"audio","data":"AAEC","mimeType":"audio/wav"},` +
		`{"type":"resource_link","uri":"file:///b.txt","name":"b"},` +
		`{"type":"resource","resource":{"uri":"file:///a.bin","blob":"AAEC"}},` +
		`{"type":"text","text":"after"}]}`)
	var r CallToolResult
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got, want := len(r.Content), 5; got != want {
		t.Fatalf("got %d content blocks, want %d", got, want)
	}
	if img, ok := r.Content[0].(*ImageContent); !ok || img.MimeType != "image/png" || !bytes.Equal(img.Data, []byte{0, 1, 2}) {
		t.Fatalf("content[0] = %#v, want image", r.Content[0])
	}
	if audio, ok := r.Content[1].(*AudioContent); !ok || audio.MimeType != "audio/wav" {
		t.Fatalf("content[1] = %#v, want audio", r.Content[1])
	}
	if link, ok := r.Content[2].(*ResourceLink); !ok || link.URI != "file:///b.txt" {
		t.Fatalf("content[2] = %#v, want resource link", r.Content[2])
	}
	res, isResource := r.Content[3].(*EmbeddedResource)
	if !isResource {
		t.Fatalf("content[3] = %#v, want embedded resource", r.Content[3])
	}
	if blob, ok := res.Resource.(*BlobResourceContents); !ok || !bytes.Equal(blob.Blob, []byte{0, 1, 2}) {
		t.Fatalf("content[3].resource = %#v, want blob", res.Resource)
	}
	if text, ok := r.Content[4].(*TextContent); !ok || text.Text != "after" {
		t.Fatalf("content[4] = %#v, want text after the resource", r.Content[4])
	}
}

func TestMessageUnmarshalContentByType(t *testing.T) {
	var prompt PromptMessage
	if err := json.Unmarshal([]byte(`{"role":"user","content":{"type":"image","data":"AAEC","mimeType":"image/png"}}`), &prompt); err != nil {
		t.Fatalf("PromptMessage: %v", err)
	}
	if _, ok := prompt.Content.(*ImageContent); !ok {
		t.Fatalf("PromptMessage content is %T, want *ImageContent", prompt.Content)
	}

	var sampling SamplingMessage
	if err := json.Unmarshal([]byte(`{"role":"user","content":{"type":"audio","data":"AAEC","mimeType":"audio/wav"}}`), &sampling); err != nil {
		t.Fatalf("SamplingMessage: %v", err)
	}
	if _, ok := sampling.Content.(*AudioContent); !ok {
		t.Fatalf("SamplingMessage content is %T, want *AudioContent", sampling.Content)
	}

	var result CreateMessageResult
	data := []byte(`{"role":"assistant","model":"m","content":{"type":"image","data":"AAEC","mimeType":"image/png"}}`)
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("CreateMessageResult: %v", err)
	}
	if _, ok := result.Content.(*ImageContent); !ok {
		t.Fatalf("CreateMessageResult content is %T, want *ImageContent", result.Content)
	}

	var text PromptMessage
	if err := json.Unmarshal([]byte(`{"role":"user","content":{"type":"text","text":"hi"}}`), &text); err != nil {
		t.Fatalf("PromptMessage text: %v", err)
	}
	if c, ok := text.Content.(*TextContent); !ok || c.Text != "hi" {
		t.Fatalf("PromptMessage text content = %#v", text.Content)
	}
}
