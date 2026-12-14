# Redmine Tech Radar

Redmineで管理しているITトレンド・技術調査チケットを、社内メンバー向けに **テクノロジーレーダー形式** で可視化する軽量OSSです。

- **単一バイナリ配布（約8MB）**: Go標準ライブラリ中心＋フロントエンド（TypeScript/Vite）を `go:embed` で同梱。公開先WindowsサーバーにランタイムやDockerは不要です。
- **メンテコスト＆セキュリティ最小設計**: 外部CDN非依存（社内閉域網動作）、APIキーはバックエンドのみ保持、IIS＋Windows認証リバースプロキシ対応。

---

## 主な機能

1. **テクノロジーレーダー表示（自前SVG描画・カラーテーマ変更対応）**
   - **リング（同心円）**: 採用評価フェーズ（例：`Adopt` / `Trial` / `Assess` / `Hold`）
   - **象限（Quadrant）**: 技術カテゴリ（設定ファイルで自由に定義可能）
   - **プロット形状・色**: 調査状況（`調査済み`：丸 / `調査中`：ダイヤ / `未調査`：破線白抜き丸）を一目で判別
   - **色味カスタマイズ**: 画面上のセレクタで5種のカラーテーマ（スタンダード / オーシャンブルー / フォレストグリーン / モノクローム / ダークスレート）を切り替え可能。`config.yaml` の `server.default_theme` や `server.radar_colors` で組織独自の配色も指定できます。
2. **インクリメンタル検索＆フィルタ（「すでに調査済みか」を即確認）**
   - キーワード検索、調査状況・象限・リングによる絞り込み
3. **調査結果の詳細閲覧（Markdown / Textile 両対応）**
   - プロットや一覧をクリックすると、Redmineチケット本文（**Markdown / Textile 自動判別**または設定固定・XSSサニタイズ済み）と調査コメント（ジャーナル）をその場で閲覧でき、元チケットへワンクリック遷移可能
4. **重複チェック付き「調査リクエスト」起票**
   - 検索して未登録の技術があれば、画面から新規チケットを起票可能
   - 入力中に既存技術との類似・重複候補をリアルタイム提示して二重起票を防止
   - 起票時は固定トラッカー・初期ステータス（未調査）を強制し、評価の改ざんを防止

---

## クイックスタート（デモモード）

Redmineサーバーを用意せずに、組み込みサンプルデータで動作を確認できます。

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
- [docs/windows-iis-deploy.md](docs/windows-iis-deploy.md) — Windows / IIS 社内公開ガイド

---

## ライセンス

[MIT License](LICENSE)
