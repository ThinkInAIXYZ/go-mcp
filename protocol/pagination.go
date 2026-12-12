package protocol

import (
	"encoding/base64"
	"sort"
)

// Cursor is an opaque token used to represent a cursor for pagination.
type Cursor string

type Named interface {
	GetName() string
}

// paginationKey orders elements by name. Resources and resource templates may share a
// name, so their URI (template) is appended to keep each key unique.
func paginationKey(element Named) string {
	switch e := element.(type) {
	case *Resource:
		return e.Name + "\x00" + e.URI
	case *ResourceTemplate:
		return e.Name + "\x00" + e.URITemplate
	}
	return element.GetName()
}

func PaginationLimit[T Named](allElements []T, cursor Cursor, limit int) ([]T, Cursor, error) {
	sort.Slice(allElements, func(i, j int) bool {
		return paginationKey(allElements[i]) < paginationKey(allElements[j])
	})
	startPos := 0
	if cursor != "" {
		c, err := base64.StdEncoding.DecodeString(string(cursor))
		if err != nil {
			return nil, "", err
		}
		cString := string(c)
		startPos = sort.Search(len(allElements), func(i int) bool {
			return paginationKey(allElements[i]) > cString
		})
	}
	if limit >= len(allElements)-startPos {
		return allElements[startPos:], "", nil
	}
	endPos := startPos + limit
	lastKey := paginationKey(allElements[endPos-1])
	nextCursor := base64.StdEncoding.EncodeToString([]byte(lastKey))
	return allElements[startPos:endPos], Cursor(nextCursor), nil
}

// PaginatedRequest represents a request that supports pagination
type PaginatedRequest struct {
	Cursor Cursor `json:"cursor,omitempty"`
}

// PaginatedResult represents a response that supports pagination
type PaginatedResult struct {
	NextCursor Cursor `json:"nextCursor,omitempty"`
}
