package drawerschedule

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

// RegionalCashDrawerManifestStatus where a regional cash drawer manifest is in its life cycle.
type RegionalCashDrawerManifestStatus string

const (
	RegionalCashDrawerManifestStatusNew     RegionalCashDrawerManifestStatus = "new"
	RegionalCashDrawerManifestStatusQueued  RegionalCashDrawerManifestStatus = "queued"
	RegionalCashDrawerManifestStatusRunning RegionalCashDrawerManifestStatus = "running"
	RegionalCashDrawerManifestStatusDone    RegionalCashDrawerManifestStatus = "done"
	RegionalCashDrawerManifestStatusFailed  RegionalCashDrawerManifestStatus = "failed"
)

// RegionalCashDrawerManifest is a regional cash drawer manifest. Its code is unique within a tenant.
type RegionalCashDrawerManifest struct {
	Code      string
	Title     string
	UnitPrice float64
	Limit     int
	PromoCode string
	ShelfCode string
	Locale    string
	Status    RegionalCashDrawerManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCashDrawerManifest) IsTerminal() bool {
	switch r.Status {
	case RegionalCashDrawerManifestStatusFailed:
		return true
	}
	return false
}

func (r *RegionalCashDrawerManifest) CanMoveTo(next RegionalCashDrawerManifestStatus) bool {
	switch r.Status {
	case RegionalCashDrawerManifestStatusNew:
		switch next {
		case RegionalCashDrawerManifestStatusFailed:
			return true
		}
		return false
	case RegionalCashDrawerManifestStatusQueued:
		return next == RegionalCashDrawerManifestStatusRunning
	case RegionalCashDrawerManifestStatusRunning:
		switch next {
		case RegionalCashDrawerManifestStatusDone:
			return true
		}
		return false
	case RegionalCashDrawerManifestStatusDone:
		switch next {
		case RegionalCashDrawerManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCashDrawerManifest) MoveTo(next RegionalCashDrawerManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional cash drawer manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCashDrawerManifest) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RegionalCashDrawerManifest) ProjectedTotal() float64 {
	return math.Round(r.UnitPrice*float64(r.Limit)*100) / 100
}

func (r *RegionalCashDrawerManifest) Copy() *RegionalCashDrawerManifest {
	return &RegionalCashDrawerManifest{
		Code:      r.Code,
		Title:     r.Title,
		UnitPrice: r.UnitPrice,
		Limit:     r.Limit,
		PromoCode: r.PromoCode,
		ShelfCode: r.ShelfCode,
		Locale:    r.Locale,
		Status:    r.Status,
	}
}

func (r *RegionalCashDrawerManifest) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalCashDrawerManifest starts a regional cash drawer manifest in status new.
func NewRegionalCashDrawerManifest(code string, title string) *RegionalCashDrawerManifest {
	return &RegionalCashDrawerManifest{
		Code:      code,
		Title:     title,
		UnitPrice: 0.0,
		Limit:     0,
		PromoCode: "",
		ShelfCode: "",
		Locale:    "",
		Status:    RegionalCashDrawerManifestStatusNew,
	}
}

// RegionalCashDrawerManifestView how screens and exports show a regional cash drawer manifest.
type RegionalCashDrawerManifestView struct {
	Code        string
	TitleText   string
	UnitPrice   string
	Limit       string
	PromoCode   string
	ShelfCode   string
	Locale      string
	StatusLabel string
}

func ToRegionalCashDrawerManifestView(item *RegionalCashDrawerManifest) *RegionalCashDrawerManifestView {
	return &RegionalCashDrawerManifestView{
		Code:        item.Code,
		TitleText:   item.Title,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Limit:       strconv.Itoa(item.Limit),
		PromoCode:   text.Truncate(item.PromoCode, 40),
		ShelfCode:   item.ShelfCode,
		Locale:      item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCashDrawerManifestViews(items []*RegionalCashDrawerManifest) []*RegionalCashDrawerManifestView {
	views := []*RegionalCashDrawerManifestView{}
	for _, item := range items {
		views = append(views, ToRegionalCashDrawerManifestView(item))
	}
	return views
}

func SumRegionalCashDrawerManifestView(view *RegionalCashDrawerManifestView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedUnitPrice + float64(parsedLimit), nil
}

// RegionalCashDrawerManifestReport totals of regional cash drawer manifests by locale.
type RegionalCashDrawerManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCashDrawerManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCashDrawerManifestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalCashDrawerManifestReport(title string, items []*RegionalCashDrawerManifest, clockValue clock.Clock) *RegionalCashDrawerManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &RegionalCashDrawerManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RegionalCashDrawerManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeRegionalCashDrawerManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
