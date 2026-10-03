package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryBasketProfileStatus where a primary basket profile is in its life cycle.
type PrimaryBasketProfileStatus string

const (
	PrimaryBasketProfileStatusOpen     PrimaryBasketProfileStatus = "open"
	PrimaryBasketProfileStatusInReview PrimaryBasketProfileStatus = "in_review"
	PrimaryBasketProfileStatusResolved PrimaryBasketProfileStatus = "resolved"
	PrimaryBasketProfileStatusReopened PrimaryBasketProfileStatus = "reopened"
	PrimaryBasketProfileStatusArchived PrimaryBasketProfileStatus = "archived"
)

// PrimaryBasketProfile is a primary basket profile as the basket team keeps it.
type PrimaryBasketProfile struct {
	Code         string
	Title        string
	Approved     bool
	Version      int
	LeadTimeDays int
	ContactEmail string
	Status       PrimaryBasketProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryBasketProfile) IsTerminal() bool {
	switch p.Status {
	case PrimaryBasketProfileStatusArchived:
		return true
	}
	return false
}

func (p *PrimaryBasketProfile) CanMoveTo(next PrimaryBasketProfileStatus) bool {
	switch p.Status {
	case PrimaryBasketProfileStatusOpen:
		return next == PrimaryBasketProfileStatusResolved || next == PrimaryBasketProfileStatusReopened
	case PrimaryBasketProfileStatusInReview:
		return next == PrimaryBasketProfileStatusResolved || next == PrimaryBasketProfileStatusReopened
	case PrimaryBasketProfileStatusResolved:
		switch next {
		case PrimaryBasketProfileStatusReopened:
			return true
		}
		return false
	case PrimaryBasketProfileStatusReopened:
		return next == PrimaryBasketProfileStatusArchived
	}
	return false
}

func (p *PrimaryBasketProfile) MoveTo(next PrimaryBasketProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary basket profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PrimaryBasketProfile) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PrimaryBasketProfile) WeightedLoad() float64 {
	return math.Round((float64(p.LeadTimeDays)+float64(p.Version))*100) / 100
}

func (p *PrimaryBasketProfile) Copy() *PrimaryBasketProfile {
	return &PrimaryBasketProfile{
		Code:         p.Code,
		Title:        p.Title,
		Approved:     p.Approved,
		Version:      p.Version,
		LeadTimeDays: p.LeadTimeDays,
		ContactEmail: p.ContactEmail,
		Status:       p.Status,
	}
}

func (p *PrimaryBasketProfile) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryBasketProfile starts a primary basket profile in status open.
func NewPrimaryBasketProfile(code string, title string) *PrimaryBasketProfile {
	return &PrimaryBasketProfile{
		Code:         code,
		Title:        title,
		Approved:     false,
		Version:      0,
		LeadTimeDays: 0,
		ContactEmail: "",
		Status:       PrimaryBasketProfileStatusOpen,
	}
}

// PrimaryBasketProfileView how screens and exports show a primary basket profile.
type PrimaryBasketProfileView struct {
	Code             string
	TitleText        string
	Approved         string
	VersionText      string
	LeadTimeDays     string
	ContactEmailText string
	StatusLabel      string
}

func ToPrimaryBasketProfileView(item *PrimaryBasketProfile) *PrimaryBasketProfileView {
	return &PrimaryBasketProfileView{
		Code:             item.Code,
		TitleText:        item.Title,
		Approved:         fmt.Sprintf("%v", item.Approved),
		VersionText:      strconv.Itoa(item.Version),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		ContactEmailText: text.Truncate(item.ContactEmail, 120),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryBasketProfileViews(items []*PrimaryBasketProfile) []*PrimaryBasketProfileView {
	views := []*PrimaryBasketProfileView{}
	for _, item := range items {
		views = append(views, ToPrimaryBasketProfileView(item))
	}
	return views
}

func SumPrimaryBasketProfileView(view *PrimaryBasketProfileView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedLeadTimeDays), nil
}

// PrimaryBasketProfileReport totals of primary basket profiles by title.
type PrimaryBasketProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryBasketProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryBasketProfileReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryBasketProfileReport(title string, items []*PrimaryBasketProfile, clockValue clock.Clock) *PrimaryBasketProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PrimaryBasketProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePrimaryBasketProfile runs the default retry policy against a probe that succeeds late.
func ProbePrimaryBasketProfile() int {
	policy := retry.DefaultPolicy("primary-basket-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PrimaryBasketProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
