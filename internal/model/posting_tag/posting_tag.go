package posting_tag

import (
	"context"
	"encoding/json"
	"sort"

	dbutil "github.com/ananthakumaran/paisa/internal/db"
	sqlcdb "github.com/ananthakumaran/paisa/internal/db/sqlc"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"gorm.io/gorm"
)

// PostingAttribute stores parsed #tags, ^links, and key:value metadata per transaction_id.
type PostingAttribute struct {
	TransactionID string `gorm:"primaryKey;size:255" json:"transaction_id"`
	TagsJSON      string `json:"tags_json"`
	LinksJSON     string `json:"links_json"`
	MetadataJSON  string `json:"metadata_json"`
}

func (PostingAttribute) TableName() string {
	return "posting_attributes"
}

type TagSummary struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type AnnotationsSummary struct {
	Tags         []TagSummary `json:"tags"`
	Links        []string     `json:"links"`
	MetadataKeys []string     `json:"metadata_keys"`
}

// SyncForPostings replaces stored transaction attributes from the parsed postings slice.
func SyncForPostings(db *gorm.DB, postings []*posting.Posting) error {
	ctx := context.Background()
	q := dbutil.Queries(db)
	if err := q.DeleteAllPostingAttributes(ctx); err != nil {
		return err
	}

	type merged struct {
		tags  map[string]bool
		links map[string]bool
		meta  map[string]string
	}
	byTx := make(map[string]*merged)

	for _, p := range postings {
		if p == nil || p.TransactionID == "" {
			continue
		}
		if len(p.Tags) == 0 && len(p.Links) == 0 && len(p.Metadata) == 0 {
			continue
		}
		m, ok := byTx[p.TransactionID]
		if !ok {
			m = &merged{
				tags:  make(map[string]bool),
				links: make(map[string]bool),
				meta:  make(map[string]string),
			}
			byTx[p.TransactionID] = m
		}
		for _, t := range p.Tags {
			if t != "" {
				m.tags[t] = true
			}
		}
		for _, l := range p.Links {
			if l != "" {
				m.links[l] = true
			}
		}
		for k, v := range p.Metadata {
			if k != "" {
				m.meta[k] = v
			}
		}
	}

	if len(byTx) == 0 {
		return nil
	}

	for txID, m := range byTx {
		tags := make([]string, 0, len(m.tags))
		for t := range m.tags {
			tags = append(tags, t)
		}
		sort.Strings(tags)

		links := make([]string, 0, len(m.links))
		for l := range m.links {
			links = append(links, l)
		}
		sort.Strings(links)

		tb, _ := json.Marshal(tags)
		lb, _ := json.Marshal(links)
		mb, _ := json.Marshal(m.meta)

		if err := q.InsertPostingAttribute(ctx, sqlcdb.InsertPostingAttributeParams{
			TransactionID: txID,
			TagsJson:      dbutil.NullString(string(tb)),
			LinksJson:     dbutil.NullString(string(lb)),
			MetadataJson:  dbutil.NullString(string(mb)),
		}); err != nil {
			return err
		}
	}

	return nil
}

