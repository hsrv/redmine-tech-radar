package redmine

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"time"

	"github.com/hsrv/redmine-tech-radar/internal/config"
	"github.com/hsrv/redmine-tech-radar/internal/model"
)

// DemoProvider serves in-memory sample data so users can evaluate the UI without Redmine.
type DemoProvider struct {
	mu     sync.RWMutex
	cfg    *config.Config
	nextID int
	items  map[int]model.TechItemDetail
	order  []int
}

func NewDemoProvider(cfg *config.Config) *DemoProvider {
	now := time.Now()
	seed := []model.TechItemDetail{
		{
			TechItem: model.TechItem{
				ID:                  101,
				Name:                "Go (Standard Library)",
				Summary:             "Windows単一バイナリ配布と長期メンテナンス性に優れるバックエンド言語",
				QuadrantID:          "languages",
				RingID:              "adopt",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"backend", "binary"},
				Movement:            model.MovementUp,
				Votes:               5,
				CreatedOn:           now.Add(-90 * 24 * time.Hour),
				UpdatedOn:           now.Add(-48 * time.Hour),
				IsRecentlyUpdated:   true,
				RedmineURL:          "https://redmine.example.local/issues/101",
			},
			Description: "## 調査概要\nWindows社内サーバー向けにランタイム不要の単一 `.exe` を配布する用途で評価。\n\n### メリット\n- 標準ライブラリのみでHTTPサーバーを構築可能\n- 外部依存が少なく脆弱性対応コストが低い\n- 後方互換性が高く長期運用に強い\n\n### 構成図（埋め込み画像サンプル）\n![社内公開構成図](iis-reverse-proxy-arch.png)\n\n### 結論\n社内ツール・APIプロキシ開発の標準選択肢として **Adopt** 推奨。",
			Author:      "佐藤",
			AssignedTo:  "鈴木",
			Journals: []model.Journal{
				{ID: 1, Author: "鈴木", Notes: "Windows Server 2022 + IIS リバースプロキシ構成で動作確認済み。メモリ消費は約18MB。", CreatedOn: now.Add(-24 * time.Hour)},
			},
			Attachments: []model.Attachment{
				{ID: 501, Filename: "go-single-binary-benchmark.pdf", Filesize: 428512, ContentType: "application/pdf", Description: "メモリ・起動速度ベンチマーク資料", Author: "鈴木", CreatedOn: now.Add(-24 * time.Hour), URL: "https://redmine.example.local/attachments/501"},
				{ID: 502, Filename: "iis-reverse-proxy-arch.png", Filesize: 184320, ContentType: "image/png", Description: "社内公開構成図", Author: "佐藤", CreatedOn: now.Add(-36 * time.Hour), URL: "https://redmine.example.local/attachments/502"},
			},
			Relations: []model.RelatedItem{
				{ID: 104, RelationType: "relates", RedmineURL: "https://redmine.example.local/issues/104"},
				{ID: 999, RelationType: "relates", Name: "PoC: 社内ツール基盤移行", RedmineURL: "https://redmine.example.local/issues/999"},
			},
		},
		{
			TechItem: model.TechItem{
				ID:                  102,
				Name:                "TypeScript 5.x",
				Summary:             "型安全なフロントエンド開発の標準言語",
				QuadrantID:          "languages",
				RingID:              "adopt",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"frontend"},
				UpdatedOn:           now.Add(-72 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/102",
			},
			Description: "## 調査概要\n既存JSプロジェクトの保守性向上のため調査。\n\n### 結論\n新規フロントエンド開発では必須採用（Adopt）。",
			Author:      "高橋",
			AssignedTo:  "高橋",
		},
		{
			TechItem: model.TechItem{
				ID:                  103,
				Name:                "HTMX",
				Summary:             "HTML属性ベースでSPAを使わずインタラクティブなUIを構築する軽量ライブラリ",
				QuadrantID:          "languages",
				RingID:              "trial",
				InvestigationStatus: model.StatusInvestigating,
				RedmineStatusName:   "進行中",
				Tags:                []string{"frontend", "ssr"},
				Movement:            model.MovementUp,
				Votes:               3,
				CreatedOn:           now.Add(-40 * 24 * time.Hour),
				UpdatedOn:           now.Add(-12 * time.Hour),
				IsRecentlyUpdated:   true,
				RedmineURL:          "https://redmine.example.local/issues/103",
			},
			Description: "## 調査目的\n管理画面系アプリでフロントエンドのビルド複雑性を下げられるか検証中。\n\n### 検証項目\n- Go `html/template` との組み合わせ\n- 複雑なフォーム・状態管理の限界点",
			Author:      "田中",
			AssignedTo:  "伊藤",
			Journals: []model.Journal{
				{ID: 2, Author: "伊藤", Notes: "プロトタイプ作成中。一覧の検索・絞り込みは非常に簡潔に書けた。", CreatedOn: now.Add(-6 * time.Hour)},
			},
		},
		{
			TechItem: model.TechItem{
				ID:                  104,
				Name:                "IIS ARR Reverse Proxy",
				Summary:             "Windows認証とHTTPS終端をIISに集約する社内公開パターン",
				QuadrantID:          "platforms",
				RingID:              "adopt",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"windows", "security"},
				UpdatedOn:           now.Add(-96 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/104",
			},
			Description: "h2. 調査概要（Textile記法サンプル）\n\n社内Webアプリごとに認証機能を実装するリスクを避けるため、*IIS + ARR* によるリバースプロキシ構成を検証。\n\nh3. 評価項目\n\n|_. 項目 |_. 評価 |_. 備考 |\n| Windows認証 (AD連携) | ◎ | アプリ側コード変更不要 |\n| SSL証明書管理 | ◎ | IISで一元管理可能 |\n\n* 設定ファイルは @web.config@ に配置\n* 参考: \"Microsoft IIS ARR 公式ドキュメント\":https://learn.microsoft.com/\n\nbq. セキュリティ・運用両面で *Adopt* 推奨。",
			Author:      "渡辺",
			AssignedTo:  "渡辺",
		},
		{
			TechItem: model.TechItem{
				ID:                  105,
				Name:                "Podman Desktop",
				Summary:             "Docker Desktop代替のルートレスコンテナ環境",
				QuadrantID:          "platforms",
				RingID:              "trial",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"container"},
				UpdatedOn:           now.Add(-120 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/105",
			},
			Description: "## 調査概要\nライセンスコスト削減のため Docker Desktop の代替として検証。\n\n### 結果\n基本操作は互換性が高いが、一部Composeプラグインで差異あり。希望チームでの **Trial** を推奨。",
			Author:      "山本",
		},
		{
			TechItem: model.TechItem{
				ID:                  106,
				Name:                "OpenTelemetry",
				Summary:             "ログ・メトリクス・トレースの統合オブザーバビリティ標準",
				QuadrantID:          "tools",
				RingID:              "trial",
				InvestigationStatus: model.StatusInvestigating,
				RedmineStatusName:   "進行中",
				Tags:                []string{"observability"},
				UpdatedOn:           now.Add(-20 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/106",
			},
			Description: "## 調査目的\n複数マイクロサービス間の障害調査時間を短縮するため導入検証中。",
			Author:      "中村",
			AssignedTo:  "小林",
		},
		{
			TechItem: model.TechItem{
				ID:                  107,
				Name:                "Vite",
				Summary:             "高速なフロントエンドビルドツール",
				QuadrantID:          "tools",
				RingID:              "adopt",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"build"},
				UpdatedOn:           now.Add(-150 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/107",
			},
			Description: "## 調査概要\nWebpackからの移行検証。開発サーバー起動・ビルド時間が大幅に短縮され、設定も簡素化。",
			Author:      "加藤",
		},
		{
			TechItem: model.TechItem{
				ID:                  108,
				Name:                "MCP (Model Context Protocol)",
				Summary:             "AIエージェントと社内ツール・DBを標準接続するプロトコル",
				QuadrantID:          "techniques",
				RingID:              "assess",
				InvestigationStatus: model.StatusInvestigating,
				RedmineStatusName:   "進行中",
				Tags:                []string{"ai", "agent"},
				Movement:            model.MovementNew,
				Votes:               7,
				CreatedOn:           now.Add(-5 * 24 * time.Hour),
				UpdatedOn:           now.Add(-5 * time.Hour),
				IsNew:               true,
				RedmineURL:          "https://redmine.example.local/issues/108",
			},
			Description: "## 調査目的\nRedmineや社内ドキュメントをAIエージェントから安全に参照する仕組みとして評価中。\n\n### 確認中のリスク\n- 権限昇格防止・読み取り専用スコープ設計\n- 社内閉域網での利用可否",
			Author:      "吉田",
			AssignedTo:  "吉田",
			Relations: []model.RelatedItem{
				{ID: 109, RelationType: "relates", RedmineURL: "https://redmine.example.local/issues/109"},
			},
		},
		{
			TechItem: model.TechItem{
				ID:                  109,
				Name:                "Local LLM (On-Premise RAG)",
				Summary:             "社外へデータを出さずに社内文書検索を行うオンプレミスRAG構成",
				QuadrantID:          "techniques",
				RingID:              "assess",
				InvestigationStatus: model.StatusUninvestigated,
				RedmineStatusName:   "新規",
				Tags:                []string{"ai", "rag", "security"},
				Movement:            model.MovementNew,
				Votes:               4,
				CreatedOn:           now.Add(-2 * 24 * time.Hour),
				UpdatedOn:           now.Add(-2 * time.Hour),
				IsNew:               true,
				RedmineURL:          "https://redmine.example.local/issues/109",
			},
			Description: "## 調査リクエスト\n機密情報を含む設計書を扱うため、オンプレミスGPUサーバーでのLocal LLM＋RAGの現実的なコストと精度を調査したい。",
			Author:      "山田",
		},
		{
			TechItem: model.TechItem{
				ID:                  110,
				Name:                "jQuery (Legacy)",
				Summary:             "新規案件での採用は見送り、既存保守のみ継続",
				QuadrantID:          "languages",
				RingID:              "hold",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "完了",
				Tags:                []string{"legacy"},
				Movement:            model.MovementDown,
				Votes:               0,
				CreatedOn:           now.Add(-240 * time.Hour),
				UpdatedOn:           now.Add(-240 * time.Hour),
				RedmineURL:          "https://redmine.example.local/issues/110",
			},
			Description: "## 評価結果\n新規開発での採用理由は薄く、標準DOM APIまたはTypeScript構成を推奨するため **Hold**。",
			Author:      "佐藤",
		},
		{
			TechItem: model.TechItem{
				ID:                  111,
				Name:                "Bun Runtime",
				Summary:             "All-in-one JavaScriptランタイム・パッケージマネージャ",
				QuadrantID:          "platforms",
				RingID:              "assess",
				InvestigationStatus: model.StatusUninvestigated,
				RedmineStatusName:   "新規",
				Tags:                []string{"javascript"},
				Movement:            model.MovementNew,
				Votes:               2,
				CreatedOn:           now.Add(-1 * time.Hour),
				UpdatedOn:           now.Add(-1 * time.Hour),
				IsNew:               true,
				RedmineURL:          "https://redmine.example.local/issues/111",
			},
			Description: "## 調査リクエスト\nWindows環境での安定性とCIビルド高速化の効果を確認したい。",
			Author:      "井上",
		},
		{
			TechItem: model.TechItem{
				ID:                  112,
				Name:                "Bower (Archived)",
				Summary:             "フロントエンドパッケージマネージャ（開発終了・npm/Viteへ移行済み）",
				QuadrantID:          "tools",
				RingID:              "hold",
				InvestigationStatus: model.StatusInvestigated,
				RedmineStatusName:   "アーカイブ",
				Tags:                []string{"legacy", "frontend"},
				Movement:            model.MovementNone,
				Votes:               0,
				CreatedOn:           now.Add(-400 * 24 * time.Hour),
				UpdatedOn:           now.Add(-380 * 24 * time.Hour),
				Archived:            true,
				RedmineURL:          "https://redmine.example.local/issues/112",
			},
			Description: "## アーカイブ理由\n公式に非推奨となり、社内プロジェクトでもすべて npm / Vite へ移行完了したためアーカイブ。",
			Author:      "佐藤",
		},
	}

	p := &DemoProvider{
		cfg:    cfg,
		nextID: 113,
		items:  make(map[int]model.TechItemDetail, len(seed)),
		order:  make([]int, 0, len(seed)),
	}
	for _, it := range seed {
		p.items[it.ID] = it
		p.order = append(p.order, it.ID)
	}
	return p
}

