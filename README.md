# Redmine Tech Radar

Redmineで管理しているITトレンド・技術調査チケットを、社内メンバー向けに **テクノロジーレーダー形式** で可視化する軽量OSSです。

- **紹介ページ（LP）**: https://hsrv.github.io/redmine-tech-radar/

![Redmine Tech Radar Demo](docs/images/demo-screen.png)

- **単一バイナリ配布（約8MB）**: Go標準ライブラリ中心＋フロントエンド（TypeScript/Vite）を `go:embed` で同梱。公開先WindowsサーバーにランタイムやDockerは不要です。
- **メンテコスト＆セキュリティ最小設計**: 外部CDN非依存（社内閉域網動作）、APIキーはバックエンドのみ保持、IIS＋Windows認証リバースプロキシ対応。

---

## 主な機能

1. **テクノロジーレーダー表示（自前SVG描画・象限ズーム・カラーテーマ＆配色ピッカー）**
   - **リング（同心円）**: 採用評価フェーズ（例：`Adopt` / `Trial` / `Assess` / `Hold`）
   - **象限（Quadrant）**: 技術カテゴリ（設定ファイルで自由に定義可能）。**象限名をクリックすると1象限を拡大表示**でき、技術が増えても重なりなく閲覧できます。
   - **プロット形状・色**: 調査状況（`調査済み`：丸 / `調査中`：ダイヤ / `未調査`：破線白抜き丸）＋移動インジケータ（`▲`昇格 / `▼`降格 / `●`新着）を一目で判別
   - **色味カスタマイズ＆ダークモード**: アプリ全体のライト／ダークモード切替（OS設定自動連動）、5種のレーダー配色プリセット、画面上の **「配色調整」カラーピッカー**（`config.yaml` 用YAMLコピー対応）を内蔵
   - **多言語対応（日本語 / 英語）**: ブラウザ言語自動判定＋右上の **「設定 ▾」** メニューから即座にUIとエクスポート出力を切り替え可能
   - **エクスポート**: タイトル・出力日・凡例入りの **SVG / 高精細PNG** 画像保存、フィルタ中の一覧を **Markdown表コピー / Excel対応BOM付きCSV** で出力可能
   - **ブランディング・アーカイブ**: `server.nickname`（短縮タイトル）・`server.icon`（絵文字 / ローカル画像 / URL）設定、および `archived` ステータスによる過去技術のアーカイブ管理（通常非表示・検索時およびチェックON時のみ表示）に対応
2. **進捗サマリー＆インクリメンタル検索・タグ絞り込み**
   - 調査済み率のプログレスバーと直近更新件数を表示
   - キーワード検索、調査状況・象限・リング・横断タグ（`#タグ`）での絞り込み、更新日順／投票数順ソートに対応
   - **URL共有（ディープリンク）**: 選択中の技術や検索条件をURLに反映し、詳細パネルの「URLコピー」からチャット等へ即共有可能
3. **調査結果・添付資料・関連チケットの詳細閲覧（Markdown / Textile 両対応）＆「気になる (+1)」投票**
   - Redmineチケット本文（**Markdown / Textile 自動判別**または設定固定・XSSサニタイズ済み）、**添付画像の本文インライン表示**、**添付ファイル（調査資料・PDF・図表）**、**関連チケット（`relations`：レーダー内技術はそのまま詳細遷移、外部チケットはRedmineリンク）**、調査コメント（ジャーナル）を閲覧可能
   - 未調査・関心のある技術に「+1 気になる」投票して調査の優先度付けに活用可能（`allow_vote` で無効化可）
4. **重複チェック付き「調査リクエスト」起票（IIS認証ユーザー自動反映対応）**
   - 検索して未登録の技術があれば、画面から新規チケットを起票可能
   - 入力中に既存技術との類似・重複候補をリアルタイム提示して二重起票を防止
   - IISリバースプロキシの認証ヘッダー連携（信頼プロキシIP限定）でリクエスト者名を自動入力可能
5. **運用・導入・通知・AI入力補助 Skill サポート**
   - **GitHub Copilot / Agent Skill 配布（検索用・投稿用2種）**：画面右上の **「設定 ▾」** メニューから、① **検索用 Skill**（`redmine-tech-radar-search.zip`）と ② **投稿用 Skill**（`redmine-tech-radar-submit.zip`）をフォルダ構造入り ZIP でワンクリックダウンロード可能。解凍して `.github/skills/` または `%USERPROFILE%\.copilot\skills\` へ置くだけで GitHub Copilot の Agent Skill としてそのまま動作します。
   - **`config.yaml` 自動生成コマンド**：`.\redmine-tech-radar.exe -discover-redmine -redmine-url https://redmine.example.local -project tech-trends -out config.yaml`
   - 設定診断・バージョン確認コマンド：`.\redmine-tech-radar.exe -config .\config.yaml -check-config` / `-version`
   - **週次ダイジェスト通知 CLI（Microsoft Teams Adaptive Card）**：`.\redmine-tech-radar.exe -config .\config.yaml -notify-digest`（`-dry-run` で送信前プレビュー可）
   - GitHub Actions による自動テスト＆タグ（`v*`）プッシュ時の Windows `.exe` / ZIP / `SHA256SUMS.txt` 自動リリース

