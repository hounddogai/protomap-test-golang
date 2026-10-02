// Package window holds the fallback curbside window records of omnichannel's curbside work, and the rules,
// stores, and calculations around them.
package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackCurbsideWindowStatus where a fallback curbside window is in its life cycle.
type FallbackCurbsideWindowStatus string

const (
	FallbackCurbsideWindowStatusIdle     FallbackCurbsideWindowStatus = "idle"
	FallbackCurbsideWindowStatusWarming  FallbackCurbsideWindowStatus = "warming"
	FallbackCurbsideWindowStatusReady    FallbackCurbsideWindowStatus = "ready"
	FallbackCurbsideWindowStatusDraining FallbackCurbsideWindowStatus = "draining"
	FallbackCurbsideWindowStatusStopped  FallbackCurbsideWindowStatus = "stopped"
)

// FallbackCurbsideWindow is the record of a fallback curbside window and its current status.
type FallbackCurbsideWindow struct {
	Code    string
	Name    string
	Weight  float64
	EndsAt  int
	Country string
	Segment string
	Status  FallbackCurbsideWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackCurbsideWindow) IsTerminal() bool {
	switch f.Status {
	case FallbackCurbsideWindowStatusStopped:
		return true
	}
	return false
}

func (f *FallbackCurbsideWindow) CanMoveTo(next FallbackCurbsideWindowStatus) bool {
	switch f.Status {
	case FallbackCurbsideWindowStatusIdle:
		return next == FallbackCurbsideWindowStatusDraining
	case FallbackCurbsideWindowStatusWarming:
		switch next {
		case FallbackCurbsideWindowStatusReady, FallbackCurbsideWindowStatusDraining:
			return true
		}
		return false
	case FallbackCurbsideWindowStatusReady:
		switch next {
		case FallbackCurbsideWindowStatusDraining, FallbackCurbsideWindowStatusStopped:
			return true
		}
		return false
	case FallbackCurbsideWindowStatusDraining:
		switch next {
		case FallbackCurbsideWindowStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackCurbsideWindow) MoveTo(next FallbackCurbsideWindowStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback curbside window %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackCurbsideWindow) Label() string {
	return fmt.Sprintf("%v %v", "fallback curbside window", f.Code)
}

func (f *FallbackCurbsideWindow) EffectiveValue() float64 {
	return math.Round(float64(f.EndsAt)*f.Weight*100) / 100
}

func (f *FallbackCurbsideWindow) Copy() *FallbackCurbsideWindow {
	return &FallbackCurbsideWindow{
		Code:    f.Code,
		Name:    f.Name,
		Weight:  f.Weight,
		EndsAt:  f.EndsAt,
		Country: f.Country,
		Segment: f.Segment,
		Status:  f.Status,
	}
}

func (f *FallbackCurbsideWindow) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackCurbsideWindow starts a fallback curbside window in status idle.
func NewFallbackCurbsideWindow(code string, name string) *FallbackCurbsideWindow {
	return &FallbackCurbsideWindow{
		Code:    code,
		Name:    name,
		Weight:  0.0,
		EndsAt:  0,
		Country: "",
		Segment: "",
		Status:  FallbackCurbsideWindowStatusIdle,
	}
}

// FallbackCurbsideWindowRule is a rule a fallback curbside window must pass. Check returns its problems, or
// none.
type FallbackCurbsideWindowRule interface {
	Check(item *FallbackCurbsideWindow) []string
}

type FallbackCurbsideWindowSegmentLengthRule struct {
	MaxLength int
}

var _ FallbackCurbsideWindowRule = (*FallbackCurbsideWindowSegmentLengthRule)(nil)

func (f *FallbackCurbsideWindowSegmentLengthRule) Check(item *FallbackCurbsideWindow) []string {
	size := len(item.Segment)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCurbsideWindowEndsAtRangeRule struct {
	Min int
	Max int
}

var _ FallbackCurbsideWindowRule = (*FallbackCurbsideWindowEndsAtRangeRule)(nil)

func (f *FallbackCurbsideWindowEndsAtRangeRule) Check(item *FallbackCurbsideWindow) []string {
	value := item.EndsAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackCurbsideWindowWeightRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackCurbsideWindowRule = (*FallbackCurbsideWindowWeightRangeRule)(nil)

func (f *FallbackCurbsideWindowWeightRangeRule) Check(item *FallbackCurbsideWindow) []string {
	value := item.Weight
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackCurbsideWindowAllowedSegmentRule struct {
	Allowed []string
}

var _ FallbackCurbsideWindowRule = (*FallbackCurbsideWindowAllowedSegmentRule)(nil)

func (f *FallbackCurbsideWindowAllowedSegmentRule) Check(item *FallbackCurbsideWindow) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is not allowed", item.Segment)}
	}
	return []string{}
}

type FallbackCurbsideWindowCodePrefixRule struct {
	Prefix string
}

var _ FallbackCurbsideWindowRule = (*FallbackCurbsideWindowCodePrefixRule)(nil)

func (f *FallbackCurbsideWindowCodePrefixRule) Check(item *FallbackCurbsideWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FallbackCurbsideWindowValidator runs every rule of a fallback curbside window.
type FallbackCurbsideWindowValidator struct {
	Rules []FallbackCurbsideWindowRule
}

func (f *FallbackCurbsideWindowValidator) Validate(item *FallbackCurbsideWindow) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (f *FallbackCurbsideWindowValidator) RequireValid(item *FallbackCurbsideWindow) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackCurbsideWindowValidator) ValidateAll(items []*FallbackCurbsideWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackCurbsideWindowValidator() *FallbackCurbsideWindowValidator {
	return &FallbackCurbsideWindowValidator{
		Rules: []FallbackCurbsideWindowRule{
			&FallbackCurbsideWindowSegmentLengthRule{MaxLength: 86400},
			&FallbackCurbsideWindowEndsAtRangeRule{Min: 255, Max: 3600},
			&FallbackCurbsideWindowWeightRangeRule{Min: 3.2, Max: 4500.8},
			&FallbackCurbsideWindowAllowedSegmentRule{Allowed: []string{"primary"}},
			&FallbackCurbsideWindowCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// FallbackCurbsideWindowView how screens and exports show a fallback curbside window.
type FallbackCurbsideWindowView struct {
	CodeText    string
	Name        string
	Weight      string
	EndsAt      string
	Country     string
	Segment     string
	StatusLabel string
}

func ToFallbackCurbsideWindowView(item *FallbackCurbsideWindow) *FallbackCurbsideWindowView {
	return &FallbackCurbsideWindowView{
		CodeText:    text.Truncate(item.Code, 40),
		Name:        item.Name,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Country:     text.Truncate(item.Country, 80),
		Segment:     item.Segment,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackCurbsideWindowViews(items []*FallbackCurbsideWindow) []*FallbackCurbsideWindowView {
	views := []*FallbackCurbsideWindowView{}
	for _, item := range items {
		views = append(views, ToFallbackCurbsideWindowView(item))
	}
	return views
}

func SumFallbackCurbsideWindowView(view *FallbackCurbsideWindowView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedWeight + float64(parsedEndsAt), nil
}

func FallbackCurbsideWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func FallbackCurbsideWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeFallbackCurbsideWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackCurbsideWindowBudgetFit counts how many amounts fit in a budget of 32303.0, in order.
func FallbackCurbsideWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32303.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
