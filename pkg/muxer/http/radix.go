package http

import (
	"net/http"
	"strings"
)

// RadixTree is a radix tree (compact prefix tree) for fast route matching.
// It provides O(log n) route matching instead of O(n) linear scanning.
type RadixTree struct {
	root *radixNode
}

// radixNode represents a node in the radix tree.
type radixNode struct {
	// path is the path segment for this node
	path string
	// handler is the HTTP handler for routes ending at this node
	handler http.Handler
	// children are child nodes organized by first character
	children []*radixNode
	// wildcard is a child node for path parameters like {id}
	wildcard *radixNode
	// param is the parameter name for wildcard nodes
	param string
	// priority is used for ordering when multiple routes match
	priority int
	// isLeaf indicates this node represents a complete route
	isLeaf bool
	// isPrefix indicates this route matches prefixes (PathPrefix)
	isPrefix bool
}

// NewRadixTree creates a new empty radix tree.
func NewRadixTree() *RadixTree {
	return &RadixTree{
		root: &radixNode{
			children: make([]*radixNode, 0),
		},
	}
}

// Insert adds a new route to the radix tree.
// path is the URL path pattern (e.g., "/api/users")
// handler is the HTTP handler for this route
// priority is used for ordering when multiple routes match
// isPrefix indicates whether this should match prefixes (PathPrefix) or exact paths (Path)
func (t *RadixTree) Insert(path string, handler http.Handler, priority int, isPrefix bool) {
	if t.root == nil {
		t.root = &radixNode{
			children: make([]*radixNode, 0),
		}
	}

	// Handle root path
	if path == "/" {
		t.root.handler = handler
		t.root.priority = priority
		t.root.isLeaf = true
		t.root.isPrefix = isPrefix
		return
	}

	// Normalize path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	t.insert(t.root, path, handler, priority, isPrefix)
}

// insert recursively inserts a path into the tree.
func (t *RadixTree) insert(n *radixNode, path string, handler http.Handler, priority int, isPrefix bool) {
	// Find longest common prefix with children
	for _, child := range n.children {
		commonLen := longestCommonPrefix(path, child.path)

		if commonLen == 0 {
			continue
		}

		// Case 1: Complete match with child path
		if commonLen == len(child.path) {
			if commonLen == len(path) {
				// Exact match - update handler if higher priority
				if !child.isLeaf || priority > child.priority {
					child.handler = handler
					child.priority = priority
					child.isLeaf = true
					child.isPrefix = isPrefix
				}
				return
			}
			// Continue inserting remaining path
			t.insert(child, path[commonLen:], handler, priority, isPrefix)
			return
		}

		// Case 2: Need to split the child
		// Split child at common prefix
		newChild := &radixNode{
			path:     child.path[commonLen:],
			handler:  child.handler,
			children: child.children,
			wildcard: child.wildcard,
			param:    child.param,
			priority: child.priority,
			isLeaf:   child.isLeaf,
			isPrefix: child.isPrefix,
		}

		// Update existing child to be the common prefix
		child.path = child.path[:commonLen]
		child.children = []*radixNode{newChild}
		child.wildcard = nil
		child.param = ""
		child.isLeaf = false
		child.isPrefix = false

		if commonLen == len(path) {
			// The new path ends at the split point
			child.handler = handler
			child.priority = priority
			child.isLeaf = true
			child.isPrefix = isPrefix
		} else {
			// Need to insert remaining path
			remaining := path[commonLen:]
			newNode := &radixNode{
				path:     remaining,
				handler:  handler,
				priority: priority,
				isLeaf:   true,
				isPrefix: isPrefix,
				children: make([]*radixNode, 0),
			}
			child.children = append(child.children, newNode)
		}

		// Re-sort children by priority
		sortChildren(n.children)
		return
	}

	// No common prefix found - add as new child
	newNode := &radixNode{
		path:     path,
		handler:  handler,
		priority: priority,
		isLeaf:   true,
		isPrefix: isPrefix,
		children: make([]*radixNode, 0),
	}
	n.children = append(n.children, newNode)
	sortChildren(n.children)
}

