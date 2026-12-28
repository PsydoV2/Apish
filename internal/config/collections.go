package config

import (
	"cmp"
	"slices"
	"strings"
)

const collectionsFile = "collections.json"

// DefaultCollection is used when a request is saved without a collection name.
const DefaultCollection = "default"

// Auth describes the authentication of a saved request. Secret is only ever
// filled with a {{variable}} reference, never with a literal secret.
type Auth struct {
	Kind   string `json:"kind"`             // bearer, basic or apikey
	Name   string `json:"name,omitempty"`   // user or header name
	Secret string `json:"secret,omitempty"` // token, password or key
}

// SavedRequest is a named request inside a collection.
type SavedRequest struct {
	Collection string       `json:"collection"`
	Name       string       `json:"name"`
	Request    HistoryEntry `json:"request"`
	Auth       *Auth        `json:"auth,omitempty"`
}

// Path returns "collection/name".
func (r SavedRequest) Path() string { return r.Collection + "/" + r.Name }

// Collections holds all saved requests, sorted by collection and name.
type Collections struct {
	Requests []SavedRequest `json:"requests"`
}

// SplitPath splits "collection/name". Without a slash the default collection is used.
func SplitPath(path string) (collection, name string) {
	collection, name, found := strings.Cut(path, "/")
	if !found {
		collection, name = "", path
	}
	collection, name = strings.TrimSpace(collection), strings.TrimSpace(name)
	if collection == "" {
		collection = DefaultCollection
	}
	return collection, name
}

// Index returns the position of the request with the given path, or -1.
func (c Collections) Index(path string) int {
	return slices.IndexFunc(c.Requests, func(r SavedRequest) bool { return r.Path() == path })
}

// Put returns the collections with req added, replacing one with the same path.
func (c Collections) Put(req SavedRequest) Collections {
	reqs := slices.Clone(c.Requests)
	if i := c.Index(req.Path()); i >= 0 {
		reqs[i] = req
	} else {
		reqs = append(reqs, req)
	}
	sortRequests(reqs)
	return Collections{Requests: reqs}
}

// Delete returns the collections without request i.
func (c Collections) Delete(i int) Collections {
	if i < 0 || i >= len(c.Requests) {
		return c
	}
	return Collections{Requests: slices.Delete(slices.Clone(c.Requests), i, i+1)}
}

func sortRequests(reqs []SavedRequest) {
	slices.SortStableFunc(reqs, func(a, b SavedRequest) int {
		return cmp.Or(cmp.Compare(a.Collection, b.Collection), cmp.Compare(a.Name, b.Name))
	})
}

// LoadCollections reads the saved requests. There are none on first start.
func LoadCollections() (Collections, error) {
	var c Collections
	if err := load(collectionsFile, &c); err != nil {
		return Collections{}, err
	}
	sortRequests(c.Requests)
	return c, nil
}

// CollectionsWriter snapshots c and returns a function that saves it.
func CollectionsWriter(c Collections) func() error { return writer(collectionsFile, c) }
