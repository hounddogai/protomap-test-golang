package plan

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

// RegionalShrinkReviewStatus where a regional shrink review is in its life cycle.
type RegionalShrinkReviewStatus string

const (
	RegionalShrinkReviewStatusDraft     RegionalShrinkReviewStatus = "draft"
	RegionalShrinkReviewStatusPending   RegionalShrinkReviewStatus = "pending"
	RegionalShrinkReviewStatusActive    RegionalShrinkReviewStatus = "active"
	RegionalShrinkReviewStatusSuspended RegionalShrinkReviewStatus = "suspended"
	RegionalShrinkReviewStatusClosed    RegionalShrinkReviewStatus = "closed"
)

// RegionalShrinkReview is the record of a regional shrink review and its current status.
type RegionalShrinkReview struct {
	Code       string
	Label      string
	Maximum    float64
	Weight     float64
	BasketSize int
	Amount     float64
	Source     string
	Rate       float64
	VendorID   string
	Score      float64
	Status     RegionalShrinkReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalShrinkReview) IsTerminal() bool {
	switch r.Status {
	case RegionalShrinkReviewStatusClosed:
		return true
	}
	return false
}

func (r *RegionalShrinkReview) CanMoveTo(next RegionalShrinkReviewStatus) bool {
	switch r.Status {
	case RegionalShrinkReviewStatusDraft:
		switch next {
		case RegionalShrinkReviewStatusActive, RegionalShrinkReviewStatusClosed:
			return true
		}
		return false
	case RegionalShrinkReviewStatusPending:
		return next == RegionalShrinkReviewStatusActive
	case RegionalShrinkReviewStatusActive:
		switch next {
		case RegionalShrinkReviewStatusSuspended:
			return true
		}
		return false
	case RegionalShrinkReviewStatusSuspended:
		switch next {
		case RegionalShrinkReviewStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalShrinkReview) MoveTo(next RegionalShrinkReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional shrink review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalShrinkReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional shrink review", r.Code)
}

func (r *RegionalShrinkReview) NetVolume() float64 {
	return math.Round(r.Amount*r.Weight*100) / 100
}

func (r *RegionalShrinkReview) Copy() *RegionalShrinkReview {
	return &RegionalShrinkReview{
		Code:       r.Code,
		Label:      r.Label,
		Maximum:    r.Maximum,
		Weight:     r.Weight,
		BasketSize: r.BasketSize,
		Amount:     r.Amount,
		Source:     r.Source,
		Rate:       r.Rate,
		VendorID:   r.VendorID,
		Score:      r.Score,
		Status:     r.Status,
	}
}

func (r *RegionalShrinkReview) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRegionalShrinkReview starts a regional shrink review in status draft.
func NewRegionalShrinkReview(code string, label string) *RegionalShrinkReview {
	return &RegionalShrinkReview{
		Code:       code,
		Label:      label,
		Maximum:    0.0,
		Weight:     0.0,
		BasketSize: 0,
		Amount:     0.0,
		Source:     "",
		Rate:       0.0,
		VendorID:   "",
		Score:      0.0,
		Status:     RegionalShrinkReviewStatusDraft,
	}
}

// RegionalShrinkReviewView how screens and exports show a regional shrink review.
type RegionalShrinkReviewView struct {
	CodeText     string
	Label        string
	Maximum      string
	Weight       string
	BasketSize   string
	Amount       string
	Source       string
	Rate         string
	VendorIDText string
	Score        string
	StatusLabel  string
}

func ToRegionalShrinkReviewView(item *RegionalShrinkReview) *RegionalShrinkReviewView {
	return &RegionalShrinkReviewView{
		CodeText:     text.Truncate(item.Code, 64),
		Label:        item.Label,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Source:       item.Source,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		VendorIDText: item.VendorID,
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalShrinkReviewViews(items []*RegionalShrinkReview) []*RegionalShrinkReviewView {
	views := []*RegionalShrinkReviewView{}
	for _, item := range items {
		views = append(views, ToRegionalShrinkReviewView(item))
	}
	return views
}

func SumRegionalShrinkReviewView(view *RegionalShrinkReviewView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedMaximum + parsedWeight + float64(parsedBasketSize), nil
}

func MergeRegionalShrinkReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeRegionalShrinkReview runs the default retry policy against a probe that succeeds late.
func ProbeRegionalShrinkReview() int {
	policy := retry.DefaultPolicy("regional-shrink-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RegionalShrinkReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
