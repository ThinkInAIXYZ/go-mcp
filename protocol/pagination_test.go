package protocol

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"sort"
	"testing"
)

func BenchmarkPaginationLimitForReflect(b *testing.B) {
	list := getTools(10000)
	for i := 0; i < b.N; i++ {
		_, _, _ = PaginationLimitForReflect[*Tool](list, "dG9vbDMz", 10)
	}
}

func BenchmarkPaginationLimitForTool(b *testing.B) {
	list := getTools(10000)
	for i := 0; i < b.N; i++ {
		_, _, _ = PaginationLimitForTool(list, "dG9vbDMz", 10)
	}
}

func BenchmarkPaginationLimit(b *testing.B) {
	list := getTools(10000)
	for i := 0; i < b.N; i++ {
		_, _, _ = PaginationLimit(list, "dG9vbDMz", 10)
	}
}

func getTools(length int) []*Tool {
	list := make([]*Tool, 0, 10000)
	for i := 0; i < length; i++ {
		list = append(list, &Tool{
			Name:        fmt.Sprintf("tool%d", i),
			Description: fmt.Sprintf("tool%d", i),
		})
	}
	return list
}

func PaginationLimitForTool(allElements []*Tool, cursor Cursor, limit int) ([]*Tool, Cursor, error) {
	startPos := 0
	if cursor != "" {
		c, err := base64.StdEncoding.DecodeString(string(cursor))
		if err != nil {
			return nil, "", err
		}
		cString := string(c)
		startPos = sort.Search(len(allElements), func(i int) bool {
			nc := allElements[i].Name
			return nc > cString
		})
	}
	endPos := len(allElements)
	if len(allElements) > startPos+limit {
		endPos = startPos + limit
	}
	elementsToReturn := allElements[startPos:endPos]
	// set the next cursor
	nextCursor := func() Cursor {
		if len(elementsToReturn) < limit {
			return ""
		}
		element := elementsToReturn[len(elementsToReturn)-1]
		nc := element.Name
		toString := base64.StdEncoding.EncodeToString([]byte(nc))
		return Cursor(toString)
	}()
	return elementsToReturn, nextCursor, nil
}

func PaginationLimitForReflect[T any](allElements []T, cursor Cursor, limit int) ([]T, Cursor, error) {
	startPos := 0
	if cursor != "" {
		c, err := base64.StdEncoding.DecodeString(string(cursor))
		if err != nil {
			return nil, "", err
		}
		cString := string(c)
		startPos = sort.Search(len(allElements), func(i int) bool {
			val := reflect.ValueOf(allElements[i])
			var nc string
			if val.Kind() == reflect.Ptr {
				val = val.Elem()
			}
			nc = val.FieldByName("Name").String()
			return nc > cString
		})
	}
	endPos := len(allElements)
	if len(allElements) > startPos+limit {
		endPos = startPos + limit
	}
	elementsToReturn := allElements[startPos:endPos]
	// set the next cursor
	nextCursor := func() Cursor {
		if len(elementsToReturn) < limit {
			return ""
		}
		element := elementsToReturn[len(elementsToReturn)-1]
		val := reflect.ValueOf(element)
		var nc string
		if val.Kind() == reflect.Ptr {
			val = val.Elem()
		}
		nc = val.FieldByName("Name").String()
		toString := base64.StdEncoding.EncodeToString([]byte(nc))
		return Cursor(toString)
	}()
	return elementsToReturn, nextCursor, nil
}

func listAllPages[T Named](t *testing.T, all []T, limit int) []T {
	t.Helper()
	var listed []T
	var cursor Cursor
	for page := 0; page <= len(all); page++ {
		got, next, err := PaginationLimit(all, cursor, limit)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		listed = append(listed, got...)
		if next == "" {
			return listed
		}
		cursor = next
	}
	t.Fatalf("no final page after %d pages", len(all)+1)
	return nil
}

func TestPaginationLimitResourcesSharingName(t *testing.T) {
	cases := []struct {
		name      string
		resources []*Resource
	}{
		{"same name", []*Resource{
			{Name: "README.md", URI: "file:///b/README.md"},
			{Name: "README.md", URI: "file:///a/README.md"},
			{Name: "main.go", URI: "file:///a/main.go"},
		}},
		{"empty name", []*Resource{
			{Name: "", URI: "file:///c"},
			{Name: "", URI: "file:///d"},
			{Name: "main.go", URI: "file:///a/main.go"},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen := map[string]bool{}
			for _, r := range listAllPages(t, tc.resources, 1) {
				seen[r.URI] = true
			}
			if len(seen) != len(tc.resources) {
				t.Fatalf("listed %d of %d resources: %v", len(seen), len(tc.resources), seen)
			}
		})
	}

	t.Run("templates", func(t *testing.T) {
		templates := []*ResourceTemplate{
			{Name: "file", URITemplate: "file:///a/{path}"},
			{Name: "file", URITemplate: "file:///b/{path}"},
		}
		seen := map[string]bool{}
		for _, tmpl := range listAllPages(t, templates, 1) {
			seen[tmpl.URITemplate] = true
		}
		if len(seen) != len(templates) {
			t.Fatalf("listed %d of %d templates: %v", len(seen), len(templates), seen)
		}
	})
}
