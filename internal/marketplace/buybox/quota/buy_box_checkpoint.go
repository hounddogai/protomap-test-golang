package quota

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxCheckpointStatus where a buy box checkpoint is in its life cycle.
type BuyBoxCheckpointStatus string

const (
	BuyBoxCheckpointStatusCreated   BuyBoxCheckpointStatus = "created"
	BuyBoxCheckpointStatusValidated BuyBoxCheckpointStatus = "validated"
	BuyBoxCheckpointStatusPublished BuyBoxCheckpointStatus = "published"
	BuyBoxCheckpointStatusRetired   BuyBoxCheckpointStatus = "retired"
)

// BuyBoxCheckpoint is a buy box checkpoint as the buy box team keeps it.
type BuyBoxCheckpoint struct {
	Code            string
	Label           string
	GraceDays       int
	ReorderPoint    int
	Title           string
	Segment         string
	DurationMinutes int
	Discount        float64
	Minimum         float64
	Summary         string
	Status          BuyBoxCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxCheckpoint) IsTerminal() bool {
	switch b.Status {
	case BuyBoxCheckpointStatusRetired:
		return true
	}
	return false
}

func (b *BuyBoxCheckpoint) CanMoveTo(next BuyBoxCheckpointStatus) bool {
	switch b.Status {
	case BuyBoxCheckpointStatusCreated:
		return next == BuyBoxCheckpointStatusValidated
	case BuyBoxCheckpointStatusValidated:
		switch next {
		case BuyBoxCheckpointStatusPublished, BuyBoxCheckpointStatusRetired:
			return true
		}
		return false
	case BuyBoxCheckpointStatusPublished:
		return next == BuyBoxCheckpointStatusRetired
	}
	return false
}

func (b *BuyBoxCheckpoint) MoveTo(next BuyBoxCheckpointStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box checkpoint %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", b.Code, b.Label)
}

func (b *BuyBoxCheckpoint) WeightedValue() float64 {
	return math.Round((b.Discount-float64(b.ReorderPoint))*100) / 100
}

func (b *BuyBoxCheckpoint) Copy() *BuyBoxCheckpoint {
	return &BuyBoxCheckpoint{
		Code:            b.Code,
		Label:           b.Label,
		GraceDays:       b.GraceDays,
		ReorderPoint:    b.ReorderPoint,
		Title:           b.Title,
		Segment:         b.Segment,
		DurationMinutes: b.DurationMinutes,
		Discount:        b.Discount,
		Minimum:         b.Minimum,
		Summary:         b.Summary,
		Status:          b.Status,
	}
}

func (b *BuyBoxCheckpoint) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBuyBoxCheckpoint starts a buy box checkpoint in status created.
func NewBuyBoxCheckpoint(code string, label string) *BuyBoxCheckpoint {
	return &BuyBoxCheckpoint{
		Code:            code,
		Label:           label,
		GraceDays:       0,
		ReorderPoint:    0,
		Title:           "",
		Segment:         "",
		DurationMinutes: 0,
		Discount:        0.0,
		Minimum:         0.0,
		Summary:         "",
		Status:          BuyBoxCheckpointStatusCreated,
	}
}

// BuyBoxCheckpointRule is a rule a buy box checkpoint must pass. Check returns its problems, or none.
type BuyBoxCheckpointRule interface {
	Check(item *BuyBoxCheckpoint) []string
}

type BuyBoxCheckpointRequiredCodeRule struct {
	Message string
}

var _ BuyBoxCheckpointRule = (*BuyBoxCheckpointRequiredCodeRule)(nil)

func (b *BuyBoxCheckpointRequiredCodeRule) Check(item *BuyBoxCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxCheckpointDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxCheckpointRule = (*BuyBoxCheckpointDiscountRangeRule)(nil)

func (b *BuyBoxCheckpointDiscountRangeRule) Check(item *BuyBoxCheckpoint) []string {
	value := item.Discount
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxCheckpointAllowedSegmentRule struct {
	Allowed []string
}

var _ BuyBoxCheckpointRule = (*BuyBoxCheckpointAllowedSegmentRule)(nil)

func (b *BuyBoxCheckpointAllowedSegmentRule) Check(item *BuyBoxCheckpoint) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is duplicated", item.Segment)}
	}
	return []string{}
}

type BuyBoxCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ BuyBoxCheckpointRule = (*BuyBoxCheckpointCodeLengthRule)(nil)

func (b *BuyBoxCheckpointCodeLengthRule) Check(item *BuyBoxCheckpoint) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BuyBoxCheckpointValidator runs every rule of a buy box checkpoint.
type BuyBoxCheckpointValidator struct {
	Rules []BuyBoxCheckpointRule
}

func (b *BuyBoxCheckpointValidator) Validate(item *BuyBoxCheckpoint) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxCheckpointValidator) RequireValid(item *BuyBoxCheckpoint) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxCheckpointValidator) ValidateAll(items []*BuyBoxCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxCheckpointValidator() *BuyBoxCheckpointValidator {
	return &BuyBoxCheckpointValidator{
		Rules: []BuyBoxCheckpointRule{
			&BuyBoxCheckpointRequiredCodeRule{Message: "buy box checkpoint needs an entry"},
			&BuyBoxCheckpointDiscountRangeRule{Min: 1.1, Max: 4039.9},
			&BuyBoxCheckpointAllowedSegmentRule{Allowed: []string{"adaptive"}},
			&BuyBoxCheckpointCodeLengthRule{MaxLength: 1000},
		},
	}
}

// BuyBoxCheckpointView how screens and exports show a buy box checkpoint.
type BuyBoxCheckpointView struct {
	Code                string
	Label               string
	GraceDays           string
	ReorderPoint        string
	Title               string
	Segment             string
	DurationMinutesText string
	Discount            string
	MinimumText         string
	Summary             string
	StatusLabel         string
}

func ToBuyBoxCheckpointView(item *BuyBoxCheckpoint) *BuyBoxCheckpointView {
	return &BuyBoxCheckpointView{
		Code:                text.Truncate(item.Code, 80),
		Label:               text.Truncate(item.Label, 40),
		GraceDays:           strconv.Itoa(item.GraceDays),
		ReorderPoint:        strconv.Itoa(item.ReorderPoint),
		Title:               text.Truncate(item.Title, 120),
		Segment:             text.Truncate(item.Segment, 80),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Discount:            strconv.FormatFloat(item.Discount, 'f', 2, 64),
		MinimumText:         strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Summary:             item.Summary,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxCheckpointViews(items []*BuyBoxCheckpoint) []*BuyBoxCheckpointView {
	views := []*BuyBoxCheckpointView{}
	for _, item := range items {
		views = append(views, ToBuyBoxCheckpointView(item))
	}
	return views
}

func SumBuyBoxCheckpointView(view *BuyBoxCheckpointView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedReorderPoint) + float64(parsedDurationMinutes), nil
}

// ClassifyBuyBoxCheckpoint names the band a buy box checkpoint score falls in.
func ClassifyBuyBoxCheckpoint(score float64) string {
	if score < 3.7 {
		return "minimal"
	}
	if score < 18.4 {
		return "low"
	}
	return "watch"
}

func BuyBoxCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
