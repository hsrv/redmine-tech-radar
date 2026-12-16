# Redmine Tech Radar 詳細設計書

## 1. ディレクトリ構成

```text
redmine-tech-radar/
├── cmd/
│   └── server/
│       └── main.go              # エントリーポイント（フラグ処理・起動・Graceful Shutdown）
├── internal/
│   ├── config/
│   │   └── config.go            # YAML設定読み込み・環境変数上書き・バリデーション
│   ├── model/
│   │   └── radar.go             # ドメインモデル（RadarData, TechItem, Journal 等）
│   ├── redmine/
│   │   ├── client.go            # Redmine REST API クライアント（SSRF防止・排他制御・メモ化）
│   │   ├── mapper.go            # Redmine Issue <-> TechItem マッピング・履歴からの移動自動判定
│   │   ├── discover.go          # Redmine メタ情報取得・config.yaml 自動生成
│   │   └── demo.go              # デモモード用モックデータ（Redmine接続なしで試用可能）
│   ├── cache/
│   │   └── cache.go             # スレッドセーフなインメモリTTLキャッシュ（singleflight・世代管理）
│   ├── digest/
│   │   └── digest.go            # Microsoft Teams Adaptive Card 週次ダイジェスト生成・送信
│   └── server/
│       ├── server.go            # HTTPルーター・セキュリティヘッダー・ウォームアップ・静的配信
│       ├── handlers.go          # APIハンドラー（一覧・詳細・画像プロキシ・起票・投票・更新）
│       └── ratelimit.go         # 起票・投票API向け簡易レートリミッター
├── web/                         # フロントエンド（TypeScript + Vite）
│   ├── index.html
│   ├── package.json
│   ├── tsconfig.json
│   ├── vite.config.ts
│   └── src/
│       ├── main.ts              # アプリ初期化・状態管理
│       ├── api.ts               # バックエンドAPIクライアント
│       ├── types.ts             # 型定義
│       ├── i18n.ts              # 日本語 / 英語 多言語定義
│       ├── themes.ts            # レーダー配色テーマ定義
│       ├── export.ts            # SVG / PNG / Markdown / CSV / Copilot Skill ZIP 生成
│       ├── radarSvg.ts          # 依存ゼロの自前SVGテクノロジーレーダー描画
│       ├── markdown.ts          # Markdown / Textile→安全HTMLレンダラー（XSSサニタイズ内蔵）
│       └── style.css            # スタイルシート（ライト / ダーク対応・外部CDN非依存）
├── web_embed.go                 # go:embed web/dist による静的アセット埋め込み
├── config.example.yaml          # 設定ファイルのサンプル
├── docs/
│   ├── redmine-setup-guide.md   # Redmine プロジェクト作成・セットアップ例
│   └── windows-iis-deploy.md    # Windowsサービス化・IISリバースプロキシ手順
├── go.mod
├── Makefile / build.ps1         # ビルドスクリプト（単一 .exe 生成）
├── REQUIREMENTS.md
├── DESIGN.md
└── README.md
```

---

## 2. 設定ファイル仕様（`config.yaml`）

- 機密情報（`redmine.api_key`）は環境変数 `REDMINE_API_KEY` で上書き可能とし、設定ファイルへの直書きを避ける運用を推奨する。
- `demo_mode: true` にすると、Redmineサーバーなしで組み込みサンプルデータを使ってUIや起票フローを動作検証できる。

```yaml
server:
  listen: "127.0.0.1:8080"       # IISリバースプロキシ配下なら 127.0.0.1 推奨。LAN直接公開なら 0.0.0.0:8080
  base_path: ""                  # サブパス公開時用（例: "/radar"）
  title: "IT Trend Tech Radar"   # 画面ヘッダーに表示するタイトル

demo_mode: false                 # true の場合、Redmineに接続せずサンプルデータで動作

redmine:
  base_url: "https://redmine.example.local"
  api_key: ""                    # 空の場合は環境変数 REDMINE_API_KEY を参照
  project_id: "tech-trends"      # Redmineプロジェクト識別子または数値ID
  tracker_id: 1                  # 対象トラッカーID（例: 技術調査）
  timeout_seconds: 15
  cache_ttl_seconds: 300         # レーダー一覧キャッシュの有効期間（秒）
  allow_create: true             # 画面からの新規調査リクエスト起票を許可するか
  create_default_status_id: 1    # 起票時に強制適用する初期ステータスID（例: 未調査）
  create_rate_limit_per_min: 10  # IPあたりの1分間起票上限

mapping:
  # 象限（Quadrant）の定義（最大4象限・時計回りに配置）
  quadrant_source: "custom_field" # "custom_field" または "category"
  quadrant_field_id: 10           # custom_field の場合のID
  quadrants:
    - id: "languages"
      name: "Languages & Frameworks"
      redmine_value: "Languages & Frameworks"
    - id: "platforms"
      name: "Platforms & Infra"
      redmine_value: "Platforms & Infra"
    - id: "tools"
      name: "Tools"
      redmine_value: "Tools"
    - id: "techniques"
      name: "Techniques & AI"
      redmine_value: "Techniques & AI"

  # リング（Ring = 採用評価）の定義（内側から外側へ配置）
  ring_field_id: 11
  rings:
    - id: "adopt"
      name: "Adopt"
      description: "実案件での積極採用を推奨"
      redmine_value: "Adopt"
    - id: "trial"
      name: "Trial"
      description: "小規模・検証案件での試行を推奨"
      redmine_value: "Trial"
    - id: "assess"
      name: "Assess"
      description: "価値・リスクを調査・評価中"
      redmine_value: "Assess"
    - id: "hold"
      name: "Hold"
      description: "新規採用は見送り・注意が必要"
      redmine_value: "Hold"

  # 調査状況（Redmineステータス名またはIDでマッピング）
  statuses:
    uninvestigated:
      label: "未調査"
      redmine_status_ids: [1]
    investigating:
      label: "調査中"
      redmine_status_ids: [2]
    investigated:
      label: "調査済み"
      redmine_status_ids: [3, 5]
```

