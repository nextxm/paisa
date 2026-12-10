package ledger

import (
	"regexp"
	"sort"
	"strings"
)

var (
	hashTagRegex   = regexp.MustCompile(`(?:^|[\s,(;])#([A-Za-z0-9][A-Za-z0-9_\-/]*)`)
	caretLinkRegex = regexp.MustCompile(`(?:^|[\s,(;])\^([A-Za-z0-9][A-Za-z0-9_\-/]*)`)
	colonTagsRegex = regexp.MustCompile(`(?:^|\s):([A-Za-z0-9_\-]+(?::[A-Za-z0-9_\-]+)*):(?:\s|$)`)
	kvMetaRegex    = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_\-]*)\s*:\s*(.+?)\s*$`)
)

// ExtractedAnnotations holds normalized #tags, ^links, and key:value metadata
// extracted from ledger, hledger, or beancount comments and structured fields.
type ExtractedAnnotations struct {
	Tags     []string
	Links    []string
	Metadata map[string]string
}

// ExtractAnnotations parses #tags, ^links, Ledger :tag1:tag2: groups, and
// key: value metadata from comment strings and structured tag lists.
func ExtractAnnotations(
	comments []string,
	structuredTags [][]string,
	beanTagsRaw string,
	beanLinksRaw string,
) ExtractedAnnotations {
	tagSet := make(map[string]bool)
	linkSet := make(map[string]bool)
	meta := make(map[string]string)

	addTag := func(raw string) {
		t := strings.TrimPrefix(strings.TrimSpace(raw), "#")
		if t != "" && !strings.HasPrefix(t, "_") {
			tagSet[strings.ToLower(t)] = true
		}
	}

	addLink := func(raw string) {
		l := strings.TrimPrefix(strings.TrimSpace(raw), "^")
		if l != "" {
			linkSet[l] = true
		}
	}

	// 1. Structured tags (e.g. hledger ttags/ptags: [key, value])
	for _, pair := range structuredTags {
		if len(pair) == 0 {
			continue
		}
		key := strings.TrimSpace(pair[0])
		if key == "" || strings.HasPrefix(key, "_") {
			continue
		}
		val := ""
		if len(pair) > 1 {
			val = strings.TrimSpace(pair[1])
		}
		if val == "" {
			addTag(key)
		} else {
			meta[key] = val
			if strings.EqualFold(key, "tag") || strings.EqualFold(key, "tags") {
				for _, part := range strings.Split(val, ",") {
					addTag(part)
				}
			}
		}
	}

	// 2. Beancount tags & links columns (e.g. "{'trip', 'work'}" or "trip, work")
	for _, tok := range parseBeanCollection(beanTagsRaw) {
		addTag(tok)
	}
	for _, tok := range parseBeanCollection(beanLinksRaw) {
		addLink(tok)
	}

	// 3. Free-text comments / notes across all dialects
	for _, c := range comments {
		if strings.TrimSpace(c) == "" {
			continue
		}
		for _, m := range hashTagRegex.FindAllStringSubmatch(c, -1) {
			if len(m) > 1 {
				addTag(m[1])
			}
		}
		for _, m := range caretLinkRegex.FindAllStringSubmatch(c, -1) {
			if len(m) > 1 {
				addLink(m[1])
			}
		}
		for _, m := range colonTagsRegex.FindAllStringSubmatch(c, -1) {
			if len(m) > 1 {
				for _, part := range strings.Split(m[1], ":") {
					addTag(part)
				}
			}
		}
		for _, line := range strings.Split(c, "\n") {
			cleaned := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ";"))
			if m := kvMetaRegex.FindStringSubmatch(cleaned); len(m) == 3 {
				k := strings.TrimSpace(m[1])
				v := strings.TrimSpace(m[2])
				if k != "" && v != "" && !strings.HasPrefix(k, "_") {
					meta[k] = v
				}
			}
		}
	}

	tags := make([]string, 0, len(tagSet))
	for t := range tagSet {
		tags = append(tags, t)
	}
	sort.Strings(tags)

	links := make([]string, 0, len(linkSet))
	for l := range linkSet {
		links = append(links, l)
	}
	sort.Strings(links)

	return ExtractedAnnotations{
		Tags:     tags,
		Links:    links,
		Metadata: meta,
	}
}

func parseBeanCollection(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "set()" || s == "frozenset()" || s == "[]" || s == "{}" || s == "None" {
		return nil
	}
	if strings.HasPrefix(s, "frozenset(") && strings.HasSuffix(s, ")") {
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "frozenset("), ")"))
	}
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		tok = strings.Trim(tok, `"'`)
		if tok != "" {
			out = append(out, tok)
		}
	}
	return out
}