func (d *DemoProvider) ListItems(_ context.Context) ([]model.TechItem, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	res := make([]model.TechItem, 0, len(d.order))
	for _, id := range d.order {
		res = append(res, d.items[id].TechItem)
	}
	return res, nil
}

func (d *DemoProvider) GetItemDetail(_ context.Context, id int) (*model.TechItemDetail, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	it, ok := d.items[id]
	if !ok {
		return nil, fmt.Errorf("item %d not found", id)
	}
	copyVal := it
	return &copyVal, nil
}

func (d *DemoProvider) CreateItem(_ context.Context, req model.CreateItemRequest) (*model.TechItem, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	id := d.nextID
	d.nextID++

	quadrantID := req.QuadrantID
	if quadrantID == "" {
		quadrantID = d.cfg.Mapping.Quadrants[0].ID
	}
	ringID := req.RingID
	if ringID == "" {
		ringID = d.cfg.Mapping.Rings[len(d.cfg.Mapping.Rings)-1].ID
	}
	invStatus := model.StatusUninvestigated
	redmineStatus := "新規"
	switch strings.ToLower(strings.TrimSpace(req.Status)) {
	case "investigated":
		invStatus = model.StatusInvestigated
		redmineStatus = "完了"
	case "investigating":
		invStatus = model.StatusInvestigating
		redmineStatus = "進行中"
	}
	desc := buildRequestDescription(req, d.cfg.Redmine.TextFormatting)

	detail := model.TechItemDetail{
		TechItem: model.TechItem{
			ID:                  id,
			Name:                strings.TrimSpace(req.Name),
			Summary:             extractSummary(desc),
			QuadrantID:          quadrantID,
			RingID:              ringID,
			InvestigationStatus: invStatus,
			RedmineStatusName:   redmineStatus,
			Tags:                req.Tags,
			Movement:            model.MovementNew,
			Votes:               1,
			CreatedOn:           time.Now(),
			UpdatedOn:           time.Now(),
			IsNew:               true,
			RedmineURL:          fmt.Sprintf("https://redmine.example.local/issues/%d", id),
		},
		Description: desc,
		Author:      strings.TrimSpace(req.Requester),
	}
	d.items[id] = detail
	d.order = append([]int{id}, d.order...)

	item := detail.TechItem
	return &item, nil
}

