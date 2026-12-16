# Windows 社内公開・IISリバースプロキシ構築ガイド

本アプリはフロントエンドを同梱した単一実行ファイル（`redmine-tech-radar.exe`）として動作するため、公開先Windowsサーバーに Node.js・Python・Docker などをインストールする必要はありません。

---

## 1. Redmine側の準備（最小権限Botアカウント）

セキュリティリスクを最小化するため、個人の管理者アカウントではなく**専用システムアカウント**を使用してください。

1. Redmineの「管理」→「ユーザー」から専用アカウント（例：`tech-radar-bot`）を作成し、APIキーを発行する
2. 「管理」→「ロールと権限」から専用ロール（例：`TechRadarBot`）を作成し、以下の権限のみを付与する：
   - `チケットの閲覧`
   - `チケットの追加`（※閲覧専用にする場合はチェックを外し、`config.yaml` で `allow_create: false` に設定）
   - `チケットの編集`（※「+1 気になる」投票機能を使う場合のみ。不要なら付与せず `allow_vote: false` に設定）
   - **付与しない権限**：`チケットの削除`、Wiki編集、プロジェクト管理 等
3. ITトレンド管理用の **1プロジェクトのみ** に `tech-radar-bot` を上記ロールで追加する

---

## 2. アプリ配置と設定

例として `C:\apps\redmine-tech-radar\` に以下を配置します：
- `redmine-tech-radar.exe`
- `config.yaml`（`config.example.yaml` をコピーして編集）

`config.yaml` の `redmine.api_key` は空欄のままにし、Windowsのシステム環境変数（またはサービス起動環境変数）として `REDMINE_API_KEY` を設定することを推奨します。

バージョン確認は `.\redmine-tech-radar.exe -version` または起動後の `GET /api/health` で行えます。

```yaml
server:
  listen: "127.0.0.1:8080"  # IISリバースプロキシ配下では 127.0.0.1 を推奨
```

---

## 3. Windowsサービス化（常駐起動）

NSSM（Non-Sucking Service Manager）や WinSW を利用すると簡単にWindowsサービス化できます。

### NSSM の例
```powershell
nssm install RedmineTechRadar "C:\apps\redmine-tech-radar\redmine-tech-radar.exe" "-config" "C:\apps\redmine-tech-radar\config.yaml"
nssm set RedmineTechRadar AppDirectory "C:\apps\redmine-tech-radar"
nssm set RedmineTechRadar AppEnvironmentExtra "REDMINE_API_KEY=your_bot_api_key_here"
nssm start RedmineTechRadar
```

---

## 4. IIS リバースプロキシ ＋ Windows認証（推奨）

IISを前面に立てることで、アプリ本体に認証機能を持たせずに **社内Active DirectoryによるWindows認証** と **HTTPS（SSL終端）** を実現できます。

### 前提モジュール
IISに以下の公式拡張をインストールします：
- **URL Rewrite**
- **Application Request Routing (ARR)**（サーバーファーム設定で「Enable proxy」を有効化）

### `web.config` の例（IISサイトルートに配置）
```xml
<?xml version="1.0" encoding="UTF-8"?>
<configuration>
  <system.webServer>
    <rewrite>
      <rules>
        <rule name="ReverseProxyToTechRadar" stopProcessing="true">
          <match url="(.*)" />
          <action type="Rewrite" url="http://127.0.0.1:8080/{R:1}" />
        </rule>
      </rules>
    </rewrite>
  </system.webServer>
</configuration>
```

### 認証設定（IISマネージャー）
1. 対象サイトの「認証」を開く
2. **匿名認証**：無効
3. **Windows認証**：有効
4. 必要に応じて「承認規則」で特定のADセキュリティグループのみ許可する
5. 認証ユーザー名をアプリへ連携する場合は、IIS URL Rewrite の許可サーバー変数に `HTTP_X_REMOTE_USER` を追加し、`{LOGON_USER}` を転送したうえで `config.yaml` に `server.trusted_user_header: "X-Remote-User"` を設定します（ユーザー名自動入力およびユーザー単位のレート制限に利用されます）。

---

## 5. 社内LAN直接公開（IISを使わないシンプル構成）

IISを使わず社内LAN内のみで直接公開する場合：
1. `config.yaml` で `server.listen: "0.0.0.0:8080"` に設定
2. Windows Defender ファイアウォールで TCP 8080 番ポートの受信を**社内IPセグメントのみ**に制限する

---

## 6. Microsoft Teams 週次ダイジェスト通知（Windows タスクスケジューラ）

毎週決まった曜日（例：月曜 9:00）に、以下の内容を Teams チャネルへ Adaptive Card で自動投稿できます：
1. 今週更新された「調査済み」技術
2. 今週「`<カスタムフィールド名>`」が動いた技術（※移動があった週のみ自動表示）
3. 未調査で「気になる (+1)」票が多い技術 トップN
4. 今週新しく追加された技術
5. 今週アーカイブされた技術（※アーカイブがあった週のみ自動表示）

### 事前テスト（dry-run）
```powershell
$env:REDMINE_API_KEY = "your_bot_api_key_here"
.\redmine-tech-radar.exe -config .\config.yaml -notify-digest -dry-run
```

### タスクスケジューラ登録用コマンド例
環境変数 `REDMINE_API_KEY` および `DIGEST_WEBHOOK_URL`（Teams Workflows Webhook URL）を設定したうえで、以下のコマンドを週次実行します：
```powershell
C:\apps\redmine-tech-radar\redmine-tech-radar.exe -config C:\apps\redmine-tech-radar\config.yaml -notify-digest
```
