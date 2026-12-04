package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// catalog.go converts the host's public marketplace envelope into bounded report
// records for the preview renderer and plugin KV store. Each row retains its
// public group identity, published window proportion, bucket order, and latest
// observation time. Missing proportions remain unknown, zero remains a measured
// outcome, and exclusive groups are filtered even when the host response marks
// them visible. Account data and credentials never enter these records.
//
// Collection time and observation time answer different questions, so both remain in
// the saved report. A failed refresh leaves the last successful report readable
// and its original timestamp intact; the preview can label that image as stale.
// Manual and scheduled sends use only a newly collected report, preventing an
// old screenshot from being presented as current channel status. The encoded
// record also stays within the host's single-value KV limit before replacement.

const (
	// These bounds keep the rendered table readable and the compact report below the host's single-value KV limit.
	maxGroups        = 12
	maxBuckets       = 48
	maxSnapshotBytes = 64 * 1024
	stateCollection  = "reports"
)

// report holds public observations collected together for one rendered status image.
type report struct {
	CollectedAt time.Time  `json:"collected_at"` // successful catalog collection timestamp
	TotalGroups int        `json:"total_groups"` // public groups before display limit
	Groups      []groupRow `json:"groups"`       // displayed public group observations
}

// groupRow preserves one group's ratio, recent buckets, and observation provenance.
type groupRow struct {
	ID            int64      `json:"id"`             // public catalog group identity
	Name          string     `json:"name"`           // bounded public group label
	Rate          *float64   `json:"rate"`           // published window success proportion
	WindowDays    float64    `json:"window_days"`    // published observation window days
	BucketMinutes int        `json:"bucket_minutes"` // published time-bucket width minutes
	CheckedAt     string     `json:"checked_at"`     // latest observed request timestamp from host
	History       []*float64 `json:"history"`        // ordered published bucket ratios
	FirstBucket   string     `json:"first_bucket"`   // first displayed bucket label
	LastBucket    string     `json:"last_bucket"`    // last displayed bucket label
}

// catalogEnvelope decodes only the public fields consumed by image generation.
type catalogEnvelope struct {
	Code *int           `json:"code"` // host success envelope code
	Data []catalogGroup `json:"data"` // visible public marketplace groups
}

// catalogGroup selects public identity and optional availability from marketplace DTOs.
type catalogGroup struct {
	ID           int64                `json:"id"`           // public marketplace group identity
	Name         string               `json:"name"`         // localized group display name
	Exclusive    bool                 `json:"is_exclusive"` // explicit group membership requirement
	Availability *catalogAvailability `json:"availability"` // optional published observation summary
}

// catalogAvailability reads published ratios without inferring values from raw counts.
type catalogAvailability struct {
	Rate          *float64        `json:"availability_rate"` // published window success proportion
	WindowDays    float64         `json:"window_days"`       // observation window in days
	BucketMinutes int             `json:"bucket_minutes"`    // time-bucket width in minutes
	CheckedAt     string          `json:"last_checked_at"`   // latest observed request timestamp
	Days          []catalogBucket `json:"days"`              // host-ordered observation time buckets
}

// catalogBucket represents an observation bucket whose date may include minutes.
type catalogBucket struct {
	Date string   `json:"date"`              // host time-bucket label
	Rate *float64 `json:"availability_rate"` // nullable published bucket proportion
}