// EnrichPostings populates Tags, Links, and Metadata on each posting in-place.
func EnrichPostings(db *gorm.DB, postings []posting.Posting) {
	if len(postings) == 0 {
		return
	}
	txSet := make(map[string]bool)
	txIDs := make([]string, 0)
	for _, p := range postings {
		if p.TransactionID != "" && !txSet[p.TransactionID] {
			txSet[p.TransactionID] = true
			txIDs = append(txIDs, p.TransactionID)
		}
	}
	if len(txIDs) == 0 {
		return
	}

	attrs, err := dbutil.Queries(db).ListPostingAttributesByTransactionIDs(context.Background(), dbutil.JSONStringArray(txIDs))
	if err != nil || len(attrs) == 0 {
		return
	}

	type decoded struct {
		tags  []string
		links []string
		meta  map[string]string
	}
	attrMap := make(map[string]decoded, len(attrs))
	for _, a := range attrs {
		var d decoded
		if a.TagsJson.Valid && a.TagsJson.String != "" && a.TagsJson.String != "[]" {
			_ = json.Unmarshal([]byte(a.TagsJson.String), &d.tags)
		}
		if a.LinksJson.Valid && a.LinksJson.String != "" && a.LinksJson.String != "[]" {
			_ = json.Unmarshal([]byte(a.LinksJson.String), &d.links)
		}
		if a.MetadataJson.Valid && a.MetadataJson.String != "" && a.MetadataJson.String != "{}" {
			_ = json.Unmarshal([]byte(a.MetadataJson.String), &d.meta)
		}
		attrMap[a.TransactionID] = d
	}

	for i := range postings {
		d, ok := attrMap[postings[i].TransactionID]
		if !ok {
			continue
		}
		if len(d.tags) > 0 {
			postings[i].Tags = append([]string(nil), d.tags...)
		}
		if len(d.links) > 0 {
			postings[i].Links = append([]string(nil), d.links...)
		}
		if len(d.meta) > 0 {
			metaCopy := make(map[string]string, len(d.meta))
			for k, v := range d.meta {
				metaCopy[k] = v
			}
			postings[i].Metadata = metaCopy
		}
	}
}

// GetSummary returns all distinct tags (with transaction counts), links, and metadata keys.
func GetSummary(db *gorm.DB) AnnotationsSummary {
	sqlRows, err := dbutil.Queries(db).ListAllPostingAttributes(context.Background())
	if err != nil {
		return AnnotationsSummary{Tags: []TagSummary{}, Links: []string{}, MetadataKeys: []string{}}
	}
	attrs := make([]PostingAttribute, len(sqlRows))
	for i, r := range sqlRows {
		attrs[i] = PostingAttribute{
			TransactionID: r.TransactionID,
			TagsJSON:      r.TagsJson.String,
			LinksJSON:     r.LinksJson.String,
			MetadataJSON:  r.MetadataJson.String,
		}
	}

	tagCounts := make(map[string]int)
	linkSet := make(map[string]bool)
	metaKeySet := make(map[string]bool)

	for _, a := range attrs {
		if a.TagsJSON != "" && a.TagsJSON != "[]" {
			var tags []string
			if err := json.Unmarshal([]byte(a.TagsJSON), &tags); err == nil {
				for _, t := range tags {
					if t != "" {
						tagCounts[t]++
					}
				}
			}
		}
		if a.LinksJSON != "" && a.LinksJSON != "[]" {
			var links []string
			if err := json.Unmarshal([]byte(a.LinksJSON), &links); err == nil {
				for _, l := range links {
					if l != "" {
						linkSet[l] = true
					}
				}
			}
		}
		if a.MetadataJSON != "" && a.MetadataJSON != "{}" {
			var meta map[string]string
			if err := json.Unmarshal([]byte(a.MetadataJSON), &meta); err == nil {
				for k := range meta {
					if k != "" {
						metaKeySet[k] = true
					}
				}
			}
		}
	}

	tagList := make([]TagSummary, 0, len(tagCounts))
	for t, c := range tagCounts {
		tagList = append(tagList, TagSummary{Tag: t, Count: c})
	}
	sort.Slice(tagList, func(i, j int) bool {
		if tagList[i].Count != tagList[j].Count {
			return tagList[i].Count > tagList[j].Count
		}
		return tagList[i].Tag < tagList[j].Tag
	})

	links := make([]string, 0, len(linkSet))
	for l := range linkSet {
		links = append(links, l)
	}
	sort.Strings(links)

	metaKeys := make([]string, 0, len(metaKeySet))
	for k := range metaKeySet {
		metaKeys = append(metaKeys, k)
	}
	sort.Strings(metaKeys)

	return AnnotationsSummary{
		Tags:         tagList,
		Links:        links,
		MetadataKeys: metaKeys,
	}
}