func (d *DemoProvider) VoteItem(_ context.Context, id int, _ string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	it, ok := d.items[id]
	if !ok {
		return 0, fmt.Errorf("item %d not found", id)
	}
	it.Votes++
	d.items[id] = it
	return it.Votes, nil
}

func (d *DemoProvider) GetAttachmentContent(_ context.Context, id int) ([]byte, string, string, error) {
	if id != 502 {
		return nil, "", "", fmt.Errorf("demo attachment %d not found or not an image", id)
	}
	// Generate a clean sample PNG diagram on the fly using Go standard library.
	img := image.NewRGBA(image.Rect(0, 0, 420, 140))
	bg := color.RGBA{R: 238, G: 245, B: 253, A: 255}
	box := color.RGBA{R: 59, G: 130, B: 246, A: 255}
	box2 := color.RGBA{R: 56, G: 168, B: 124, A: 255}
	for y := 0; y < 140; y++ {
		for x := 0; x < 420; x++ {
			img.Set(x, y, bg)
		}
	}
	drawRect := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.Set(x, y, c)
			}
		}
	}
	drawRect(24, 40, 140, 100, box)
	drawRect(160, 68, 250, 72, color.RGBA{R: 100, G: 116, B: 139, A: 255})
	drawRect(268, 40, 396, 100, box2)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", "", err
	}
	return buf.Bytes(), "image/png", "iis-reverse-proxy-arch.png", nil
}