// parseCatalog selects public groups and preserves each group's observation identity.
// It requires the host's explicit success envelope, rejects malformed JSON, and
// treats an empty catalog as a valid empty report. Each ratio remains attached
// to its source group and ordered bucket; missing or invalid values stay unknown,
// while a published zero remains a measured all-failure observation. This keeps
// absent availability from being mistaken for a real outage or full success.
//
// The report percentage describes the host's complete window, while its chart
// displays only the newest bounded bucket sequence. Endpoint labels and the
// bucket width preserve enough provenance to distinguish those scopes in the
// rendered image. Public group order is retained, and exclusive groups do not
// consume the display limit or enter the persisted report.
func parseCatalog(raw []byte, collected time.Time) (report, error) {
	var envelope catalogEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return report{}, fmt.Errorf("decode public catalog: %w", err)
	}
	if envelope.Code == nil || *envelope.Code != 0 || envelope.Data == nil {
		return report{}, fmt.Errorf("public catalog did not return a success envelope")
	}
	value := report{CollectedAt: collected, Groups: make([]groupRow, 0, maxGroups)}
	for _, entry := range envelope.Data {
		if entry.Exclusive {
			continue
		}
		value.TotalGroups++
		if len(value.Groups) == maxGroups {
			continue
		}
		row := groupRow{ID: entry.ID, Name: boundedText(entry.Name, 64)}
		if availability := entry.Availability; availability != nil {
			row.Rate = observedRate(availability.Rate)
			row.WindowDays = availability.WindowDays
			row.BucketMinutes = availability.BucketMinutes
			row.CheckedAt = availability.CheckedAt
			buckets := availability.Days
			// The image displays the latest bounded sequence, while its percentage continues to describe the host's complete window.
			if len(buckets) > maxBuckets {
				buckets = buckets[len(buckets)-maxBuckets:]
			}
			for _, bucket := range buckets {
				row.History = append(row.History, observedRate(bucket.Rate))
			}
			if len(buckets) > 0 {
				row.FirstBucket = boundedText(buckets[0].Date, 64)
				row.LastBucket = boundedText(buckets[len(buckets)-1].Date, 64)
			}
		}
		value.Groups = append(value.Groups, row)
	}
	return value, nil
}

// observedRate returns a valid published proportion or an explicit unknown value.
// Zero remains a recorded all-failure observation. Out-of-range and nonfinite
// values are treated as unavailable instead of being clamped into misleading colors.
func observedRate(rate *float64) *float64 {
	if rate == nil || math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0 || *rate > 1 {
		return nil
	}
	return rate
}

// boundedText removes control characters and limits user-managed image labels.
// The limit counts Unicode runes, preserving complete Chinese characters when
// captions or labels cross their configured bound. An ellipsis marks shortening,
// so a displayed title or group name cannot look like its unabridged source.
func boundedText(text string, limit int) string {
	clean := strings.Map(func(character rune) rune {
		if character < 32 || character == 127 {
			return ' '
		}
		return character
	}, text)
	characters := []rune(strings.TrimSpace(clean))
	if len(characters) > limit {
		return string(characters[:limit-1]) + "…"
	}
	return string(characters)
}

// refresh reads the public catalog and persists its compact observation report.
// Callers hold the reporter lock. The previous snapshot remains authoritative
// until the new envelope has parsed, encoded, and passed the host's single-value
// size limit. Catalog, encoding, quota, or KV errors therefore leave the last
// successful image available with its original collection time.
//
// The returned record and persisted value describe the same successful collection.
// A caller that requires current destination content, including every send, uses
// the error result rather than falling back to the saved report. Preview routes
// handle that fallback separately and mark it as historical data.
func (app *reporter) refresh(ctx context.Context) (report, error) {
	raw, err := app.env.Host.Catalog.Models(ctx)
	if err != nil {
		return report{}, fmt.Errorf("read public catalog: %w", err)
	}
	value, err := parseCatalog(raw, time.Now())
	if err != nil {
		return report{}, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return report{}, err
	}
	if len(encoded) > maxSnapshotBytes {
		return report{}, fmt.Errorf("compact public report exceeds host KV size limit")
	}
	_, err = app.env.Host.KV.Put(ctx, stateCollection, "latest", value)
	return value, err
}

// savedReport loads the previous successful public report from isolated host storage.
// An absent key returns a descriptive error for the initial empty state. Stored
// JSON decoding errors propagate so corrupted state is visible to administrators.
func (app *reporter) savedReport(ctx context.Context) (report, error) {
	stored, err := app.env.Host.KV.Get(ctx, stateCollection, "latest")
	if err != nil {
		return report{}, err
	}
	if !stored.Found {
		return report{}, fmt.Errorf("还没有成功生成的状态图，请点击刷新预览")
	}
	var value report
	err = json.Unmarshal(stored.ValueJson, &value)
	return value, err
}
