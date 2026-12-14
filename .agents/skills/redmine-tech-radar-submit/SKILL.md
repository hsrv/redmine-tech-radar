---
name: redmine-tech-radar-submit
description: >-
  Analyze a technology URL (article, GitHub repo, official docs, release notes),
  summarize its features/pros/cons/recommended radar placement, check for duplicates,
  and submit a formatted technology investigation ticket to Redmine via redmine-tech-radar.
  Use when the user provides a URL and wants to register or submit an IT trend to Redmine Tech Radar.
---

# Redmine Tech Radar URL Analysis & Submit Skill

URL から技術情報を分析し、このプロジェクトの `config.yaml`（象限・リング・Markdown/Textile 書式）に合わせた調査チケットを作成・確認のうえ Redmine へ安全に投稿する手順です。

## 前提条件

- リポジトリルートに `config.yaml`（またはテスト時は `-demo`）があること
- 本番 Redmine へ投稿する場合は、環境変数 `REDMINE_API_KEY` が設定されていること（**APIキーをファイルやコマンド引数に直接書かないこと**）
- ビルド済みの `redmine-tech-radar.exe`（未ビルドの場合は `.\build.ps1` で生成）があること

---

## 実行手順

### Step 1: プロジェクト設定（`config.yaml`）の確認
1. ワークスペースに `config.yaml` が存在する場合は読み込み、以下を確認する（存在しない場合は `config.example.yaml` を参照）：
   - `redmine.text_formatting`（`"textile"` なら Textile テンプレート、それ以外は Markdown テンプレートを使用）
   - `mapping.quadrants` の `id` / `name` 一覧
   - `mapping.rings` の `id` / `name` / `description` 一覧
   - `mapping.tags_field_id` / `mapping.movement_field_id` の有無

### Step 2: URL の内容を分析・抽出
1. ユーザーから渡された URL の内容を Web 検索またはページ閲覧で調査し、以下を整理する：
   - **技術名（`name`）**: 簡潔で検索しやすい正式名称（例：`DuckDB`, `OpenTelemetry`, `Bun`）
   - **カテゴリ／象限（`quadrantId`）**: `config.yaml` の `mapping.quadrants` から最も適切な `id` を1つ選択
   - **推奨リング（`ringId`）**: 記事内容と成熟度から初期評価を提案（通常は未検証なら `assess`、実績十分なら `trial` 等）
   - **調査ステータス（`status`）**:
     - URL の内容だけで十分に初期調査がまとまった場合：`investigated` または `investigating`
     - まず候補として登録したい場合：`uninvestigated`
   - **タグ（`tags`）**: 横断検索用の短いタグ 2〜4 個（例：`["ai", "security", "windows"]`）
   - **本文（`description`）**: 書式に応じて以下のテンプレートに沿って構造化して記述する
     - Markdown: [references/template-markdown.md](./references/template-markdown.md)
     - Textile: [references/template-textile.md](./references/template-textile.md)

### Step 3: 下書き JSON の作成と重複チェック（`-dry-run`）
1. 一時的な下書き JSON ファイル（例：スクラッチ領域の `draft-issue.json`）を作成する：
   ```json
   {
     "name": "DuckDB",
     "quadrantId": "platforms",
     "ringId": "assess",
     "status": "uninvestigated",
     "tags": ["analytics", "sql"],
     "movement": "new",
     "description": "## 概要\n..."
   }
   ```
2. 必ず先に `-dry-run` を実行して **既存チケットとの重複チェック** と送信ペイロードを確認する：
   ```powershell
   # config.yaml を使う場合
   .\redmine-tech-radar.exe -config .\config.yaml -post-issue -input <draft.json> -dry-run

   # デモモードで試す場合
   .\redmine-tech-radar.exe -demo -post-issue -input <draft.json> -dry-run
   ```
3. `WARNING: Potential duplicate technologies already registered:` が出た場合は、既存チケットの番号・名称・ステータス・URLをユーザーへ報告し、「新規起票を中止するか」「別技術として続行するか」を確認する。

### Step 4: ユーザーへの下書き提示と承認（必須）
**無断で Redmine へ投稿してはいけない。**
以下の項目を簡潔に提示し、ユーザーの確認・修正要望を待つ：
- 技術名 / 象限 / リング / ステータス / タグ
- 生成した調査レポート本文のプレビュー
- 重複チェックの結果

### Step 5: Redmine への投稿と結果報告
ユーザーから承認を得たら、`-dry-run` を外して投稿を実行する：
```powershell
.\redmine-tech-radar.exe -config .\config.yaml -post-issue -input <draft.json>
```
作成されたチケット番号と Redmine URL をユーザーへ報告し、一時ファイル（`draft.json`）を削除する。

---

## 注意事項（セキュリティ・品質）
- 対象 URL にログイン壁・社内限定アクセス・CAPTCHA がある場合は無理に突破せず、ユーザーに本文の貼り付けを依頼する。
- 記事に書かれていない数値やベンチマーク結果を推測で捏造しない。不明な点は「要検証」と明記する。
- `REDMINE_API_KEY` をチャットログや下書き JSON ファイルへ出力しない。
