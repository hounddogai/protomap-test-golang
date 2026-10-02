package plan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledRangeReviewDigestStatus where a scheduled range review digest is in its life cycle.
type ScheduledRangeReviewDigestStatus string

const (
	ScheduledRangeReviewDigestStatusRequested ScheduledRangeReviewDigestStatus = "requested"
	ScheduledRangeReviewDigestStatusGranted   ScheduledRangeReviewDigestStatus = "granted"
	ScheduledRangeReviewDigestStatusRevoked   ScheduledRangeReviewDigestStatus = "revoked"
	ScheduledRangeReviewDigestStatusExpired   ScheduledRangeReviewDigestStatus = "expired"
)

// ScheduledRangeReviewDigest is a scheduled range review digest as the range review team keeps it.
type ScheduledRangeReviewDigest struct {
	Code         string
	Title        string
	Sequence     int
	Tags         []string
	Notes        string
	Attempts     int
	VendorID     string
	Weight       float64
	SKU          string
	Aisle        string
	DiscountRate float64
	Status       ScheduledRangeReviewDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledRangeReviewDigest) IsTerminal() bool {
	switch s.Status {
	case ScheduledRangeReviewDigestStatusExpired:
		return true
	}
	return false
}

func (s *ScheduledRangeReviewDigest) CanMoveTo(next ScheduledRangeReviewDigestStatus) bool {
	switch s.Status {
	case ScheduledRangeReviewDigestStatusRequested:
		switch next {
		case ScheduledRangeReviewDigestStatusRevoked:
			return true
		}
		return false
	case ScheduledRangeReviewDigestStatusGranted:
		switch next {
		case ScheduledRangeReviewDigestStatusRevoked:
			return true
		}
		return false
	case ScheduledRangeReviewDigestStatusRevoked:
		switch next {
		case ScheduledRangeReviewDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledRangeReviewDigest) MoveTo(next ScheduledRangeReviewDigestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled range review digest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledRangeReviewDigest) Label() string {
	return fmt.Sprintf("%v %v", "scheduled range review digest", s.Code)
}

func (s *ScheduledRangeReviewDigest) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledRangeReviewDigest) ProjectedExposure() float64 {
	return math.Round(s.Weight*float64(s.Attempts)*100) / 100
}

func (s *ScheduledRangeReviewDigest) Copy() *ScheduledRangeReviewDigest {
	return &ScheduledRangeReviewDigest{
		Code:         s.Code,
		Title:        s.Title,
		Sequence:     s.Sequence,
		Tags:         s.Tags,
		Notes:        s.Notes,
		Attempts:     s.Attempts,
		VendorID:     s.VendorID,
		Weight:       s.Weight,
		SKU:          s.SKU,
		Aisle:        s.Aisle,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ScheduledRangeReviewDigest) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledRangeReviewDigest starts a scheduled range review digest in status requested.
func NewScheduledRangeReviewDigest(code string, title string) *ScheduledRangeReviewDigest {
	return &ScheduledRangeReviewDigest{
		Code:         code,
		Title:        title,
		Sequence:     0,
		Tags:         []string{},
		Notes:        "",
		Attempts:     0,
		VendorID:     "",
		Weight:       0.0,
		SKU:          "",
		Aisle:        "",
		DiscountRate: 0.0,
		Status:       ScheduledRangeReviewDigestStatusRequested,
	}
}

// ScheduledRangeReviewDigestView how screens and exports show a scheduled range review digest.
type ScheduledRangeReviewDigestView struct {
	CodeText         string
	Title            string
	Sequence         string
	Notes            string
	Attempts         string
	VendorIDText     string
	WeightText       string
	SKU              string
	Aisle            string
	DiscountRateText string
	StatusLabel      string
}

func ToScheduledRangeReviewDigestView(item *ScheduledRangeReviewDigest) *ScheduledRangeReviewDigestView {
	return &ScheduledRangeReviewDigestView{
		CodeText:         item.Code,
		Title:            item.Title,
		Sequence:         strconv.Itoa(item.Sequence),
		Notes:            item.Notes,
		Attempts:         strconv.Itoa(item.Attempts),
		VendorIDText:     item.VendorID,
		WeightText:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		SKU:              item.SKU,
		Aisle:            text.Truncate(item.Aisle, 40),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledRangeReviewDigestViews(items []*ScheduledRangeReviewDigest) []*ScheduledRangeReviewDigestView {
	views := []*ScheduledRangeReviewDigestView{}
	for _, item := range items {
		views = append(views, ToScheduledRangeReviewDigestView(item))
	}
	return views
}

func SumScheduledRangeReviewDigestView(view *ScheduledRangeReviewDigestView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedSequence) + float64(parsedAttempts) + parsedWeight, nil
}

// ScheduledRangeReviewDigestReport totals of scheduled range review digests by title.
type ScheduledRangeReviewDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledRangeReviewDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledRangeReviewDigestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledRangeReviewDigestReport(title string, items []*ScheduledRangeReviewDigest, clockValue clock.Clock) *ScheduledRangeReviewDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &ScheduledRangeReviewDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeScheduledRangeReviewDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeScheduledRangeReviewDigestCode puts a scheduled range review digest code in its canonical SRRD-
// form.
func NormalizeScheduledRangeReviewDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SRRD-") {
		return clean
	}
	return fmt.Sprintf("SRRD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScheduledRangeReviewDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyScheduledRangeReviewDigest names the band a scheduled range review digest score falls in.
func ClassifyScheduledRangeReviewDigest(score float64) string {
	if score < 33.7 {
		return "ok"
	}
	if score < 51.0 {
		return "high"
	}
	return "critical"
}
