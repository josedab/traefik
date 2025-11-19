package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRadixTree_BasicOperations(t *testing.T) {
	tree := NewRadixTree()
	require.NotNil(t, tree)
	assert.Equal(t, 0, tree.Size())
}

func TestRadixTree_Insert_And_Match(t *testing.T) {
	testCases := []struct {
		desc     string
		routes   []struct {
			path     string
			priority int
			isPrefix bool
		}
		testPath string
		wantMatch bool
	}{
		{
			desc: "single exact path",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api/users", 10, false},
			},
			testPath:  "/api/users",
			wantMatch: true,
		},
		{
			desc: "root path",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/", 1, false},
			},
			testPath:  "/",
			wantMatch: true,
		},
		{
			desc: "prefix match",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api", 10, true},
			},
			testPath:  "/api/users",
			wantMatch: true,
		},
		{
			desc: "exact path no match",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api/users", 10, false},
			},
			testPath:  "/api/products",
			wantMatch: false,
		},
		{
			desc: "multiple paths",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api/users", 10, false},
				{"/api/products", 10, false},
				{"/api/orders", 10, false},
			},
			testPath:  "/api/products",
			wantMatch: true,
		},
		{
			desc: "common prefix paths",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api/users", 10, false},
				{"/api/users/admin", 15, false},
			},
			testPath:  "/api/users/admin",
			wantMatch: true,
		},
		{
			desc: "prefix vs exact - prefer higher priority",
			routes: []struct {
				path     string
				priority int
				isPrefix bool
			}{
				{"/api", 5, true},
				{"/api/users", 10, false},
			},
			testPath:  "/api/users",
			wantMatch: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			tree := NewRadixTree()

			for i, route := range tc.routes {
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
				tree.Insert(route.path, handler, route.priority, route.isPrefix)
				assert.Equal(t, i+1, tree.Size(), "Tree size after insert %d", i+1)
			}

			handler, _ := tree.Match(tc.testPath)
			if tc.wantMatch {
				assert.NotNil(t, handler, "Expected match for path %s", tc.testPath)
			} else {
				assert.Nil(t, handler, "Expected no match for path %s", tc.testPath)
			}
		})
	}
}

func TestRadixTree_Priority(t *testing.T) {
	tree := NewRadixTree()

	// Lower priority route
	handler1 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("low"))
	})

	// Higher priority route
	handler2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("high"))
	})

	// Insert lower priority first
	tree.Insert("/api", 5, handler1, true)
	// Insert higher priority second
	tree.Insert("/api/users", 10, handler2, false)

	// Match should return the higher priority exact match
	handler, _, priority := tree.MatchWithPriority("/api/users")
	require.NotNil(t, handler)
	assert.Equal(t, 10, priority)

	// For /api/other, should match the prefix route
	handler, _, priority = tree.MatchWithPriority("/api/other")
	require.NotNil(t, handler)
	assert.Equal(t, 5, priority)
}

func TestRadixTree_PrefixMatching(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tree.Insert("/static", 10, handler, true)

	testCases := []struct {
		path      string
		wantMatch bool
	}{
		{"/static", true},
		{"/static/", true},
		{"/static/css", true},
		{"/static/css/main.css", true},
		{"/staticfiles", true}, // This is a prefix match behavior
		{"/api", false},
		{"/", false},
	}

	for _, tc := range testCases {
		handler, _ := tree.Match(tc.path)
		if tc.wantMatch {
			assert.NotNil(t, handler, "Expected match for path %s", tc.path)
		} else {
			assert.Nil(t, handler, "Expected no match for path %s", tc.path)
		}
	}
}

func TestRadixTree_CommonPrefixSplitting(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Insert paths that share common prefixes
	tree.Insert("/api/users", 10, handler, false)
	tree.Insert("/api/products", 10, handler, false)
	tree.Insert("/api/orders", 10, handler, false)
	tree.Insert("/api", 5, handler, false)
	tree.Insert("/admin", 10, handler, false)

	assert.Equal(t, 5, tree.Size())

	// All should match
	for _, path := range []string{"/api/users", "/api/products", "/api/orders", "/api", "/admin"} {
		handler, _ := tree.Match(path)
		assert.NotNil(t, handler, "Expected match for path %s", path)
	}

	// These should not match
	for _, path := range []string{"/api/customers", "/api/users/admin", "/adm"} {
		handler, _ := tree.Match(path)
		assert.Nil(t, handler, "Expected no match for path %s", path)
	}
}

func TestRadixTree_EmptyTree(t *testing.T) {
	tree := NewRadixTree()

	handler, params := tree.Match("/any/path")
	assert.Nil(t, handler)
	assert.Nil(t, params)
}

func TestRadixTree_OverwriteWithHigherPriority(t *testing.T) {
	tree := NewRadixTree()

	handler1 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("first"))
	})

	handler2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("second"))
	})

	// Insert first with lower priority
	tree.Insert("/api", 5, handler1, false)
	// Insert same path with higher priority
	tree.Insert("/api", 10, handler2, false)

	handler, _, priority := tree.MatchWithPriority("/api")
	require.NotNil(t, handler)
	assert.Equal(t, 10, priority)

	// Verify it's the second handler
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, nil)
	assert.Equal(t, "second", w.Body.String())
}

func TestRadixTree_DoNotOverwriteWithLowerPriority(t *testing.T) {
	tree := NewRadixTree()

	handler1 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("first"))
	})

	handler2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("second"))
	})

	// Insert first with higher priority
	tree.Insert("/api", 10, handler1, false)
	// Insert same path with lower priority
	tree.Insert("/api", 5, handler2, false)

	handler, _, priority := tree.MatchWithPriority("/api")
	require.NotNil(t, handler)
	assert.Equal(t, 10, priority)

	// Verify it's the first handler
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, nil)
	assert.Equal(t, "first", w.Body.String())
}

