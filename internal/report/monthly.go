package report

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/metrics"
	"github.com/hsrv/redmine-tech-radar/internal/model"
	"github.com/hsrv/redmine-tech-radar/internal/redmine"
)

// MonthRow holds combined monthly Redmine activity and Tech Radar access/skew metrics.
type MonthRow struct {
	Month                 string
	Created               int
	UniqueAuthors         int
	AuthorTop3SharePct    int
	Investigated          int
	Comments              int
	UniqueCommenters      int
	CommenterTop3SharePct int
	RadarViews            int
	DetailViews           int
	UniqueViewers         int
	ViewerTop3SharePct    int
}

// CollectDetails fetches item details (authors & journals) for items active within the report window.
func CollectDetails(ctx context.Context, provider redmine.Provider, items []model.TechItem, windowStart time.Time) []model.TechItemDetail {
	var candidates []model.TechItem
	for _, it := range items {
		if (!it.CreatedOn.IsZero() && !it.CreatedOn.Before(windowStart)) ||
			(!it.UpdatedOn.IsZero() && !it.UpdatedOn.Before(windowStart)) {
			candidates = append(candidates, it)
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	results := make([]model.TechItemDetail, len(candidates))
	const maxConcurrency = 5
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup

	for i, it := range candidates {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, item model.TechItem) {
			defer wg.Done()
			defer func() { <-sem }()
			detail, err := provider.GetItemDetail(ctx, item.ID)
			if err != nil || detail == nil {
				results[idx] = model.TechItemDetail{TechItem: item}
				return
			}
			results[idx] = *detail
		}(i, it)
	}
	wg.Wait()
	return results
}

// BuildMonthlyReport aggregates monthly Redmine activity and Tech Radar access/skew metrics.
func BuildMonthlyReport(details []model.TechItemDetail, store *metrics.Store, now time.Time, months int) []MonthRow {
	if months <= 0 {
		months = 6
	}
	if months > 36 {
		months = 36
	}

	firstOfCurrent := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthKeys := make([]string, months)
	idxByMonth := make(map[string]int, months)
	for i := 0; i < months; i++ {
		m := firstOfCurrent.AddDate(0, -(months - 1 - i), 0)
		key := m.Format("2006-01")
		monthKeys[i] = key
		idxByMonth[key] = i
	}

	authorCounts := make([]map[string]int, months)
	commenterCounts := make([]map[string]int, months)
	for i := 0; i < months; i++ {
		authorCounts[i] = make(map[string]int)
		commenterCounts[i] = make(map[string]int)
	}

	rows := make([]MonthRow, months)
	for i, key := range monthKeys {
		rows[i].Month = key
	}

	for _, d := range details {
		if !d.CreatedOn.IsZero() {
			if idx, ok := idxByMonth[d.CreatedOn.In(now.Location()).Format("2006-01")]; ok {
				rows[idx].Created++
				author := strings.TrimSpace(d.Author)
				if author == "" {
					author = "unknown"
				}
				authorCounts[idx][author]++
			}
		}

		if !d.Archived && d.InvestigationStatus == model.StatusInvestigated && !d.UpdatedOn.IsZero() {
			if idx, ok := idxByMonth[d.UpdatedOn.In(now.Location()).Format("2006-01")]; ok {
				rows[idx].Investigated++
			}
		}

		for _, j := range d.Journals {
			if strings.TrimSpace(j.Notes) == "" || j.CreatedOn.IsZero() {
				continue
			}
			if idx, ok := idxByMonth[j.CreatedOn.In(now.Location()).Format("2006-01")]; ok {
				rows[idx].Comments++
				author := strings.TrimSpace(j.Author)
				if author == "" {
					author = "unknown"
				}
				commenterCounts[idx][author]++
			}
		}
	}

	for i, key := range monthKeys {
		rows[i].UniqueAuthors, rows[i].AuthorTop3SharePct = metrics.TopNShare(authorCounts[i], 3)
		rows[i].UniqueCommenters, rows[i].CommenterTop3SharePct = metrics.TopNShare(commenterCounts[i], 3)

		if store != nil {
			ms := store.Snapshot(key)
			rows[i].RadarViews = ms.RadarViews
			rows[i].DetailViews = ms.DetailViews
			viewerCounts := make(map[string]int, len(ms.Users))
			for u, uc := range ms.Users {
				if v := uc.TotalViews(); v > 0 {
					viewerCounts[u] = v
				}
			}
			rows[i].UniqueViewers, rows[i].ViewerTop3SharePct = metrics.TopNShare(viewerCounts, 3)
		}
	}

	return rows
}

func formatSkew(unique, top3Pct int) string {
	if unique == 0 {
		return "-"
	}
	return fmt.Sprintf("%d人 (%d%%)", unique, top3Pct)
}

// FormatMarkdown renders the monthly trend report as a GitHub-flavored Markdown table.
func FormatMarkdown(rows []MonthRow) string {
	var b strings.Builder
	b.WriteString("| 月 | 新規起票 | 起票者数 (上位3名%) | 調査完了 | コメント | 関与人数 (上位3名%) | レーダー閲覧 | 詳細閲覧 | 閲覧人数 (上位3名%) |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |\n")
	for _, r := range rows {
		b.WriteString(fmt.Sprintf("| %s | %d | %s | %d | %d | %s | %d | %d | %s |\n",
			r.Month,
			r.Created,
			formatSkew(r.UniqueAuthors, r.AuthorTop3SharePct),
			r.Investigated,
			r.Comments,
			formatSkew(r.UniqueCommenters, r.CommenterTop3SharePct),
			r.RadarViews,
			r.DetailViews,
			formatSkew(r.UniqueViewers, r.ViewerTop3SharePct),
		))
	}
	b.WriteString("\n※ 上位3名% はアクション総数に占める上位3名の割合です（低いほどチーム全体に分散しています）。\n")
	return b.String()
}

// FormatCSV renders the monthly trend report as CSV for Excel / BI tools.
func FormatCSV(rows []MonthRow) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"month",
		"created",
		"unique_authors",
		"author_top3_share_pct",
		"investigated",
		"comments",
		"unique_commenters",
		"commenter_top3_share_pct",
		"radar_views",
		"detail_views",
		"unique_viewers",
		"viewer_top3_share_pct",
	})
	for _, r := range rows {
		_ = w.Write([]string{
			r.Month,
			strconv.Itoa(r.Created),
			strconv.Itoa(r.UniqueAuthors),
			strconv.Itoa(r.AuthorTop3SharePct),
			strconv.Itoa(r.Investigated),
			strconv.Itoa(r.Comments),
			strconv.Itoa(r.UniqueCommenters),
			strconv.Itoa(r.CommenterTop3SharePct),
			strconv.Itoa(r.RadarViews),
			strconv.Itoa(r.DetailViews),
			strconv.Itoa(r.UniqueViewers),
			strconv.Itoa(r.ViewerTop3SharePct),
		})
	}
	w.Flush()
	return buf.String()
}
