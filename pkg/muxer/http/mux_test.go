package http

import (
	"bufio"
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/traefik/traefik/v3/pkg/middlewares/requestdecorator"
	"github.com/traefik/traefik/v3/pkg/testhelpers"
)

func TestMuxer(t *testing.T) {
	testCases := []struct {
		desc          string
		rule          string
		headers       map[string]string
		remoteAddr    string
		expected      map[string]int
		expectedError bool
	}{
		{
			desc:          "no tree",
			expectedError: true,
		},
		{
			desc:          "Rule with no matcher",
			rule:          "rulewithnotmatcher",
			expectedError: true,
		},
		{
			desc:          "Rule without quote",
			rule:          "Host(example.com)",
			expectedError: true,
		},
		{
			desc: "Host IPv4",
			rule: "Host(`127.0.0.1`)",
			expected: map[string]int{
				"http://127.0.0.1/foo": http.StatusOK,
			},
		},
		{
			desc: "Host IPv6",
			rule: "Host(`10::10`)",
			expected: map[string]int{
				"http://10::10/foo": http.StatusOK,
			},
		},
		{
			desc: "Host and PathPrefix",
			rule: "Host(`localhost`) && PathPrefix(`/css`)",
			expected: map[string]int{
				"https://localhost/css": http.StatusOK,
				"https://localhost/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with Host OR Host",
			rule: "Host(`example.com`) || Host(`example.org`)",
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.org/js":  http.StatusOK,
				"https://example.eu/html": http.StatusNotFound,
			},
		},
		{
			desc: "Rule with host OR (host AND path)",
			rule: `Host("example.com") || (Host("example.org") && Path("/css"))`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusOK,
				"https://example.org/css": http.StatusOK,
				"https://example.org/js":  http.StatusNotFound,
				"https://example.eu/css":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with host OR host AND path",
			rule: `Host("example.com") || Host("example.org") && Path("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusOK,
				"https://example.org/css": http.StatusOK,
				"https://example.org/js":  http.StatusNotFound,
				"https://example.eu/css":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with (host OR host) AND path",
			rule: `(Host("example.com") || Host("example.org")) && Path("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
				"https://example.org/css": http.StatusOK,
				"https://example.org/js":  http.StatusNotFound,
				"https://example.eu/css":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with (host AND path) OR (host AND path)",
			rule: `(Host("example.com") && Path("/js")) || ((Host("example.org")) && Path("/css"))`,
			expected: map[string]int{
				"https://example.com/css": http.StatusNotFound,
				"https://example.com/js":  http.StatusOK,
				"https://example.org/css": http.StatusOK,
				"https://example.org/js":  http.StatusNotFound,
				"https://example.eu/css":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule case UPPER",
			rule: `PATHPREFIX("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule case lower",
			rule: `pathprefix("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule case CamelCase",
			rule: `PathPrefix("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule case Title",
			rule: `Pathprefix("/css")`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with not",
			rule: `!Host("example.com")`,
			expected: map[string]int{
				"https://example.org": http.StatusOK,
				"https://example.com": http.StatusNotFound,
			},
		},
		{
			desc: "Rule with not on multiple route with or",
			rule: `!(Host("example.com") || Host("example.org"))`,
			expected: map[string]int{
				"https://example.eu/js":   http.StatusOK,
				"https://example.com/css": http.StatusNotFound,
				"https://example.org/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with not on multiple route with and",
			rule: `!(Host("example.com") && Path("/css"))`,
			expected: map[string]int{
				"https://example.com/js":  http.StatusOK,
				"https://example.eu/css":  http.StatusOK,
				"https://example.com/css": http.StatusNotFound,
			},
		},
		{
			desc: "Rule with not on multiple route with and another not",
			rule: `!(Host("example.com") && !Path("/css"))`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.org/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with not on two rule",
			rule: `!Host("example.com") || !Path("/css")`,
			expected: map[string]int{
				"https://example.com/js":  http.StatusOK,
				"https://example.org/css": http.StatusOK,
				"https://example.com/css": http.StatusNotFound,
			},
		},
		{
			desc: "Rule case with double not",
			rule: `!(!(Host("example.com") && Pathprefix("/css")))`,
			expected: map[string]int{
				"https://example.com/css": http.StatusOK,
				"https://example.com/js":  http.StatusNotFound,
				"https://example.org/css": http.StatusNotFound,
			},
		},
		{
			desc: "Rule case with not domain",
			rule: `!Host("example.com") && Pathprefix("/css")`,
			expected: map[string]int{
				"https://example.org/css": http.StatusOK,
				"https://example.org/js":  http.StatusNotFound,
				"https://example.com/css": http.StatusNotFound,
				"https://example.com/js":  http.StatusNotFound,
			},
		},
		{
			desc: "Rule with multiple host AND multiple path AND not",
			rule: `!(Host("example.com") && Path("/js"))`,
			expected: map[string]int{
				"https://example.com/js":    http.StatusNotFound,
				"https://example.com/html":  http.StatusOK,
				"https://example.org/js":    http.StatusOK,
				"https://example.com/css":   http.StatusOK,
				"https://example.org/css":   http.StatusOK,
				"https://example.org/html":  http.StatusOK,
				"https://example.eu/images": http.StatusOK,
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			parser, err := NewSyntaxParser()
			require.NoError(t, err)

			muxer := NewMuxer(parser)

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
			err = muxer.AddRoute(test.rule, "", 0, handler)
			if test.expectedError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)

			// RequestDecorator is necessary for the host rule
			reqHost := requestdecorator.New(nil)

			results := make(map[string]int)
			for calledURL := range test.expected {
				req := testhelpers.MustNewRequest(http.MethodGet, calledURL, http.NoBody)

				// Useful for the ClientIP matcher
				req.RemoteAddr = test.remoteAddr

				for key, value := range test.headers {
					req.Header.Set(key, value)
				}

				w := httptest.NewRecorder()
				reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
				results[calledURL] = w.Code
			}

			assert.Equal(t, test.expected, results)
		})
	}
}

func Test_addRoutePriority(t *testing.T) {
	type Case struct {
		xFrom    string
		rule     string
		priority int
	}

	testCases := []struct {
		desc     string
		path     string
		cases    []Case
		expected string
	}{
		{
			desc: "Higher priority on second rule",
			path: "/my",
			cases: []Case{
				{
					xFrom:    "header1",
					rule:     "PathPrefix(`/my`)",
					priority: 10,
				},
				{
					xFrom:    "header2",
					rule:     "PathPrefix(`/my`)",
					priority: 20,
				},
			},
			expected: "header2",
		},
		{
			desc: "Higher priority on first rule",
			path: "/my",
			cases: []Case{
				{
					xFrom:    "header1",
					rule:     "PathPrefix(`/my`)",
					priority: 20,
				},
				{
					xFrom:    "header2",
					rule:     "PathPrefix(`/my`)",
					priority: 10,
				},
			},
			expected: "header1",
		},
		{
			desc: "Higher priority on second rule with different rule",
			path: "/mypath",
			cases: []Case{
				{
					xFrom:    "header1",
					rule:     "PathPrefix(`/mypath`)",
					priority: 10,
				},
				{
					xFrom:    "header2",
					rule:     "PathPrefix(`/my`)",
					priority: 20,
				},
			},
			expected: "header2",
		},
		{
			desc: "Higher priority on longest rule (longest first)",
			path: "/mypath",
			cases: []Case{
				{
					xFrom: "header1",
					rule:  "PathPrefix(`/mypath`)",
				},
				{
					xFrom: "header2",
					rule:  "PathPrefix(`/my`)",
				},
			},
			expected: "header1",
		},
		{
			desc: "Higher priority on longest rule (longest second)",
			path: "/mypath",
			cases: []Case{
				{
					xFrom: "header1",
					rule:  "PathPrefix(`/my`)",
				},
				{
					xFrom: "header2",
					rule:  "PathPrefix(`/mypath`)",
				},
			},
			expected: "header2",
		},
		{
			desc: "Higher priority on longest rule (longest third)",
			path: "/mypath",
			cases: []Case{
				{
					xFrom: "header1",
					rule:  "PathPrefix(`/my`)",
				},
				{
					xFrom: "header2",
					rule:  "PathPrefix(`/mypa`)",
				},
				{
					xFrom: "header3",
					rule:  "PathPrefix(`/mypath`)",
				},
			},
			expected: "header3",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()
			parser, err := NewSyntaxParser()
			require.NoError(t, err)

			muxer := NewMuxer(parser)

			for _, route := range test.cases {
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-From", route.xFrom)
				})

				if route.priority == 0 {
					route.priority = GetRulePriority(route.rule)
				}

				err := muxer.AddRoute(route.rule, "", route.priority, handler)
				require.NoError(t, err, route.rule)
			}

			w := httptest.NewRecorder()
			req := testhelpers.MustNewRequest(http.MethodGet, test.path, http.NoBody)

			muxer.ServeHTTP(w, req)

			assert.Equal(t, test.expected, w.Header().Get("X-From"))
		})
	}
}

func TestParseDomains(t *testing.T) {
	testCases := []struct {
		description   string
		expression    string
		domain        []string
		errorExpected bool
	}{
		{
			description:   "Unknown rule",
			expression:    "Foobar(`foo.bar`,`test.bar`)",
			errorExpected: true,
		},
		{
			description: "No host rule",
			expression:  "Path(`/test`)",
		},
		{
			description: "Host rule and another rule",
			expression:  "Host(`foo.bar`) && Path(`/test`)",
			domain:      []string{"foo.bar"},
		},
		{
			description: "Host rule to trim and another rule",
			expression:  "Host(`Foo.Bar`) || Host(`bar.buz`) && Path(`/test`)",
			domain:      []string{"foo.bar", "bar.buz"},
		},
		{
			description: "Host rule to trim and another rule",
			expression:  "Host(`Foo.Bar`) && Path(`/test`)",
			domain:      []string{"foo.bar"},
		},
		{
			description: "Host rule with no domain",
			expression:  "Host() && Path(`/test`)",
		},
	}

	for _, test := range testCases {
		t.Run(test.expression, func(t *testing.T) {
			t.Parallel()

			domains, err := ParseDomains(test.expression)

			if test.errorExpected {
				require.Errorf(t, err, "unable to parse correctly the domains in the Host rule from %q", test.expression)
			} else {
				require.NoError(t, err, "%s: Error while parsing domain.", test.expression)
			}

			assert.Equal(t, test.domain, domains, "%s: Error parsing domains from expression.", test.expression)
		})
	}
}

// TestEmptyHost is a non regression test for
// https://github.com/traefik/traefik/pull/9131
func TestEmptyHost(t *testing.T) {
	testCases := []struct {
		desc     string
		request  string
		rule     string
		expected int
	}{
		{
			desc:     "HostRegexp with absolute-form URL with empty host with non-matching host header",
			request:  "GET http://@/ HTTP/1.1\r\nHost: example.com\r\n\r\n",
			rule:     "HostRegexp(`example.com`)",
			expected: http.StatusOK,
		},
		{
			desc:     "Host with absolute-form URL with empty host with non-matching host header",
			request:  "GET http://@/ HTTP/1.1\r\nHost: example.com\r\n\r\n",
			rule:     "Host(`example.com`)",
			expected: http.StatusOK,
		},
		{
			desc:     "HostRegexp with absolute-form URL with matching host header",
			request:  "GET http://example.com/ HTTP/1.1\r\nHost: example.org\r\n\r\n",
			rule:     "HostRegexp(`example.com`)",
			expected: http.StatusOK,
		},
		{
			desc:     "Host with absolute-form URL with matching host header",
			request:  "GET http://example.com/ HTTP/1.1\r\nHost: example.org\r\n\r\n",
			rule:     "Host(`example.com`)",
			expected: http.StatusOK,
		},
		{
			desc:     "HostRegexp with absolute-form URL with non-matching host header",
			request:  "GET http://example.com/ HTTP/1.1\r\nHost: example.org\r\n\r\n",
			rule:     "HostRegexp(`example.org`)",
			expected: http.StatusNotFound,
		},
		{
			desc:     "Host with absolute-form URL with non-matching host header",
			request:  "GET http://example.com/ HTTP/1.1\r\nHost: example.org\r\n\r\n",
			rule:     "Host(`example.org`)",
			expected: http.StatusNotFound,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
			parser, err := NewSyntaxParser()
			require.NoError(t, err)

			muxer := NewMuxer(parser)

			err = muxer.AddRoute(test.rule, "", 0, handler)
			require.NoError(t, err)

			// RequestDecorator is necessary for the host rule
			reqHost := requestdecorator.New(nil)

			w := httptest.NewRecorder()

			req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader([]byte(test.request))))
			require.NoError(t, err)

			reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
			assert.Equal(t, test.expected, w.Code)
		})
	}
}

func TestGetRulePriority(t *testing.T) {
	testCases := []struct {
		desc     string
		rule     string
		expected int
	}{
		{
			desc:     "simple rule",
			rule:     "Host(`example.org`)",
			expected: 19,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expected, GetRulePriority(test.rule))
		})
	}
}

func TestRoutingPath(t *testing.T) {
	tests := []struct {
		desc                string
		path                string
		expectedRoutingPath string
	}{
		{
			desc:                "unallowed percent-encoded character is decoded",
			path:                "/foo%20bar",
			expectedRoutingPath: "/foo bar",
		},
		{
			desc:                "reserved percent-encoded character is kept encoded",
			path:                "/foo%2Fbar",
			expectedRoutingPath: "/foo%2Fbar",
		},
		{
			desc:                "multiple mixed characters",
			path:                "/foo%20bar%2Fbaz%23qux",
			expectedRoutingPath: "/foo bar%2Fbaz%23qux",
		},
	}

	for _, test := range tests {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "http://foo"+test.path, http.NoBody)

			var err error
			req, err = withRoutingPath(req)
			require.NoError(t, err)

			gotRoutingPath := getRoutingPath(req)
			assert.NotNil(t, gotRoutingPath)
			assert.Equal(t, test.expectedRoutingPath, *gotRoutingPath)
		})
	}
}

func TestMuxerWithRadixTree(t *testing.T) {
	testCases := []struct {
		desc     string
		rule     string
		expected map[string]int
	}{
		{
			desc: "PathPrefix with radix tree",
			rule: "PathPrefix(`/api`)",
			expected: map[string]int{
				"https://example.com/api":       http.StatusOK,
				"https://example.com/api/users": http.StatusOK,
				"https://example.com/other":     http.StatusNotFound,
			},
		},
		{
			desc: "Path exact match with radix tree",
			rule: "Path(`/api/users`)",
			expected: map[string]int{
				"https://example.com/api/users":      http.StatusOK,
				"https://example.com/api/users/123":  http.StatusNotFound,
				"https://example.com/api":            http.StatusNotFound,
			},
		},
		{
			desc: "Host and PathPrefix with radix tree",
			rule: "Host(`example.com`) && PathPrefix(`/api`)",
			expected: map[string]int{
				"https://example.com/api":       http.StatusOK,
				"https://example.com/api/users": http.StatusOK,
				"https://example.org/api":       http.StatusNotFound,
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
			parser, err := NewSyntaxParser()
			require.NoError(t, err)

			muxer := NewMuxerWithRadixTree(parser)

			err = muxer.AddRoute(test.rule, "", 0, handler)
			require.NoError(t, err)

			// RequestDecorator is necessary for the host rule
			reqHost := requestdecorator.New(nil)

			for testURL, expectedStatus := range test.expected {
				req := testhelpers.MustNewRequest(http.MethodGet, testURL, nil)
				w := httptest.NewRecorder()

				reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
				assert.Equal(t, expectedStatus, w.Code, "unexpected status for %q", testURL)
			}
		})
	}
}

func TestMuxerWithRadixTree_FallbackToComplex(t *testing.T) {
	testCases := []struct {
		desc     string
		rule     string
		expected map[string]int
	}{
		{
			desc: "Regex falls back to linear",
			rule: "PathRegexp(`^/api/v[0-9]+`)",
			expected: map[string]int{
				"https://example.com/api/v1":    http.StatusOK,
				"https://example.com/api/v2":    http.StatusOK,
				"https://example.com/api/other": http.StatusNotFound,
			},
		},
		{
			desc: "OR condition falls back to linear",
			rule: "Path(`/api`) || Path(`/health`)",
			expected: map[string]int{
				"https://example.com/api":    http.StatusOK,
				"https://example.com/health": http.StatusOK,
				"https://example.com/other":  http.StatusNotFound,
			},
		},
		{
			desc: "Header matcher falls back to linear",
			rule: "PathPrefix(`/api`) && Header(`X-Custom`, `value`)",
			expected: map[string]int{
				"https://example.com/api":   http.StatusNotFound, // No header
				"https://example.com/other": http.StatusNotFound,
			},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
			parser, err := NewSyntaxParser()
			require.NoError(t, err)

			muxer := NewMuxerWithRadixTree(parser)

			err = muxer.AddRoute(test.rule, "", 0, handler)
			require.NoError(t, err)

			// RequestDecorator is necessary for the host rule
			reqHost := requestdecorator.New(nil)

			for testURL, expectedStatus := range test.expected {
				req := testhelpers.MustNewRequest(http.MethodGet, testURL, nil)
				w := httptest.NewRecorder()

				reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
				assert.Equal(t, expectedStatus, w.Code, "unexpected status for %q", testURL)
			}
		})
	}
}

func TestMuxerWithRadixTree_Priority(t *testing.T) {
	parser, err := NewSyntaxParser()
	require.NoError(t, err)

	muxer := NewMuxerWithRadixTree(parser)

	// Add routes with different priorities
	handler1 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("prefix"))
	})
	handler2 := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("exact"))
	})

	err = muxer.AddRoute("PathPrefix(`/api`)", "", 10, handler1)
	require.NoError(t, err)

	err = muxer.AddRoute("Path(`/api/users`)", "", 20, handler2)
	require.NoError(t, err)

	// RequestDecorator is necessary for the host rule
	reqHost := requestdecorator.New(nil)

	// Test that higher priority exact match wins
	req := testhelpers.MustNewRequest(http.MethodGet, "https://example.com/api/users", nil)
	w := httptest.NewRecorder()
	reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	assert.Equal(t, "exact", w.Body.String())

	// Test that prefix match works for other paths
	req = testhelpers.MustNewRequest(http.MethodGet, "https://example.com/api/products", nil)
	w = httptest.NewRecorder()
	reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	assert.Equal(t, "prefix", w.Body.String())
}

func TestClassifyRule(t *testing.T) {
	testCases := []struct {
		desc            string
		rule            string
		canUseRadixTree bool
		host            string
		path            string
		isPrefix        bool
	}{
		{
			desc:            "Simple path",
			rule:            "Path(`/api/users`)",
			canUseRadixTree: true,
			host:            "",
			path:            "/api/users",
			isPrefix:        false,
		},
		{
			desc:            "Simple path prefix",
			rule:            "PathPrefix(`/api`)",
			canUseRadixTree: true,
			host:            "",
			path:            "/api",
			isPrefix:        true,
		},
		{
			desc:            "Host only",
			rule:            "Host(`example.com`)",
			canUseRadixTree: true,
			host:            "example.com",
			path:            "/",
			isPrefix:        true,
		},
		{
			desc:            "Host and path",
			rule:            "Host(`example.com`) && Path(`/api`)",
			canUseRadixTree: true,
			host:            "example.com",
			path:            "/api",
			isPrefix:        false,
		},
		{
			desc:            "Host and path prefix",
			rule:            "Host(`example.com`) && PathPrefix(`/api`)",
			canUseRadixTree: true,
			host:            "example.com",
			path:            "/api",
			isPrefix:        true,
		},
		{
			desc:            "OR condition - cannot use radix",
			rule:            "Path(`/api`) || Path(`/health`)",
			canUseRadixTree: false,
		},
		{
			desc:            "NOT condition - cannot use radix",
			rule:            "!Path(`/api`)",
			canUseRadixTree: false,
		},
		{
			desc:            "Regex - cannot use radix",
			rule:            "PathRegexp(`^/api/v[0-9]+`)",
			canUseRadixTree: false,
		},
		{
			desc:            "Header matcher - cannot use radix",
			rule:            "Header(`X-Custom`, `value`)",
			canUseRadixTree: false,
		},
		{
			desc:            "Query matcher - cannot use radix",
			rule:            "Query(`key`, `value`)",
			canUseRadixTree: false,
		},
		{
			desc:            "Method matcher - cannot use radix",
			rule:            "Method(`GET`)",
			canUseRadixTree: false,
		},
		{
			desc:            "ClientIP matcher - cannot use radix",
			rule:            "ClientIP(`192.168.1.1`)",
			canUseRadixTree: false,
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			result := classifyRule(test.rule)

			assert.Equal(t, test.canUseRadixTree, result.canUseRadixTree, "canUseRadixTree mismatch")

			if test.canUseRadixTree {
				assert.Equal(t, test.host, result.host, "host mismatch")
				assert.Equal(t, test.path, result.path, "path mismatch")
				assert.Equal(t, test.isPrefix, result.isPrefix, "isPrefix mismatch")
			}
		})
	}
}

func TestExtractMatcher(t *testing.T) {
	testCases := []struct {
		desc     string
		rule     string
		matcher  string
		expected string
	}{
		{
			desc:     "Extract Host with backticks",
			rule:     "Host(`example.com`)",
			matcher:  "Host",
			expected: "example.com",
		},
		{
			desc:     "Extract Host with quotes",
			rule:     `Host("example.com")`,
			matcher:  "Host",
			expected: "example.com",
		},
		{
			desc:     "Extract Path",
			rule:     "Path(`/api/users`)",
			matcher:  "Path",
			expected: "/api/users",
		},
		{
			desc:     "Extract PathPrefix",
			rule:     "PathPrefix(`/api`)",
			matcher:  "PathPrefix",
			expected: "/api",
		},
		{
			desc:     "No match",
			rule:     "Host(`example.com`)",
			matcher:  "Path",
			expected: "",
		},
		{
			desc:     "Case insensitive",
			rule:     "host(`example.com`)",
			matcher:  "Host",
			expected: "example.com",
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			result := extractMatcher(test.rule, test.matcher)
			assert.Equal(t, test.expected, result)
		})
	}
}

// Benchmarks comparing linear vs radix tree routing

func BenchmarkMuxer_Linear_10Routes(b *testing.B) {
	benchmarkMuxerLinear(b, 10)
}

func BenchmarkMuxer_RadixTree_10Routes(b *testing.B) {
	benchmarkMuxerRadixTree(b, 10)
}

func BenchmarkMuxer_Linear_100Routes(b *testing.B) {
	benchmarkMuxerLinear(b, 100)
}

func BenchmarkMuxer_RadixTree_100Routes(b *testing.B) {
	benchmarkMuxerRadixTree(b, 100)
}

func BenchmarkMuxer_Linear_1000Routes(b *testing.B) {
	benchmarkMuxerLinear(b, 1000)
}

func BenchmarkMuxer_RadixTree_1000Routes(b *testing.B) {
	benchmarkMuxerRadixTree(b, 1000)
}

func benchmarkMuxerLinear(b *testing.B, numRoutes int) {
	parser, err := NewSyntaxParser()
	if err != nil {
		b.Fatal(err)
	}

	muxer := NewMuxer(parser)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Add routes
	for i := 0; i < numRoutes; i++ {
		rule := "PathPrefix(`/api/v1/resource" + string(rune('a'+i%26)) + "/" + string(rune('0'+i%10)) + "`)"
		err := muxer.AddRoute(rule, "", i, handler)
		if err != nil {
			b.Fatal(err)
		}
	}

	// Create a request that matches a route in the middle
	req := testhelpers.MustNewRequest(http.MethodGet, "https://example.com/api/v1/resourcem/5/data", nil)
	req, _ = withRoutingPath(req)

	reqHost := requestdecorator.New(nil)
	w := httptest.NewRecorder()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	}
}

func benchmarkMuxerRadixTree(b *testing.B, numRoutes int) {
	parser, err := NewSyntaxParser()
	if err != nil {
		b.Fatal(err)
	}

	muxer := NewMuxerWithRadixTree(parser)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Add routes
	for i := 0; i < numRoutes; i++ {
		rule := "PathPrefix(`/api/v1/resource" + string(rune('a'+i%26)) + "/" + string(rune('0'+i%10)) + "`)"
		err := muxer.AddRoute(rule, "", i, handler)
		if err != nil {
			b.Fatal(err)
		}
	}

	// Create a request that matches a route in the middle
	req := testhelpers.MustNewRequest(http.MethodGet, "https://example.com/api/v1/resourcem/5/data", nil)
	req, _ = withRoutingPath(req)

	reqHost := requestdecorator.New(nil)
	w := httptest.NewRecorder()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	}
}

func BenchmarkMuxer_Linear_WorstCase(b *testing.B) {
	// Worst case: request matches last route
	parser, err := NewSyntaxParser()
	if err != nil {
		b.Fatal(err)
	}

	muxer := NewMuxer(parser)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Add 1000 routes
	for i := 0; i < 1000; i++ {
		rule := "PathPrefix(`/api/v1/resource" + string(rune('a'+i%26)) + "/" + string(rune('0'+i%10)) + "`)"
		err := muxer.AddRoute(rule, "", i, handler)
		if err != nil {
			b.Fatal(err)
		}
	}

	// Request that won't match anything (worst case for linear)
	req := testhelpers.MustNewRequest(http.MethodGet, "https://example.com/other/path", nil)
	req, _ = withRoutingPath(req)

	reqHost := requestdecorator.New(nil)
	w := httptest.NewRecorder()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	}
}

func BenchmarkMuxer_RadixTree_WorstCase(b *testing.B) {
	// Worst case: request doesn't match anything
	parser, err := NewSyntaxParser()
	if err != nil {
		b.Fatal(err)
	}

	muxer := NewMuxerWithRadixTree(parser)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// Add 1000 routes
	for i := 0; i < 1000; i++ {
		rule := "PathPrefix(`/api/v1/resource" + string(rune('a'+i%26)) + "/" + string(rune('0'+i%10)) + "`)"
		err := muxer.AddRoute(rule, "", i, handler)
		if err != nil {
			b.Fatal(err)
		}
	}

	// Request that won't match anything
	req := testhelpers.MustNewRequest(http.MethodGet, "https://example.com/other/path", nil)
	req, _ = withRoutingPath(req)

	reqHost := requestdecorator.New(nil)
	w := httptest.NewRecorder()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reqHost.ServeHTTP(w, req, muxer.ServeHTTP)
	}
}