func TestRadixTree_DeepPaths(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Insert very deep paths
	tree.Insert("/a/b/c/d/e/f/g/h/i/j", 10, handler, false)
	tree.Insert("/a/b/c/d/e/f/g/h/i", 9, handler, false)
	tree.Insert("/a/b/c", 3, handler, false)

	assert.Equal(t, 3, tree.Size())

	// Test matching at various depths
	h, _ := tree.Match("/a/b/c/d/e/f/g/h/i/j")
	assert.NotNil(t, h)

	h, _ = tree.Match("/a/b/c/d/e/f/g/h/i")
	assert.NotNil(t, h)

	h, _ = tree.Match("/a/b/c")
	assert.NotNil(t, h)

	h, _ = tree.Match("/a/b/c/d")
	assert.Nil(t, h)
}

func TestRadixTree_SpecialCharacters(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Paths with special characters
	tree.Insert("/api-v1", 10, handler, false)
	tree.Insert("/api_v2", 10, handler, false)
	tree.Insert("/api.v3", 10, handler, false)

	assert.Equal(t, 3, tree.Size())

	h, _ := tree.Match("/api-v1")
	assert.NotNil(t, h)

	h, _ = tree.Match("/api_v2")
	assert.NotNil(t, h)

	h, _ = tree.Match("/api.v3")
	assert.NotNil(t, h)
}

func TestLongestCommonPrefix(t *testing.T) {
	testCases := []struct {
		a, b     string
		expected int
	}{
		{"", "", 0},
		{"a", "", 0},
		{"", "b", 0},
		{"abc", "abc", 3},
		{"abc", "abcd", 3},
		{"abcd", "abc", 3},
		{"abc", "abd", 2},
		{"abc", "xyz", 0},
		{"/api/users", "/api/products", 5},
		{"/api", "/api/users", 4},
	}

	for _, tc := range testCases {
		result := longestCommonPrefix(tc.a, tc.b)
		assert.Equal(t, tc.expected, result, "longestCommonPrefix(%q, %q)", tc.a, tc.b)
	}
}

func TestCopyParams(t *testing.T) {
	// Test nil
	assert.Nil(t, copyParams(nil))

	// Test empty
	empty := make(map[string]string)
	copied := copyParams(empty)
	assert.NotNil(t, copied)
	assert.Equal(t, 0, len(copied))

	// Test with values
	original := map[string]string{"key": "value", "foo": "bar"}
	copied = copyParams(original)
	assert.Equal(t, original, copied)

	// Verify it's a copy, not the same reference
	copied["key"] = "modified"
	assert.Equal(t, "value", original["key"])
}

func TestRadixTree_MultiplePrefixRoutes(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Multiple overlapping prefix routes
	tree.Insert("/", 1, handler, true)
	tree.Insert("/api", 10, handler, true)
	tree.Insert("/api/v1", 20, handler, true)

	// Should match the most specific prefix with highest priority
	_, _, priority := tree.MatchWithPriority("/api/v1/users")
	assert.Equal(t, 20, priority)

	_, _, priority = tree.MatchWithPriority("/api/v2/users")
	assert.Equal(t, 10, priority)

	_, _, priority = tree.MatchWithPriority("/other")
	assert.Equal(t, 1, priority)
}

func TestRadixTree_MixedExactAndPrefix(t *testing.T) {
	tree := NewRadixTree()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Mix of exact and prefix routes
	tree.Insert("/api", 10, handler, true)        // prefix
	tree.Insert("/api/users", 20, handler, false) // exact

	// Exact match should be returned
	h, _ := tree.Match("/api/users")
	assert.NotNil(t, h)

	// Prefix match for non-exact path
	h, _ = tree.Match("/api/products")
	assert.NotNil(t, h)

	// No match for path beyond exact route
	h, _ = tree.Match("/api/users/123")
	// This should match the prefix route /api
	assert.NotNil(t, h)
}

func BenchmarkRadixTree_Insert(b *testing.B) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	paths := []string{
		"/api/users",
		"/api/products",
		"/api/orders",
		"/api/customers",
		"/admin/dashboard",
		"/admin/settings",
		"/static/css",
		"/static/js",
		"/health",
		"/metrics",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree := NewRadixTree()
		for j, path := range paths {
			tree.Insert(path, handler, j, false)
		}
	}
}

func BenchmarkRadixTree_Match(b *testing.B) {
	tree := NewRadixTree()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Insert many routes
	paths := []string{
		"/api/users",
		"/api/products",
		"/api/orders",
		"/api/customers",
		"/admin/dashboard",
		"/admin/settings",
		"/static/css",
		"/static/js",
		"/health",
		"/metrics",
	}

	for i, path := range paths {
		tree.Insert(path, handler, i, false)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree.Match(paths[i%len(paths)])
	}
}

func BenchmarkRadixTree_Match_ManyRoutes(b *testing.B) {
	tree := NewRadixTree()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Insert 1000 routes
	for i := 0; i < 1000; i++ {
		path := "/api/v1/resource" + string(rune('a'+i%26)) + "/" + string(rune('0'+i%10))
		tree.Insert(path, handler, i, false)
	}

	// Test path
	testPath := "/api/v1/resourcem/5"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree.Match(testPath)
	}
}

func BenchmarkRadixTree_Match_DeepPath(b *testing.B) {
	tree := NewRadixTree()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	tree.Insert("/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p", 1, handler, false)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree.Match("/a/b/c/d/e/f/g/h/i/j/k/l/m/n/o/p")
	}
}
