// Package group holds the shift group records of storeops's shift work, and the rules, stores, and
// calculations around them.
package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftGroupStatus where a shift group is in its life cycle.
type ShiftGroupStatus string

const (
	ShiftGroupStatusCreated   ShiftGroupStatus = "created"
	ShiftGroupStatusValidated ShiftGroupStatus = "validated"
	ShiftGroupStatusPublished ShiftGroupStatus = "published"
	ShiftGroupStatusRetired   ShiftGroupStatus = "retired"
)

// ShiftGroup is a shift group. Its code is unique within a tenant.
type ShiftGroup struct {
	Code     string
	Title    string
	Ratio    float64
	Region   string
	Capacity int
	Retries  int
	OwnerID  string
	Status   ShiftGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftGroup) IsTerminal() bool {
	switch s.Status {
	case ShiftGroupStatusRetired:
		return true
	}
	return false
}

func (s *ShiftGroup) CanMoveTo(next ShiftGroupStatus) bool {
	switch s.Status {
	case ShiftGroupStatusCreated:
		switch next {
		case ShiftGroupStatusValidated, ShiftGroupStatusPublished:
			return true
		}
		return false
	case ShiftGroupStatusValidated:
		switch next {
		case ShiftGroupStatusPublished:
			return true
		}
		return false
	case ShiftGroupStatusPublished:
		switch next {
		case ShiftGroupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ShiftGroup) MoveTo(next ShiftGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftGroup) Label() string {
	return fmt.Sprintf("%v %v", "shift group", s.Code)
}

func (s *ShiftGroup) ProjectedValue() float64 {
	return math.Round(float64(s.Retries)*float64(s.Capacity)*100) / 100
}

func (s *ShiftGroup) Copy() *ShiftGroup {
	return &ShiftGroup{
		Code:     s.Code,
		Title:    s.Title,
		Ratio:    s.Ratio,
		Region:   s.Region,
		Capacity: s.Capacity,
		Retries:  s.Retries,
		OwnerID:  s.OwnerID,
		Status:   s.Status,
	}
}

func (s *ShiftGroup) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewShiftGroup starts a shift group in status created.
func NewShiftGroup(code string, title string) *ShiftGroup {
	return &ShiftGroup{
		Code:     code,
		Title:    title,
		Ratio:    0.0,
		Region:   "",
		Capacity: 0,
		Retries:  0,
		OwnerID:  "",
		Status:   ShiftGroupStatusCreated,
	}
}

// ShiftGroupStep is one step of the shift group calculation.
type ShiftGroupStep interface {
	Describe() string
	Adjust(item *ShiftGroup, value float64) float64
}

type FlaggedShiftGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ShiftGroupStep = (*FlaggedShiftGroupAdjuster)(nil)

func (f *FlaggedShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedShiftGroupAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingShiftGroupAdjuster struct {
	Step float64
}

var _ ShiftGroupStep = (*RoundingShiftGroupAdjuster)(nil)

func (r *RoundingShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShiftGroupAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ShiftGroupRatioOffsetAdjuster struct {
	Weight float64
}

var _ ShiftGroupStep = (*ShiftGroupRatioOffsetAdjuster)(nil)

func (s *ShiftGroupRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", s.Weight)
}

func (s *ShiftGroupRatioOffsetAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	return value + item.Ratio*s.Weight
}

type RegionShiftGroupAdjuster struct {
	Factors map[string]float64
}

var _ ShiftGroupStep = (*RegionShiftGroupAdjuster)(nil)

func (r *RegionShiftGroupAdjuster) Describe() string {
	return "by region"
}

func (r *RegionShiftGroupAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapShiftGroupAdjuster struct {
	Cap float64
}

var _ ShiftGroupStep = (*CapShiftGroupAdjuster)(nil)

func (c *CapShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShiftGroupAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumShiftGroupAdjuster struct {
	Minimum float64
}

var _ ShiftGroupStep = (*MinimumShiftGroupAdjuster)(nil)

func (m *MinimumShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShiftGroupAdjuster) Adjust(item *ShiftGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ShiftGroupEngine runs the shift group steps in order and keeps a trace of each.
type ShiftGroupEngine struct {
	Steps   []ShiftGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShiftGroupEngine) Price(item *ShiftGroup) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShiftGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShiftGroupEngine) EvaluateAll(items []*ShiftGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShiftGroupEngine(flagsValue *flags.Registry) *ShiftGroupEngine {
	return &ShiftGroupEngine{
		Steps: []ShiftGroupStep{
			&FlaggedShiftGroupAdjuster{Flags: flagsValue, Flag: "shift-group-manual", Percent: 4.2},
			&RoundingShiftGroupAdjuster{Step: 0.1},
			&ShiftGroupRatioOffsetAdjuster{Weight: 0.17},
			&RegionShiftGroupAdjuster{Factors: map[string]float64{"east": 1.17, "retail": 1.2}},
			&CapShiftGroupAdjuster{Cap: 3425.0},
			&MinimumShiftGroupAdjuster{Minimum: 5.6},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 61811.6,
	}
}

// ShiftGroupView how screens and exports show a shift group.
type ShiftGroupView struct {
	Code        string
	Title       string
	Ratio       string
	Region      string
	Capacity    string
	Retries     string
	OwnerIDText string
	StatusLabel string
}

func ToShiftGroupView(item *ShiftGroup) *ShiftGroupView {
	return &ShiftGroupView{
		Code:        item.Code,
		Title:       item.Title,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Region:      text.Truncate(item.Region, 80),
		Capacity:    strconv.Itoa(item.Capacity),
		Retries:     strconv.Itoa(item.Retries),
		OwnerIDText: text.Truncate(item.OwnerID, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShiftGroupViews(items []*ShiftGroup) []*ShiftGroupView {
	views := []*ShiftGroupView{}
	for _, item := range items {
		views = append(views, ToShiftGroupView(item))
	}
	return views
}

func SumShiftGroupView(view *ShiftGroupView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedRatio + float64(parsedCapacity) + float64(parsedRetries), nil
}

// ShiftGroupBudgetFit counts how many amounts fit in a budget of 40044.0, in order.
func ShiftGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40044.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeShiftGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShiftGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
