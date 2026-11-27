package site

import (
	_ "embed"
	"fmt"
	"html"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/aint/binaryxlens/internal/binaryx"
)

//go:embed index.html
var indexTemplateSrc []byte

var indexNavPlaceholder = []byte("__INDEX_NAV__")

const reportsUpdatedLayout = "2006-01-02 15:04"

type projectRow struct {
	Href             string
	Name             string
	Flag             string
	Props            string
	Labels           []string
	Score            int
	ScoreTier        string
	QuarterYield     string
	YieldMonthPoints []int
}

func WriteIndex(path string, updated time.Time, projects []*binaryx.Project) error {
	payload := []byte(projectLinksHTML(projectRows(projects)))
	return write(path, updated, indexTemplateSrc, indexNavPlaceholder, payload, headerConfig{activePage: "projects"})
}

func projectLinksHTML(projects []projectRow) string {
	var b strings.Builder
	for _, project := range projects {
		var labels strings.Builder
		for _, label := range project.Labels {
			fmt.Fprintf(&labels, `<span class="tag tag-%[1]s" data-i18n="state.%[1]s">%[1]s</span>`, html.EscapeString(label))
		}
		rating := `<span class="rating rating-empty">—</span>`
		if project.Score != -1 {
			rating = fmt.Sprintf(`<span class="rating rating-%s" data-i18n-title="score.note">%d/100</span>`,
				html.EscapeString(project.ScoreTier),
				project.Score,
			)
		}
		score := fmt.Sprintf(`<span class="score-cell"><span class="metric-label" data-i18n="score.label">Score</span>%s</span>`, rating)
		state := ""
		if labels.Len() > 0 {
			state = fmt.Sprintf(`<span class="state-cell"><span class="metric-label" data-i18n="index.state">State</span>%s</span>`, labels.String())
		}
		yield := `<span class="yield-cell"><span class="metric-label" data-i18n="index.currentYield">Current yield</span><span class="yield-value is-unavailable">—</span></span>`
		if project.QuarterYield != "" {
			yield = fmt.Sprintf(`<span class="yield-cell"><span class="metric-label" data-i18n="index.currentYield">Current yield</span><span class="yield-value">%s <small data-i18n="index.quarterYield">annualized (3 mo)</small></span>%s</span>`,
				html.EscapeString(project.QuarterYield), yieldSparklineHTML(project.YieldMonthPoints))
		}
		const projectLinkHTML = `
			<a href="%s">
				<span class="item"><span class="name">%s %s</span><span class="props">%s</span></span>
				%s
				%s
				%s
			</a>`
		fmt.Fprintf(
			&b, projectLinkHTML,
			html.EscapeString(project.Href),
			html.EscapeString(project.Name),
			html.EscapeString(project.Flag),
			html.EscapeString(project.Props),
			score,
			state,
			yield,
		)
	}
	return b.String()
}

func projectRows(projects []*binaryx.Project) []projectRow {
	projectByName := make(map[string]*binaryx.Project, len(projects))
	for _, project := range projects {
		projectByName[project.Name] = project
	}

	names := make([]string, 0, len(projectByName))
	for name := range projectByName {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		li, lj := strings.ToLower(names[i]), strings.ToLower(names[j])
		if li == lj {
			return names[i] < names[j]
		}
		return li < lj
	})

	projectRows := make([]projectRow, 0, len(names))
	for _, name := range names {
		project := projectByName[name]
		properties := project.Properties
		score := project.Score()
		quarterYield, yieldMonthPoints := projectYield(properties)
		projectRow := projectRow{
			Name:             name,
			Href:             ProjectReportsPath + projectReportFile(name),
			Flag:             projectCountryFlag(properties),
			Props:            propertyNames(name, properties),
			Labels:           propertyStateLabels(properties),
			Score:            score,
			ScoreTier:        binaryx.ScoreTier(score),
			QuarterYield:     quarterYield,
			YieldMonthPoints: yieldMonthPoints,
		}
		projectRows = append(projectRows, projectRow)
	}
	return projectRows
}

