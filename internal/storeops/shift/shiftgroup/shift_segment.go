package shiftgroup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftSegmentStatus where a shift segment is in its life cycle.
type ShiftSegmentStatus string

const (
	ShiftSegmentStatusRequested ShiftSegmentStatus = "requested"
	ShiftSegmentStatusGranted   ShiftSegmentStatus = "granted"
	ShiftSegmentStatusRevoked   ShiftSegmentStatus = "revoked"
	ShiftSegmentStatusExpired   ShiftSegmentStatus = "expired"
)

// ShiftSegment is the record of a shift segment and its current status.
type ShiftSegment struct {
	Code       string
	Name       string
	Active     bool
	ListPrice  float64
	Country    string
	MarginRate float64
	Score      float64
	Status     ShiftSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftSegment) IsTerminal() bool {
	switch s.Status {
	case ShiftSegmentStatusExpired:
		return true
	}
	return false
}

func (s *ShiftSegment) CanMoveTo(next ShiftSegmentStatus) bool {
	switch s.Status {
	case ShiftSegmentStatusRequested:
		switch next {
		case ShiftSegmentStatusRevoked, ShiftSegmentStatusExpired:
			return true
		}
		return false
	case ShiftSegmentStatusGranted:
		return next == ShiftSegmentStatusRevoked || next == ShiftSegmentStatusExpired
	case ShiftSegmentStatusRevoked:
		switch next {
		case ShiftSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftSegment) MoveTo(next ShiftSegmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift segment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftSegment) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShiftSegment) AdjustedExposure() float64 {
	return math.Round((s.MarginRate+s.Score)*100) / 100
}

func (s *ShiftSegment) Copy() *ShiftSegment {
	return &ShiftSegment{
		Code:       s.Code,
		Name:       s.Name,
		Active:     s.Active,
		ListPrice:  s.ListPrice,
		Country:    s.Country,
		MarginRate: s.MarginRate,
		Score:      s.Score,
		Status:     s.Status,
	}
}

func (s *ShiftSegment) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewShiftSegment starts a shift segment in status requested.
func NewShiftSegment(code string, name string) *ShiftSegment {
	return &ShiftSegment{
		Code:       code,
		Name:       name,
		Active:     false,
		ListPrice:  0.0,
		Country:    "",
		MarginRate: 0.0,
		Score:      0.0,
		Status:     ShiftSegmentStatusRequested,
	}
}

// ShiftSegmentView how screens and exports show a shift segment.
type ShiftSegmentView struct {
	CodeText    string
	NameText    string
	Active      string
	ListPrice   string
	Country     string
	MarginRate  string
	Score       string
	StatusLabel string
}

func ToShiftSegmentView(item *ShiftSegment) *ShiftSegmentView {
	return &ShiftSegmentView{
		CodeText:    item.Code,
		NameText:    item.Name,
		Active:      fmt.Sprintf("%v", item.Active),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Country:     item.Country,
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftSegmentViews(items []*ShiftSegment) []*ShiftSegmentView {
	views := []*ShiftSegmentView{}
	for _, item := range items {
		views = append(views, ToShiftSegmentView(item))
	}
	return views
}

func SumShiftSegmentView(view *ShiftSegmentView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedListPrice + parsedMarginRate + parsedScore, nil
}

func MergeShiftSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeShiftSegment runs the default retry policy against a probe that succeeds late.
func ProbeShiftSegment() int {
	policy := retry.DefaultPolicy("shift-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShiftSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
