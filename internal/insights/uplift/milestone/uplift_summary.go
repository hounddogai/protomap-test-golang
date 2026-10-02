package milestone

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftSummaryStatus where a uplift summary is in its life cycle.
type UpliftSummaryStatus string

const (
	UpliftSummaryStatusOpen     UpliftSummaryStatus = "open"
	UpliftSummaryStatusInReview UpliftSummaryStatus = "in_review"
	UpliftSummaryStatusResolved UpliftSummaryStatus = "resolved"
	UpliftSummaryStatusReopened UpliftSummaryStatus = "reopened"
	UpliftSummaryStatusArchived UpliftSummaryStatus = "archived"
)

// UpliftSummary is the record of a uplift summary and its current status.
type UpliftSummary struct {
	Code      string
	Title     string
	Ratio     float64
	Unit      string
	Name      string
	Notes     string
	Threshold float64
	Status    UpliftSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftSummary) IsTerminal() bool {
	switch u.Status {
	case UpliftSummaryStatusArchived:
		return true
	}
	return false
}

func (u *UpliftSummary) CanMoveTo(next UpliftSummaryStatus) bool {
	switch u.Status {
	case UpliftSummaryStatusOpen:
		return next == UpliftSummaryStatusArchived
	case UpliftSummaryStatusInReview:
		return next == UpliftSummaryStatusResolved
	case UpliftSummaryStatusResolved:
		return next == UpliftSummaryStatusArchived
	case UpliftSummaryStatusReopened:
		switch next {
		case UpliftSummaryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftSummary) MoveTo(next UpliftSummaryStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift summary %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftSummary) Label() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Title)
}

func (u *UpliftSummary) WeightedExposure() float64 {
	return math.Round(u.Ratio*u.Threshold*100) / 100
}

func (u *UpliftSummary) Copy() *UpliftSummary {
	return &UpliftSummary{
		Code:      u.Code,
		Title:     u.Title,
		Ratio:     u.Ratio,
		Unit:      u.Unit,
		Name:      u.Name,
		Notes:     u.Notes,
		Threshold: u.Threshold,
		Status:    u.Status,
	}
}

func (u *UpliftSummary) GroupKey() string {
	return text.Normalize(u.Unit)
}

// NewUpliftSummary starts a uplift summary in status open.
func NewUpliftSummary(code string, title string) *UpliftSummary {
	return &UpliftSummary{
		Code:      code,
		Title:     title,
		Ratio:     0.0,
		Unit:      "",
		Name:      "",
		Notes:     "",
		Threshold: 0.0,
		Status:    UpliftSummaryStatusOpen,
	}
}

// UpliftSummaryView how screens and exports show a uplift summary.
type UpliftSummaryView struct {
	CodeText    string
	Title       string
	RatioText   string
	Unit        string
	NameText    string
	NotesText   string
	Threshold   string
	StatusLabel string
}

func ToUpliftSummaryView(item *UpliftSummary) *UpliftSummaryView {
	return &UpliftSummaryView{
		CodeText:    text.Truncate(item.Code, 40),
		Title:       item.Title,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Unit:        item.Unit,
		NameText:    item.Name,
		NotesText:   text.Truncate(item.Notes, 40),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftSummaryViews(items []*UpliftSummary) []*UpliftSummaryView {
	views := []*UpliftSummaryView{}
	for _, item := range items {
		views = append(views, ToUpliftSummaryView(item))
	}
	return views
}

func SumUpliftSummaryView(view *UpliftSummaryView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedRatio + parsedThreshold, nil
}

// ProbeUpliftSummary runs the default retry policy against a probe that succeeds late.
func ProbeUpliftSummary() int {
	policy := retry.DefaultPolicy("uplift-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func UpliftSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