func projectReportFile(name string) string {
	slug := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	return slug + "_report.html"
}

func projectCountryFlag(properties []*binaryx.Property) string {
	if len(properties) == 0 {
		return ""
	}
	return properties[0].Location.Flag()
}

func propertyNames(projectName string, properties []*binaryx.Property) string {
	if len(properties) == 1 && properties[0].Name == projectName {
		return ""
	}
	names := make([]string, len(properties))
	for i, property := range properties {
		names[i] = property.Name
	}
	return strings.Join(names, " · ")
}

func propertyStateLabels(properties []*binaryx.Property) []string {
	seen := make(map[binaryx.RealEstateState]bool)
	var labels []string
	for _, property := range properties {
		if seen[property.State] {
			continue
		}
		seen[property.State] = true
		labels = append(labels, string(property.State))
	}
	return labels
}

const (
	yieldChartFlatY   = 16
	yieldChartBottomY = 28
	yieldChartHeight  = 24
)

func projectYield(properties []*binaryx.Property) (string, []int) {
	months := make(map[time.Time]*big.Int)
	var value uint
	for _, property := range properties {
		value += property.CurrentValue.Price
		for _, month := range property.RentalProfitMonths {
			key := time.Date(month.Month.Year(), month.Month.Month(), 1, 0, 0, 0, 0, time.UTC)
			if months[key] == nil {
				months[key] = new(big.Int)
			}
			if month.USDT != nil {
				months[key].Add(months[key], month.USDT)
			}
		}
	}
	series := make([]binaryx.RentalProfitMonth, 0, len(months))
	if len(months) > 0 {
		var first, last time.Time
		for month := range months {
			if first.IsZero() || month.Before(first) {
				first = month
			}
			if last.IsZero() || month.After(last) {
				last = month
			}
		}
		for month := first; !month.After(last); month = month.AddDate(0, 1, 0) {
			usdt := months[month]
			if usdt == nil {
				usdt = new(big.Int)
			}
			series = append(series, binaryx.RentalProfitMonth{Month: month, USDT: usdt})
		}
	}
	percent, _, ok := binaryx.TrailingNetRentalYield(series, value, binaryx.YieldTrailingMonths, false)
	if !ok {
		return "", nil
	}
	values := make([]float64, 0, len(series))
	for _, month := range series {
		monthlyYield, valid := binaryx.AllTimeNetRentalYield([]binaryx.RentalProfitMonth{month}, value)
		if valid {
			values = append(values, monthlyYield)
		}
	}
	if len(values) > propertyYieldTrendMonths {
		values = values[len(values)-propertyYieldTrendMonths:]
	}
	points := make([]int, len(values))
	minYield, maxYield := values[0], values[0]
	for _, yield := range values[1:] {
		minYield = math.Min(minYield, yield)
		maxYield = math.Max(maxYield, yield)
	}
	for i, yield := range values {
		points[i] = yieldChartFlatY
		if maxYield != minYield {
			points[i] = yieldChartBottomY - int(math.Round((yield-minYield)/(maxYield-minYield)*yieldChartHeight))
		}
	}
	return fmt.Sprintf("%.1f%%", percent), points
}

func yieldSparklineHTML(points []int) string {
	if len(points) < 2 {
		return ""
	}
	var segments strings.Builder
	for i := 1; i < len(points); i++ {
		x1 := 2 + float64(i-1)*82/float64(len(points)-1)
		x2 := 2 + float64(i)*82/float64(len(points)-1)
		color := "#a6a5a5"
		if points[i] < points[i-1] {
			color = "#26954f"
		} else if points[i] > points[i-1] {
			color = "#cf291d"
		}
		fmt.Fprintf(&segments, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="%s"/>`, x1, points[i-1], x2, points[i], color)
	}
	return fmt.Sprintf(`<span class="yield-trend"><svg viewBox="0 0 86 34" preserveAspectRatio="none" role="img" data-i18n-aria="index.yieldTrendAria"><g fill="none" stroke-width="1.5" stroke-linecap="round">%s</g></svg></span>`, segments.String())
}