---

## 利用前提・準備するもの

### 必須
| 項目 | 要件・準備するもの |
| --- | --- |
| **Redmine バージョン** | **Redmine 4.x / 5.x / 6.x**（標準の REST API のみ使用。プラグイン不要） |
| **Redmine 側の設定** | 管理画面 → 設定 → API で **「REST による Web サービスを有効にする」** を ON にすること |
| **Redmine アカウント / API キー** | 対象プロジェクトの閲覧権限を持つアカウントと API キー（個人アカウントでも動作しますが、最小権限の専用 Bot アカウントを推奨） |
| **公開サーバー** | Windows 64bit（Windows Server / Windows 10・11）。リリース版バイナリ（`.exe`）を使う場合、**Go / Node.js / Docker 等のランタイムは不要** |
| **利用者ブラウザ** | モダンブラウザ（Edge / Chrome / Firefox / Safari 最新版） |

### 任意（利用する機能に応じて準備）
| 用途 | 準備するもの |
| --- | --- |
| 画面からの調査リクエスト起票・投票 | 上記 Redmine アカウントへの「チケットの追加」「チケットの編集」権限 |
| 社内 Windows 認証・HTTPS 公開 | IIS（URL Rewrite / Application Request Routing モジュール） |
| Microsoft Teams 週次ダイジェスト通知 | Teams Workflows の Webhook URL |
| 投稿用 Copilot / Agent Skill の利用 | 利用メンバー個人の `REDMINE_API_KEY`（検索用 Skill は不要） |
| ソースコードからの自前ビルド | Go 1.24 以上、Node.js 20 以上 |

---

## クイックスタート（デモモード）

Redmineサーバーを用意せずに、組み込みサンプルデータで動作を確認できます。

### リリース版バイナリを使う場合（ビルド不要）
1. [GitHub Releases](https://github.com/hsrv/redmine-tech-radar/releases) から `redmine-tech-radar-windows-amd64.zip` をダウンロードして展開します。
2. PowerShell で起動します：

```powershell
.\redmine-tech-radar.exe -demo
```

### ソースからビルドする場合
```powershell
# 1. ビルド（Node.js + Go が必要）
.\build.ps1

# 2. デモモードで起動
.\redmine-tech-radar.exe -demo
```

ブラウザで `http://127.0.0.1:8080` を開くとサンプルレーダーが表示されます。

---

## Redmine と連携して起動する

1. `config.example.yaml` を `config.yaml` にコピーし、RedmineのURL・プロジェクトID・カスタムフィールドID・ステータスIDを設定します。
2. Redmineの専用BotアカウントのAPIキーを環境変数に設定して起動します。

```powershell
$env:REDMINE_API_KEY = "your_redmine_bot_api_key"
.\redmine-tech-radar.exe -config .\config.yaml
```

Windowsサービス化や **IISリバースプロキシ＋Windows認証** の設定手順、Redmine側の最小権限設計については [docs/windows-iis-deploy.md](docs/windows-iis-deploy.md) を参照してください。

---

## ドキュメント

- [REQUIREMENTS.md](REQUIREMENTS.md) — 要件定義書
- [DESIGN.md](DESIGN.md) — 詳細設計書（ディレクトリ構成・設定スキーマ・API仕様）
- [docs/redmine-setup-guide.md](docs/redmine-setup-guide.md) — Redmine プロジェクト作成・セットアップ例
- [docs/windows-iis-deploy.md](docs/windows-iis-deploy.md) — Windows / IIS 社内公開ガイド

---

## 使用 OSS（Third-Party Open Source Software）

メンテナンスコストとセキュリティリスクを最小化するため、外部依存を極限まで絞っています（**フロントエンドのランタイム外部依存は 0 件**です）。

| OSS 名 | 用途 | 区分 | ライセンス |
| --- | --- | --- | --- |
| [Go](https://go.dev/) | バックエンドサーバー・単一バイナリ実行環境（標準ライブラリ中心） | ランタイム / ビルド | BSD-3-Clause |
| [gopkg.in/yaml.v3](https://github.com/go-yaml/yaml) | `config.yaml` の YAML パース | バックエンド依存 | MIT / Apache-2.0 |
| [TypeScript](https://www.typescriptlang.org/) | フロントエンド型チェック・実装 | ビルド時のみ（devDependency） | Apache-2.0 |
| [Vite](https://vite.dev/) | フロントエンドバンドル（ビルド成果物を `go:embed` で同梱） | ビルド時のみ（devDependency） | MIT |

---

## ライセンス

[MIT License](LICENSE)