// Match finds the handler for a given path.
// Returns the handler and a map of path parameters (for wildcard matches).
// Returns nil if no matching route is found.
func (t *RadixTree) Match(path string) (http.Handler, map[string]string) {
	if t.root == nil {
		return nil, nil
	}

	// Handle root path
	if path == "/" {
		if t.root.isLeaf {
			return t.root.handler, nil
		}
		if t.root.isPrefix {
			return t.root.handler, nil
		}
		return nil, nil
	}

	// Normalize path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	handler, params, _ := t.match(t.root, path, make(map[string]string), -1)
	return handler, params
}

// match recursively finds the best matching handler.
// Returns handler, params, and priority of the match.
func (t *RadixTree) match(n *radixNode, path string, params map[string]string, bestPriority int) (http.Handler, map[string]string, int) {
	var bestHandler http.Handler
	var bestParams map[string]string

	// Check if current node is a prefix match
	if n.isLeaf && n.isPrefix {
		if n.priority > bestPriority {
			bestHandler = n.handler
			bestPriority = n.priority
			bestParams = copyParams(params)
		}
	}

	// Check if this is an exact match for the path
	if path == "" {
		if n.isLeaf && !n.isPrefix {
			if n.priority > bestPriority {
				return n.handler, copyParams(params), n.priority
			}
		}
		return bestHandler, bestParams, bestPriority
	}

	// Try to match children
	for _, child := range n.children {
		if len(path) < len(child.path) {
			// Path is shorter than child - check if it's a prefix match
			if strings.HasPrefix(child.path, path) && child.isLeaf && child.isPrefix {
				// This shouldn't match - prefix routes should match the path, not the other way around
				continue
			}
			continue
		}

		if strings.HasPrefix(path, child.path) {
			remaining := path[len(child.path):]
			handler, p, priority := t.match(child, remaining, params, bestPriority)
			if handler != nil && priority > bestPriority {
				bestHandler = handler
				bestParams = p
				bestPriority = priority
			}
		}
	}

	// Try wildcard match
	if n.wildcard != nil {
		// Find the end of this segment
		end := strings.Index(path, "/")
		var segment, remaining string
		if end == -1 {
			segment = path
			remaining = ""
		} else {
			segment = path[:end]
			remaining = path[end:]
		}

		newParams := copyParams(params)
		newParams[n.wildcard.param] = segment
		handler, p, priority := t.match(n.wildcard, remaining, newParams, bestPriority)
		if handler != nil && priority > bestPriority {
			bestHandler = handler
			bestParams = p
			bestPriority = priority
		}
	}

	return bestHandler, bestParams, bestPriority
}

// MatchWithPriority finds the handler for a given path and returns its priority.
// This is useful for comparing with other routes that may be in the fallback list.
func (t *RadixTree) MatchWithPriority(path string) (http.Handler, map[string]string, int) {
	if t.root == nil {
		return nil, nil, -1
	}

	// Handle root path
	if path == "/" {
		if t.root.isLeaf {
			return t.root.handler, nil, t.root.priority
		}
		return nil, nil, -1
	}

	// Normalize path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return t.match(t.root, path, make(map[string]string), -1)
}

// longestCommonPrefix returns the length of the longest common prefix of two strings.
func longestCommonPrefix(a, b string) int {
	max := len(a)
	if len(b) < max {
		max = len(b)
	}

	for i := 0; i < max; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return max
}

// sortChildren sorts children by priority (highest first).
func sortChildren(children []*radixNode) {
	// Simple insertion sort - usually very few children
	for i := 1; i < len(children); i++ {
		for j := i; j > 0 && children[j].priority > children[j-1].priority; j-- {
			children[j], children[j-1] = children[j-1], children[j]
		}
	}
}

// copyParams creates a copy of the params map.
func copyParams(params map[string]string) map[string]string {
	if params == nil {
		return nil
	}
	result := make(map[string]string, len(params))
	for k, v := range params {
		result[k] = v
	}
	return result
}

// Size returns the number of routes in the tree.
func (t *RadixTree) Size() int {
	if t.root == nil {
		return 0
	}
	return t.countNodes(t.root)
}

// countNodes recursively counts nodes that have handlers.
func (t *RadixTree) countNodes(n *radixNode) int {
	count := 0
	if n.isLeaf {
		count = 1
	}

	for _, child := range n.children {
		count += t.countNodes(child)
	}

	if n.wildcard != nil {
		count += t.countNodes(n.wildcard)
	}

	return count
}