---

## 3. バックエンド REST API 仕様

すべて JSON 形式。エラー時は `{ "error": "message" }` を返す。

| メソッド | パス | 概要 |
| --- | --- | --- |
| `GET` | `/api/health` | ヘルスチェック（`{ "status": "ok", "version": "v0.3.0", "demoMode": false }`） |
| `GET` | `/api/meta` | レーダーの基本メタ情報（タイトル・象限・リング・ステータス・テキスト書式）を返却 |
| `GET` | `/api/icon` | `server.icon` にローカル画像が設定されている場合の画像配信 |
| `GET` | `/api/radar` | レーダー描画用の全設定と技術アイテム一覧を返却（singleflight 付きキャッシュ利用） |
| `GET` | `/api/items/{id}` | 指定チケットの詳細（本文・添付資料・関連チケット・コメント/ジャーナル・Redmine元URL）を取得 |
| `GET` | `/api/attachments/{id}` | Redmine チケット添付画像（PNG/JPEG/GIF/WebP）のインライン表示用プロキシ |
| `POST` | `/api/items` | 新規調査リクエスト起票（`allow_create: true` 時のみ有効）。起票後キャッシュを即時無効化 |
| `POST` | `/api/items/{id}/vote` | 「+1 気になる」投票（`allow_vote: true` 時のみ有効・排他制御＋`lock_version` リトライ対応） |
| `POST` | `/api/refresh` | インメモリキャッシュを手動クリアし、次回リクエストでRedmineから最新情報を再取得 |

### `POST /api/items` リクエスト仕様
```json
{
  "name": "Bun",
  "quadrantId": "platforms",
  "reason": "Node.js代替としてのビルド高速化を検証したい",
  "referenceUrl": "https://bun.sh/",
  "requester": "山田"
}
```
- バリデーション：
  - `name`: 必須、1〜120文字
  - `reason`: 任意、最大2000文字
  - `referenceUrl`: 任意、`http://` または `https://` で始まるURLのみ許可（`javascript:` 等を拒否）
  - `requester`: 任意、最大60文字
- Redmineへの起票内容：
  - `project_id`, `tracker_id`, `status_id` はすべてサーバー設定の固定値を強制適用（クライアントからの改ざん不可）
  - `ring` は最も外側のリング（または未設定）とし、評価の勝手な設定を防止

---

## 4. フロントエンド画面設計

### レイアウト
1. **トップヘッダー**: アプリタイトル、デモモードバッジ（該当時）、手動リフレッシュボタン、「+ 調査リクエスト」ボタン
2. **メインエリア（2カラム構成・レスポンシブ）**:
   - **左カラム（検索・フィルタ＆リスト）**:
     - インクリメンタル検索ボックス（「技術名・キーワードで調査済みか確認...」）
     - 調査状況フィルタチップ（すべて / 未調査 / 調査中 / 調査済み）
     - リング・象限ドロップダウン
     - 一致件数表示と技術リスト（0件時は「この技術はまだ登録されていません → 調査リクエストを起票する」ボタンを表示）
   - **右カラム（テクノロジーレーダー SVG）**:
     - 同心円（リング）＋十字線（象限）＋決定論的配置アルゴリズム（同一IDならリロードしてもプロット位置がブレない）
     - プロット形状・色で調査状況を表現：
       - **調査済み**: 塗りつぶし円（緑系／象限アクセント）
       - **調査中**: 二重リング／ダイヤ型（アンバー系）
       - **未調査**: 破線／白抜き円（スレートグレー系）
     - ホバーでツールチップ表示、クリックで詳細パネルを開く
3. **詳細スライドパネル（ドロワー）**:
   - 技術名、象限・リング・調査状況バッジ、更新日時
   - チケット本文（安全なMarkdownレンダリング）
   - 調査コメント（ジャーナル）一覧
   - 「Redmineで開く（編集・コメント追記）」外部リンクボタン
4. **調査リクエスト起票モーダル**:
   - 技術名入力時に既存アイテムから**類似・部分一致候補をリアルタイム表示**（「すでに登録されている可能性があります」警告＋クリックで詳細確認）
   - 送信成功後、レーダーを自動更新し新規アイテムを選択表示

---

## 5. セキュリティ対策チェックリスト

- [x] APIキーはバックエンドのみ保持・レスポンスやログに出力しない
- [x] HTTPレスポンスヘッダー付与（`Content-Security-Policy`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`）
- [x] Redmine接続先は設定ファイルの `base_url` に固定（SSRF防止）
- [x] 外部CDN（Google Fonts / unpkg 等）を一切使用しない
- [x] Markdownレンダリング時のHTMLエスケープ＋許可スキーム限定（`http:`, `https:` のみ）
- [x] 起票APIへの入力サイズ制限（`http.MaxBytesReader`）とレート制限
