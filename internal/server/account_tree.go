package server

import (
	"net/http"
	"sort"
	"strings"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AccountNode represents a node in the hierarchical account tree.
type AccountNode struct {
	Name     string         `json:"name"`
	FullName string         `json:"full_name"`
	IsLeaf   bool           `json:"is_leaf"`
	Children []*AccountNode `json:"children,omitempty"`
}

// GetAccountTreeHandler returns the hierarchical account tree for all accounts
// that have at least one posting in the database.
func GetAccountTreeHandler(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB, telemetry := beginRequestTelemetry(db)
		accounts := accounting.AllAccounts(requestDB)
		roots := buildAccountTree(accounts)
		telemetry.writeHeaders(c)
		c.JSON(http.StatusOK, gin.H{"accounts": roots})
	}
}

type entryNode struct {
	node     *AccountNode
	children map[string]*entryNode
}

// buildAccountTree converts a flat list of colon-separated account names into a
// tree of AccountNode values sorted alphabetically at each level.
func buildAccountTree(accounts []string) []*AccountNode {
	leafSet := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		leafSet[a] = true
	}

	roots := map[string]*entryNode{}

	for _, account := range accounts {
		parts := strings.Split(account, ":")
		currentMap := roots
		var fullPath string

		for i, part := range parts {
			if fullPath == "" {
				fullPath = part
			} else {
				fullPath = fullPath + ":" + part
			}

			entry, exists := currentMap[part]
			if !exists {
				node := &AccountNode{
					Name:     part,
					FullName: fullPath,
					IsLeaf:   leafSet[fullPath],
				}
				entry = &entryNode{
					node:     node,
					children: map[string]*entryNode{},
				}
				currentMap[part] = entry
			}

			// A segment that was previously added as an intermediate node may now
			// be the leaf of a shorter account path.
			if i == len(parts)-1 {
				entry.node.IsLeaf = true
			}

			currentMap = entry.children
		}
	}

	return flattenEntries(roots)
}

func flattenEntries(m map[string]*entryNode) []*AccountNode {
	nodes := make([]*AccountNode, 0, len(m))
	for _, entry := range m {
		entry.node.Children = flattenEntries(entry.children)
		nodes = append(nodes, entry.node)
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].Name < nodes[j].Name
	})
	return nodes
}
