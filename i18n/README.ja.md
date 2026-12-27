# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / **日本語** / [Türkçe](README.tr.md)

> この文書は英語版 README の翻訳です。内容が異なる場合は、英語版が正しいものとします。この翻訳は機械によるもので、日本語を母語とする人の確認をまだ受けていません。修正の提案を歓迎します。

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag は、本物の API キーやパスワードを AI ツールから遠ざけます。**

プロジェクトのファイルには、`ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3` のようなランダムな**マスク**（mask）が入ります。本物の値は**元の値**（original）と呼び、自分のマシンにあるローカルの**保管庫**（vault）に置きます。元の値が保管庫から出るのは、あなたが承認した送信先に送るときと、あなた自身がパスフレーズを入力して取り出すときだけです。

ですから、AI コーディングツールが `.env` を読んでも、`printenv` を実行しても、設定を自分のコンテキストに貼り付けても、git にコミットしても、手に入るのはマスクです。マスクでは何も開けません。

![ターミナルの画面録画です。.env ファイルに、架空のシークレットが 2 つ表示されています。claimtag import .env を実行すると、同じファイルの中身が、ctag_ で始まる 2 つのマスクに変わります。次に、Claude Code にプロジェクトのデプロイを頼みます。Claude Code は .env を読み、2 つのマスクを受け取ります。続いて ~/.aws/credentials を開こうとしますが、claimtag が拒否します。](../docs/media/demo.gif)
*2 つのシークレットがマスクに変わります。Claude Code がこのファイルを読むと、マスクを受け取ります。保護対象のファイルを開こうとすると、claimtag が拒否します。（[同じ内容の動画](../docs/media/demo.mp4)）*

まだ保管庫に入っていないシークレットも探します。探すのは、18 種類の AI コーディングツールに入れるフック（ツールが処理の前後に別のプログラムを呼び出す仕組み）、AI モデルのサービスの手前に置くゲート（gate：送られる内容を調べる中継点）、チャットサイトで動くブラウザ拡張機能です。毎回のコミットとプッシュの前にも、エディタの中でも探します。

> **状態：初期段階。** バージョン 0.1 で、開発者は 1 人です。外部によるセキュリティレビューはまだ受けていません。テストしているシステムは Linux で、macOS と Windows への対応は実験的なものです。「何も漏れない」と約束できるツールはなく、claimtag もその約束はしません。頼りにする前に、[claimtag で防げないこと](#what-this-does-not-stop)を読んでください。

## <a name="contents"></a>目次

- [こんな人に向いています](#who-it-is-for)
- [1 分でわかる問題の概要](#the-problem-in-one-minute)
- [仕組み](#how-it-works)
- [2 分で試してみる](#see-it-in-two-minutes)
- [実際の画面](#what-it-looks-like)
- [インストール](#install)：[Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [アンインストール](#remove-it)
- [使い始める](#first-steps)
- [ツールと連携する](#connect-your-tools)
- [普段使うコマンド](#everyday-commands)
- [含まれているもの](#what-is-in-the-box)
- [Linux、macOS、Windows の比較](#linux-macos-and-windows-compared)
- [claimtag で防げないこと](#what-this-does-not-stop)
- [主張をどう確かめているか](#how-the-claims-are-checked)
- [よくある質問](#questions)

## <a name="who-it-is-for"></a>こんな人に向いています

| こんな人に | claimtag が役立つ点 |
| --- | --- |
| **AI を使って開発していて、セキュリティにはまだ慣れていない人**（Claude Code、Codex、Copilot などのツールを使う「バイブコーディング」） | シークレットがどのように漏れるのかを学ばなくても、キーを AI の手の届かないところに置いておけます。最初に、いくつかのコマンドを一度実行します。その後は、`.env` に入っているのはマスクで、アプリは引き続き動きます。 |
| **ログや設定をチャットサイトに貼り付ける開発者** | 貼り付け、入力、ドロップ、添付をするときに、ブラウザの中でシークレットをマスクします。シークレットのように見えるだけのものについては、どうするかを尋ねます。 |
| **チームやクライアントのプロジェクトで作業する人** | コミットした設定ファイルや共有した設定ファイルを無害なものにします。git、スクリーンショット、チケットにマスクが載っていても、それで開けるものはありません。 |
| **オープンソースプロジェクトのメンテナー** | 自分のパッケージ公開用トークンを、AI ツールが読むファイルに置いておくことなく、リポジトリで AI ツールを動かせます。 |
| **ツールが何をしたかを把握しておきたい人** | どのプログラムが保管庫に何を求め、何を受け取ったかをログに残します。ログにシークレットが入ることはありません。 |

暗号の知識は必要ありません。コードを大きく変える必要もありません。アプリで変えるのは、呼び出すアドレスだけです。プロバイダーの代わりに、保管庫の中でローカルに動くブローカー（broker：マスクを元の値に置き換え、アプリに代わって送信先を呼び出す仲介役）を呼び出します。

## <a name="the-problem-in-one-minute"></a>1 分でわかる問題の概要

AI コーディングツールは、ファイルを読み、コマンドを実行することで動作します。キーはそのファイルの中にあり、そのコマンドの環境変数の中にもあります。そのため、キーはツールのコンテキストに入り込みます。そしてそこから、モデルのプロバイダー、ログ、コミットへと出ていくおそれがあります。また、ツールに次の行動を指示したテキストが何であれ、キーがその言いなりに渡されてしまうおそれもあります。

ツールに「`.env` を読まないで」と伝えておけば、少しは効果があります。しかし、ツールが `cat`、`grep`、`printenv` やテストスイートを実行するときには効果がありません。

claimtag は別の道を選びます。**読み取れる場所に、そもそもキーがないのです。**

守られるのは**認証情報であって、アクセスではありません**。アプリを実行できるツールは、あなたが承認した 1 つの送信先に対しては、これまでどおりアプリの呼び出しを行えます。その呼び出しは 1 件ずつログに残ります。ツールにできないのは、キーを読むこと、手元に残すこと、ほかの場所へ持ち出すことです。

## <a name="how-it-works"></a>仕組み

![キーの流れを 6 つの段階で示した図です。キーは .env ファイルから保管庫に入り、マスクが出てきます。プロジェクト、AI ツール、git、チャットに見えるのはマスクだけです。アプリはマスクを保管庫に送ります。保管庫は、誰が求めているのか、リクエストがどこへ向かうのかを確認し、キーを入れて、承認されたサービスを呼び出します。](../docs/media/workflow.png)
*キーは保管庫に入り、そこから、あなたが承認したサービスへ送られます。プロジェクト、AI ツール、git、チャットが受け取るのはマスクです。*

同じことを、もう少し詳しく説明します。

1. **保存する。** `claimtag add NAME` は、入力が画面に表示されないプロンプトで値を尋ね、保管庫に渡します。保管庫は、パスフレーズから導出した鍵で値を暗号化します（Argon2id、AES-256-GCM。[docs/CRYPTO.md](../docs/CRYPTO.md)）。ロックを解除した鍵は、スワップに書き出されないようにしたメモリに置きます。
2. **マスクする。** 保管庫は、シークレットのためにランダムなマスクを作ります。`claimtag mask-file .env` は、ファイルの中の元の値をそのマスクに置き換えます。マスクには、シークレットから導き出されたものは何も含まれていません。
3. **バインドする。** `claimtag bind` で、シークレットをどこに送ってよいかを決めます。指定するのは、1 つのホスト、パスの接頭辞、メソッド、そしてシークレットを載せるヘッダーです。それ以外はすべて拒否されます。このコマンドは、パスフレーズをもう一度尋ねます。バインドは、送信先に対するあなた自身の承認であり、プログラムが代わりに承認できるようではいけないからです。
4. **見せずに使う。** アプリは、マスクを入れたリクエストを保管庫の中のブローカーに送ります。ブローカーは、呼び出し元を確認し、バインドを確認し、マスクを元の値に置き換えて、HTTPS の呼び出しを自分で行います。アプリが元の値を持つことはありません。
5. **AI ツールを見張る。** フックは、ツールがこれから何をしようとしているかを調べます。`~/.ssh` や `~/.aws`、ほかのプログラム（git、npm、ブラウザなど多数）のログイン情報のファイル、自分で追加したパスを開こうとする呼び出しは拒否します。また、シークレットを含むプロンプトを止め、ファイルやコマンドが返す内容をマスクします。ただし、これはツールが許している場合に限ります。
6. **送る内容を見張る。** `claimtag run --gate` は、AI ツールとそのモデルのサービスとの間にゲートを置きます。ツールがそこへ送るテキストはすべて調べられ、その中のシークレットは途中で取り除かれます（[docs/GATE.md](../docs/GATE.md)）。
7. **見つける。** 保管庫にあるシークレットは、平文でも、一般的なエンコード（base64、16 進、URL エンコードなど）を通したものでも、確実に見つかります。保管庫が知らないシークレットは、見た目で判断します。手がかりにするのは、[117 種類のキー](../docs/FORMATS.md)の形と、シークレットを書くための場所にある値です（[docs/DETECTION.md](../docs/DETECTION.md)）。
8. **呼び出し元を確認する。** 保管庫へのリクエストはすべて、「この接続の相手側はどのユーザーか」という問いに対する OS 自身の答えと照合されます。呼び出し元が自分について述べることは、一切信用しません。
9. **記録する。** どのリクエストも、呼び出したプログラムと結果を添えて監査ログに記録されます。`claimtag log` で表示できます。ログに値が入ることはありません。

元の値を取り出せるコマンドは 2 つです。`claimtag reveal NAME` は元の値を表示し、Linux の `claimtag clipboard copy NAME` は 1 回の貼り付けに限って元の値を渡します。どちらも、パスフレーズをもう一度尋ねます。

![マシンの中にある claimtag の各部分を示した図です。サービス claimtagd の中に、ブローカー、保管庫、シークレットを探すマッチャー、監査ログ、ゲートがあります。保管庫のファイルの中では、元の値は暗号化されています。アプリはブローカーに、AI ツールはゲートに、127.0.0.1 を通してつながります。ブラウザ拡張機能は claimtag-host を通り、ターミナル、git、エディタ、AI ツールのフックは claimtag コマンドを通ります。どちらもローカルソケットで claimtagd につながります。マシンの外へ出る線は 2 本です。1 本はブローカーから出て、承認済みのサービスへ向かいます。このサービスは元の値を受け取ります。もう 1 本はゲートから出て、AI サービスへ向かいます。AI サービスはマスクを受け取ります。claimtag run --isolated を使うと、AI ツールは、外への出口が claimtagd だけのコンテナの中に入ります。](../docs/media/architecture.png)
*マシンの中にある claimtag の各部分と、外へ出る 2 つの経路です。ブローカーは、あなたが承認したサービスを、キーを付けて呼び出します。ゲートは、見つけたシークレットを取り除いたテキストを AI サービスに渡します。*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) では、各部分とシークレットの探し方を説明し、ブローカーを通る 1 件のリクエストと、フックを通る 1 件のツール呼び出しを順に追い、それぞれの部分がコードのどこにあるかを示しています。同じ内容の[スライド](../docs/presentation/claimtag.pdf)と、その [PowerPoint 版](../docs/presentation/claimtag.pptx)もあります。

## <a name="see-it-in-two-minutes"></a>2 分で試してみる

Go がインストールされていれば、次のコマンドでデモを実行できます。デモは、使い捨てのフォルダの中で、偽のシークレットを使って動きます。あなたのものには何も触れません。

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

大事なのは次の部分です。

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=FAKE-payment-key-of-the-demo-shop
    DB_PASSWORD=FAKE-demo-db-password-77e1

    $ claimtag import .env --yes
      PAYMENT_API_KEY is stored. Its mask is ctag_lfm5ppy2tsdde45g7wbbwpbe2j
      DB_PASSWORD is stored. Its mask is ctag_xy72fwbzk4qpqmqfncu75gebfd

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=ctag_lfm5ppy2tsdde45g7wbbwpbe2j
    DB_PASSWORD=ctag_xy72fwbzk4qpqmqfncu75gebfd

これで、AI ツールがこのファイルを読んでも、コミットに含めても、チャットに貼り付けても、そこにあるのはマスクだけです。

## <a name="what-it-looks-like"></a>実際の画面

**チャットのページで。** ブラウザ拡張機能は、ページがテキストを受け取る前に、その内容を調べます。

![2 つのウィンドウの画面録画です。.env ファイルの 2 行をコピーし、ページのメッセージ欄に貼り付けます。メッセージ欄には APP_NAME=shop が入り、決済用のキーがあった場所には ctag_ で始まるマスクが入ります。次に、メールのパスワードが書かれた行を貼り付けます。claimtag はまず確認を求めます。Insert masked をクリックすると、メッセージ欄には、パスワードの代わりに、claimtag が隠したという注記が入ります。](../docs/media/chat.gif)
*`.env` の内容をチャットのページに貼り付けているところです。決済用のキーは保管庫が知っているので、メッセージ欄にはそのマスクが入ります。メールのパスワードは保管庫が知らないので、claimtag はまず確認を求めます。*

**エディタで。** プラグインは、書いている最中にシークレットに印を付けます。

![VS Code で config.yml というファイルを開いた画面です。ctag_ で始まるマスクには印がありません。メールのパスワードには黄色い下線が付いています。決済用のキーには赤い下線が付き、メッセージが出ています。メッセージは、ここに元の値があること、このファイルを読む人は誰でもそれを手に入れること、代わりにマスクを置けることを伝えています。ステータスバーには、見つかった数が 2 件と出ています。](../docs/media/shot-editor.png)
*赤は、保管庫にある元の値です。黄色は、シークレットのように見えるものの、保管庫が知らない値です。メッセージに出るのはシークレットの名前で、値が出ることはありません。*

| 拡張機能のポップアップ | 設定のチェック |
| --- | --- |
| ![あるページで開いた、claimtag のブラウザ拡張機能のポップアップです。保管庫のロックが解除されていることと、このサイトが保護されていることが表示されています。Protect this site のスイッチはオンです。Last found の下には、PAYMENT_API_KEY とそのマスク、そして隠された値が 1 つ並んでいます。](../docs/media/shot-popup.png) | ![claimtag doctor の出力です。保管庫のサービス、ファイルとフォルダ、claimtag コマンド、AI ツール、このプロジェクト、ブラウザ、このマシンを順に調べています。最後の行には、失敗と警告の数が出ています。](../docs/media/shot-doctor.png) |
| 保管庫の状態、このサイトのスイッチ、最後に見つかったものが表示されます。 | `claimtag doctor` は、何が設定されているかを調べ、足りないものとその追加方法を示します。 |

どれも本物のプログラムを、ネットワークのないコンテナの中で、架空のシークレットを使って録画したものです。Claude Code のモデルだけは代役が務めており、チャットのページはテスト用のページです。待ち時間はカットしました。ウィンドウの枠、ポインター、キー操作の表示、シークレットとマスクを囲む細い線は、後から加えたものです。

## <a name="install"></a>インストール

まだどのレジストリにもストアにも公開していないので、以下のインストール方法はどれも、このリポジトリからビルドします。必要なのは [Go](https://go.dev/dl/) と git です。Go は 1.27.5 以降が必要ですが、1.21 以降であれば、古いバージョンでも 1.27.5 を自動で取得します。どの方法も管理者権限を求めません。[リリースページ](https://github.com/parv06/claimtag/releases)にファイルがあるときは、代わりにそれを使うこともできます（[どれを選び、どう確認するか](../docs/INSTALL.md#from-a-release)）。

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin にビルドする
    claimtag service install         # サインイン時に保管庫を起動する（systemd）。先に確認を求める

Ubuntu と Debian では、代わりに `.deb` を使うこともできます。保管庫を専用のシステムユーザーで動かす、より強固な構成で、`sudo` が必要です。[docs/INSTALL.md](../docs/INSTALL.md) を参照してください。

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # ~/.local/bin にビルドする
    export PATH="$HOME/.local/bin:$PATH"      # この行を ~/.zshrc に書く
    claimtag service install         # サインイン時に保管庫を起動する（launchd）。先に確認を求める

### <a name="windows"></a>Windows

Windows 11 または最近の Windows 10 で、PowerShell を使って実行します。

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

新しいターミナルを開き、次を実行します。

    claimtag service install         # サインイン時に保管庫を起動する。先に確認を求める

**macOS と Windows への対応は実験的なものです。** テストは GitHub にある Mac と Windows のマシンで実行しており、直近の実行結果は [docs/PLATFORMS.md](../docs/PLATFORMS.md) に書いてあります。これらのシステムで claimtag を日常的に使った人は、まだいません。一部の保護は、これらのシステムでは弱くなります。どの保護が弱いかは、[比較](#linux-macos-and-windows-compared)に書いてあります。

### <a name="remove-it"></a>アンインストール

最初にフックを外してください。フックが呼び出すプログラムがなくなると、ほとんどの AI ツールはすべてのプロンプトを止めてしまいます。

    claimtag agents remove all --user    # AI ツールに入れたフック
    claimtag precommit uninstall         # claimtag のフックがあるリポジトリごとに実行する
    claimtag service uninstall           # サインイン時の起動

ファイルの中のマスクは、マスクのまま残ります。上の最後の行は、Linux と macOS では保管庫を停止させます。その行を実行する前に、まだ必要なものを `claimtag reveal NAME` で取り出しておいてください。その後で、プログラムを削除します。何がどこにあるか、`.deb` をどう削除するかは、[docs/INSTALL.md](../docs/INSTALL.md) に書いてあります。

## <a name="first-steps"></a>使い始める

手順はどのシステムでも同じです。

    claimtag init                    # 保管庫を作り、パスフレーズを決める
    claimtag import .env             # ファイルのシークレットを保存し、代わりにマスクを入れる

シークレットを 1 つずつ登録することもできます。

    claimtag add STRIPE_KEY          # 値は画面に表示せずに尋ねる。引数で渡すことはない
    claimtag mask-file .env          # これでファイルにはマスクが入る

元の値をどこに送ってよいかを決め、ブローカーを通してアプリを動かします。`bind` はパスフレーズを尋ねます。このコマンドは、自分で開いたターミナルで入力する必要があります。AI ツールが実行したコマンドからの要求は、保管庫が拒否します。

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # アプリは CLAIMTAG_URL_STRIPE からブローカーのアドレスを得る

アプリでは、`https://api.stripe.com` の代わりに `CLAIMTAG_URL_STRIPE` を呼び出し、`.env` のキーはこれまでと同じように送ります。アプリが送るキーは、マスクに変わっています。

PostgreSQL のパスワードも同じように扱えます。

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # アプリは CLAIMTAG_PGHOST と CLAIMTAG_PGPORT からブローカーの場所を得る

アプリは `db.example.com` の代わりにそのアドレスに接続し、パスワードとしてマスクを使います。本物のサーバーには、証明書を検証した TLS 接続で保管庫がログインします。両方のブローカーについて、行われる確認と限界を [docs/BROKER.md](../docs/BROKER.md) に書いてあります。

サインアウトや再起動の後は、保管庫はロックされています。`claimtag unlock` で開きます。

## <a name="connect-your-tools"></a>ツールと連携する

**AI コーディングツール。** claimtag は、各ツールのフックを代わりに書き込みます。その前に変更内容をすべて表示し、確認を求めます。

    claimtag agents                      # 対応しているツールと、そのうちこのマシンにあるもの
    claimtag agents install all --user   # それぞれのフックを、自分のユーザー設定に入れる
    claimtag doctor                      # すべて整っているかどうかを表示する

Codex は、Codex の中で `/hooks` を使ってフックを承認するまで、フックを実行しません。対応しているのは、Claude Code、Codex、Gemini CLI、Antigravity、Qwen Code、GitHub Copilot、Grok Build（旧 Cursor）、Windsurf と Devin、Kiro、Droid、Trae、Crush、Auggie、goose、OpenCode、Kilo Code、Amp、コマンドライン版の Cline です。このうち 6 つは、モデルを代役に置き換えて、claimtag と一緒に実際に動かしました。Claude Code、Codex、Gemini CLI、OpenCode、Kilo Code、Cline です。残りのツールに入れるものは、各ツールの公式ドキュメントに従って書いたもので、**本物のプログラムでは動かしていません**。フックに許されることは、ツールによって大きく異なります。一覧表は [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) にあります。

![ターミナルで動く Claude Code に、プロジェクトのデプロイを頼んだ画面です。cat .env というコマンドは、ctag_ で始まる 2 つのマスクを受け取ります。cat ~/.aws/credentials というコマンドは止められ、claimtag のメッセージが出ています。保護リストに ~/.aws が入っていること、本当にこのファイルが必要ならユーザーに尋ねることを伝えるメッセージです。](../docs/media/shot-agent.png)
*Claude Code は `.env` を読み、マスクを受け取ります。`~/.aws` を開くコマンドは拒否され、その理由がツールに伝えられます。*

**送る内容を調べるゲート。** ツールは、どのフックにも知らされないリクエストも送ります。たとえば、作業の合間に挟む別の質問です。ゲートは、ツールがモデルのサービスに送るリクエストをすべて調べ、そのテキストからシークレットを取り除きます。

    claimtag run --gate -- claude        # codex と gemini でも同じ

フックと一緒に使ってください。ほかのツールや自分のプログラムのための設定は、[docs/GATE.md](../docs/GATE.md) にあります。

**ネットワークのないコンテナ（Linux、Docker が必要）。** これが最も強固な構成です。ツールに見えるのは 1 つのプロジェクトだけで、それ以外のあなたのものは何も見えません。外への出口は、ゲートを通る経路と、バインドしたホストへの経路だけです。

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

準備するもの、コンテナの中でツールに渡されるもの、ほかのシステムで仮想マシンを使って同じことをする方法は、[docs/ISOLATION.md](../docs/ISOLATION.md) に書いてあります。

**ブラウザ。** `extension/` にある拡張機能をビルドし（`npm install && npm run build`。Node.js と Go が必要です）、Chrome、Edge、Firefox のいずれかに読み込みます。次に、拡張機能が保管庫に接続できるようにします。

    claimtag browser install --extension-id ID        # Chrome、Edge、Brave
    claimtag browser install --browser firefox

拡張機能は、リストにある AI サービスのチャットサイトで動作します。ほかのサイトでは、1 回クリックすれば動作します（「Protect this site」）。設定をオンにすれば、すべてのサイトで動作します。保管庫が知っているものは、貼り付け、入力、ドロップ、添付をするときに、そのマスクに置き換えられます。シークレットのように見えるだけのものについては、どうするかを尋ねます。そのために保管庫は必要ありません。中にシークレットが入っているアーカイブや Office 文書についても尋ねます。その中では何もマスクできないからです。

**git とほかのバージョン管理。** `claimtag precommit install` は、今いるリポジトリに 3 つのフックを追加します。1 つはコミットするファイル、1 つはコミットメッセージ、1 つはプッシュで送られるすべてのものを調べます。フックは、保管庫が知っているシークレット、よく知られたキーの形、シークレットを書くための場所にある値を見つけると、そこで止めます。ステージしたファイルは、すべて保管庫と照合されます。画像やデータベースのファイルも、どんな大きさのファイルも、`.claimtagignore` で除外したファイルも対象です。`claimtag scan --commits` は、すでにある履歴を調べます。Mercurial、Subversion、自前のサーバー、[pre-commit](https://pre-commit.com) フレームワークについては、[docs/VCS.md](../docs/VCS.md) に書いてあります。

**クリップボード（Linux）。** `claimtag clipboard install` を実行すると、デスクトップにサインインするたびにガードが起動します。保管庫が知っているシークレットを含むテキストをコピーすると、クリップボードには、シークレットがマスクに置き換わった同じテキストが入ります。元の値が本当に必要なときは、`claimtag clipboard copy NAME` を使います。1 回貼り付けると、クリップボードから消えます。動作するのは、X11 と、Wayland 上の GNOME です。できないことは [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) に書いてあります。

**マスクできないキーファイル（Linux、任意）。** `~/.aws/credentials` と SSH の秘密鍵には、本物の値が入っている必要があります。`.deb` は `claimtag-guard` をインストールします。root で動く小さなサービスで、オンにするまではオフのままです。カーネルは、こうしたファイルが開かれる前にこのサービスに問い合わせます。サービスは、AI ツールが起動したプログラムを、コマンドの見た目に関係なく拒否します。

    sudo claimtag-guard check                      # 設定が何を対象にしているかを表示する。何も変更しない
    sudo systemctl enable --now claimtag-guard

これをオンにすると、AI ツールが、保存済みのログイン情報を使って `aws`、`gcloud`、`gh` を実行することもできなくなります。オンにするかどうかを自分で決めるようになっているのは、そのためです。何を止め、何がすり抜けるかは、[docs/GUARD.md](../docs/GUARD.md) に一覧があります。

**エディタ。** VS Code と JetBrains IDE のプラグインは `editors/` にあります。`claimtag lsp` は、Neovim、Vim、Helix、Emacs、Sublime Text、Kate などのための言語サーバーです（[docs/EDITORS.md](../docs/EDITORS.md)）。どちらも、書いている最中に、元の値と、シークレットのように見えるものに印を付けます。1 回のクリックで、マスクを入れたり、新しいシークレットを保管庫に入れたりできます。マスクが何を表しているかも示します。2 つのプラグインは、保存のたびにマスクを入れることもできます。

## <a name="everyday-commands"></a>普段使うコマンド

| コマンド | 説明 |
| --- | --- |
| `claimtag status` | 保管庫が動いているか、ロックが解除されているかを表示します |
| `claimtag add NAME` / `remove NAME` / `list` | シークレットを管理します。`list` が表示するのは名前とマスクで、値は決して表示しません |
| `claimtag import .env` | `.env` ファイルのシークレットをすべて保存し、ファイルにマスクを入れます。`--prefix shop_` を付けると、2 つのプロジェクトで名前がぶつかりません |
| `claimtag mask-file FILE…` | ファイルの中の既知の元の値をマスクに置き換えます |
| `claimtag scan [FILE…]` | 元の値と、シークレットのように見えるものを報告します。何も変更しません |
| `claimtag scan --project` | 同じことを、プロジェクトのすべてのファイルに対して行います。アーカイブと Office 文書の中も調べます。`--staged` は `git commit` が記録する内容を、`--commits` は git リポジトリの履歴を、`--ai-tools` は AI ツールが持つ設定ファイルを調べます。`--json` と `--sarif` は、ほかのプログラム向けの出力形式です |
| `claimtag precommit install` / `uninstall` | git または Mercurial のフックで、シークレットを含むコミットを止めます。git ではプッシュも止めます |
| `claimtag agents install all --user` / `remove all --user` | このマシンの AI ツールに claimtag のフックを入れるか、外します |
| `claimtag doctor` | サービス、保管庫、すべての AI ツールのフック、プロジェクトを調べ、問題があれば直し方を示します |
| `claimtag filter` | 標準入力を、元の値をマスクしながら標準出力にコピーします |
| `claimtag bind NAME …` | ブローカーがシークレットをどこに送ってよいかを決めます |
| `claimtag run -- COMMAND` | ブローカーのアドレスを環境変数に入れて、コマンドを起動します。`--gate` を付けると、モデルに送る内容からシークレットを取り除くようにして AI ツールを起動します。`--isolated` を付けると、ネットワークのないコンテナの中で起動します |
| `claimtag protect PATH…` / `unprotect PATH…` | どの AI ツールも開いてはならないパスを追加するか、リストから外します。`claimtag protect` だけを実行すると、リストを表示します |
| `claimtag lock` / `unlock` | 保管庫を閉じるか、開きます |
| `claimtag passphrase` | パスフレーズを変更します。保管庫の鍵は新しくなり、すべてのシークレットが暗号化し直されます |
| `claimtag tpm status` / `bind` / `unbind` | Linux：保管庫をこのマシンのセキュリティチップにバインドし、保管庫ファイルのコピーがほかの場所では開かないようにします。チップがなくなったときは、`claimtag recover` が回復キーで保管庫を開きます |
| `claimtag log` | 誰が何を求めたかを表示します |
| `claimtag reveal NAME` | パスフレーズをもう一度入力した後で、元の値を表示します |
| `claimtag clipboard watch` | Linux：コピーしたシークレットをマスクに置き換えます。`clipboard install` は、これをサインイン時に起動します。`clipboard copy NAME` は、1 回だけ貼り付けられるように元の値をクリップボードに入れます |
| `claimtag service install` / `uninstall` / `status` | サインイン時に保管庫を起動するための設定です |
| `claimtag lsp` | エディタが起動する言語サーバーです |
| `claimtag completion bash` / `zsh` | シェルでコマンドとオプションを補完するスクリプトを出力します |
| `claimtag-guard check` / `status` / `log` | Linux、root で実行：ファイルオープンガードの設定、状態、開くのを拒否したファイルの記録を表示します |

`claimtag` を引数なしで実行すると、すべてのコマンドを一覧表示します。

![claimtag log -n 5 の出力です。時刻、操作、結果、プログラム、シークレット、プログラムが受け取ったものが表になっています。4 行では、claimtag が Claude Code のためにテキストをマスクしました。1 行では、~/.aws を名指ししたコマンドが拒否され、受け取ったものは何もありませんでした。](../docs/media/shot-log.png)
*`claimtag log` は、どのプログラムが何を求め、何を受け取ったかを示します。*

## <a name="what-is-in-the-box"></a>含まれているもの

| 部分 | 役割 | 場所 |
| --- | --- | --- |
| `claimtagd` | 保管庫のサービス、HTTP API 用と PostgreSQL 用のブローカー、AI サービスへのゲートです | `cmd/claimtagd` |
| `claimtag` | コマンドラインツールです | `cmd/claimtag` |
| AI ツールのフック | 保護対象のパスを開く呼び出しを拒否し、シークレットを含むプロンプトを止め、ツールの出力をマスクします | `claimtag agents`、`plugins/` |
| 隔離実行 | Linux、Docker が必要：AI ツールをコンテナの中で動かします。外への出口は、ゲートとブローカーだけです | `claimtag run --isolated` |
| MCP サーバー | AI ツールがマスクの一覧を見て、ブローカーの呼び出し方を知るためのものです。読み取り専用です | `claimtag mcp` |
| ブラウザ拡張機能 | Web ページで貼り付け、入力、ドロップ、添付をするときに、シークレットをマスクします | `extension/` |
| エディタのプラグイン、言語サーバー | 元の値と、シークレットのように見えるものに印を付け、マスクを入れ、マスクが何を表しているかを示します | `editors/`、`claimtag lsp` |
| バージョン管理のフック | コミットのファイル、コミットメッセージ、すべてのプッシュを調べます | `claimtag precommit` |
| 除外ファイル | マスクできないキーファイルのために、`.aiignore` や `.cursorignore` などを書き込みます | `claimtag ignore sync` |
| クリップボードガード | Linux：コピーしたシークレットをマスクに置き換えます | `claimtag clipboard` |
| ファイルオープンガード | Linux：root で動くサービスで、使うかどうかは任意です。AI ツールが起動したプログラムがキーファイルを開こうとすると、拒否します | `cmd/claimtag-guard` |
| テストベンチ | 既知の漏えい経路をこのツールに対して実行し、どの経路で漏れるかを報告します | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux、macOS、Windows の比較

設計はどこでも同じです。違うのは、OS への問い合わせ方と、OS がどこまで約束できるかです。

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| このシステムで開発し、手作業でも動かしている | **はい** | いいえ | いいえ |
| 自動テストをこのシステムで実行している | はい | はい（GitHub のマシンで） | 単体テスト（GitHub のマシンで） |
| 呼び出し元のユーザーをシステムが確認する | はい | はい | はい |
| 保管庫のメモリが、あなたのほかのプログラムに対して閉じられている | はい | デバッガーは拒否される | **いいえ** |
| 保管庫を別のシステムユーザーで動かせる | はい（`.deb`） | いいえ | いいえ |
| 鍵がスワップに出ないようにしている | はい | はい | はい |
| サインイン時の起動に使うもの | systemd | launchd | アカウントの Run キー |
| 大文字と小文字の表記が違う保護対象のパス（`~/.SSH`）も検出する | 必要なし | はい | はい |
| スクリプトからパスフレーズを渡せる（`--passphrase-fd`） | はい | はい | いいえ |
| AI ツール用のゲート（`claimtag run --gate`） | あり | あり（本物のツールでは試していません） | あり（本物のツールでは試していません） |
| ネットワークのない AI ツール | コンテナの中（`claimtag run --isolated`、Docker が必要） | 自分で用意する仮想マシンの中（試していません） | 自分で用意する仮想マシンの中（試していません） |
| クリップボードガード | X11 と、Wayland 上の GNOME | なし | なし |
| キーファイルのためのファイルオープンガード | あり（`.deb`、オンにするまではオフ） | なし | なし |
| セキュリティチップ（TPM 2.0）にバインドした保管庫 | あり（オンにした場合） | なし | なし |
| エディタのプラグイン | VS Code と IntelliJ IDEA で実行済み | 動く見込みですが、実行していません | 動く見込みですが、実行していません |

Windows では、保管庫のロックが解除されている間、あなたと同じユーザーとして動くプログラムが保管庫のメモリを読めます。使っていないときは、保管庫をロックしてください。各行の裏にあるシステムコールとファイルの場所を含む完全な表は、[docs/PLATFORMS.md](../docs/PLATFORMS.md) にあります。

## <a name="what-this-does-not-stop"></a>claimtag で防げないこと

この設計では、どのバージョンでも 3 つの穴が残ります。[docs/CHANNELS.md](../docs/CHANNELS.md) は、マシンから外へ出る経路をすべて取り上げ、何がふさがれていて、何がふさがれていないかを示しています。完全な一覧は [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) にあります。

1. **キーを見ずに使うツール。** あなたのプログラムが、有効なマスクを、バインド済みの送信先に送れば、それがどのプログラムであっても、ブローカーは元の値を入れます。そのため、アプリや `curl` を実行できる AI ツールは、その 1 つの送信先でキーを使えます。キーを知ることも、ほかの場所へ送ることもできません。使用は 1 回ごとにログに残ります。影響が最も広いのは、データベースのパスワードです。マスクを持つツールは、バインドされたデータベースユーザーが実行できる SQL 文なら、何でも実行できます。

2. **元の値がある場所で、姿を変えられたシークレット。** マッチャー（シークレットを探す部分）は、既知のシークレットを、平文でも、一般的なエンコードを 3 重まで通したものでも見つけます。しかし、元の値を持つプログラムは、それを逆順にしたり、分割したり、暗号化したりできます。そうなると、どんなマッチャーにも分かりません。この設計が、そもそも元の値をファイルに置かないようにしているのは、このためです。

3. **管理者権限を持つマルウェア。** root または管理者の権限を持つプログラムは、保管庫のロックが解除されている間にそのメモリを読み、プログラムを置き換え、パスフレーズを記録できます。同じマシンの上に、それを防げるものはありません。

次のものも防げません。

- **保管庫が知らず、見た目にも特徴がないシークレット**。たとえば、文の途中にある、普通の単語でできたパスワードです。保管庫の外にあるものはすべて、見た目だけで判断されます。
- **コマンドが実行中に組み立てるパス。** フックは、コマンドが実行される前に、シェルと同じようにコマンドを読みます。スクリプトが何を開くかは、フックには見えません。Linux では、ファイルオープンガードをオンにしてあれば、ガードに指定したキーファイルについてはこの穴がふさがります。ただし、ツールが `cron`、`systemd-run`、コンテナに渡したジョブは、ガードをすり抜けます。
- **ツールがフックに許していないこと。** Grok Build、Windsurf、Kiro、Droid、Trae、Auggie、goose は、コマンドの出力をフックが書き換えることを許していません。これらのツールでは、シークレットを含むファイルは開かれませんが、コマンドが別の形で出力したシークレットはモデルに届きます。Crush、Auggie、goose では、どのフックもプロンプトを止められません。
- **どのフックにも知らされないもの**。ツールが本筋とは別に送る一部のリクエスト、Codex で実行中のコマンドが終了する前に出力する内容（`claimtag agents install codex --system` でふさがります）、エディタが自動でプロンプトに加える内容です。ツールごとの一覧は [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) にあります。[ゲート](../docs/GATE.md)には、送られるものがすべて見えます。モデルのサービスのアドレスを設定できないツールには、ゲートがありません。
- **フックをオフにするプロジェクト。** 一部のツールは、そのための設定を、クローンしたばかりのプロジェクトから受け取ります。`claimtag doctor` はそれを表示します。`claimtag run --gate`、コンテナ、マシン全体のフック（`--system`、Claude Code と Codex 用）には、プロジェクトの手は届きません。
- **画像と PDF。** claimtag には、これらを読み取る部分がありません。アーカイブと Office 文書は中まで調べますが、7z、rar、パスワード付きのファイルは調べません。
- **デスクトップアプリと、拡張機能が権限を持たないサイト。**
- **あなたと同じユーザーとして動くプログラム**。保管庫もあなたのユーザーで動いている場合、つまり、Linux の開発用の構成と、macOS と Windows のすべての構成が当てはまります。このようなプログラムは、保管庫を停止したり、保管庫のプログラムを置き換えたりできます。Linux の `.deb` は、別のシステムユーザーを使ってこの範囲を狭めます。その代わり、そのように動く保管庫からは、あなたのプログラムが見えにくくなります。この保管庫は、プログラムを名前では識別できてもファイルでは識別できず、どのプログラムがローカルポートを使っているかも判別できません（[docs/INSTALL.md](../docs/INSTALL.md) の「What the service may do」）。
- **すでに漏れたシークレット。** claimtag をインストールする前に、キーが git の履歴や古いチャットに入っていた場合は、プロバイダー側でキーを変更してください。`claimtag scan --commits` は、リポジトリの履歴からそのようなキーを探します。

## <a name="how-the-claims-are-checked"></a>主張をどう確かめているか

- このリポジトリで `go test -race ./...` と `go test -race -tags e2e ./e2e/` を実行します。エンドツーエンドテストは、本物のプログラムを動かし、すべてのファイルとすべての出力行に元の値がないかを調べます。
- [`leak-bench/`](../leak-bench/) にあるテストベンチは、漏えい経路をこのツールに対して実行し、どの経路で漏れるかを報告します。今でも漏れる経路も報告します。`cd leak-bench && python3 run.py --tool claimtag` で実行できます。
- `packaging/test-agents.sh` は、本物の Claude Code、Codex、Gemini CLI、OpenCode、Kilo Code、Cline を、ネットワークのないコンテナの中で起動します。モデルの代役が、このプロジェクトで知られているあらゆる方法でツールにシークレットを求め、ツールが送るリクエストを 1 件ずつ調べます。どのシナリオも、最初に claimtag なしで実行し、その場合にはシークレットが外に出ることを示します。
- `packaging/test-isolation.sh` は、隔離実行の内側からの窃取を再現します。`packaging/test-shells.sh` は、ランダムなコマンドラインを作り、フックが許可したものを本物のシェルで実行し、保護対象のファイルが開かれるかどうかを監視します。
- ブラウザ拡張機能には、本物の保管庫に対する Playwright のテストがあります。エディタのプラグインは VS Code と IntelliJ IDEA の中で、バージョン管理のフックは本物の git、Git LFS、Mercurial、Subversion で動かします。
- `packaging/test-deb.sh` と `packaging/test-units.sh` は、コンテナの中で `.deb` をインストールし、使い、削除します。2 つ目は、それを本物の systemd の下で行います。そこでは保管庫が専用のユーザーで動き、所有者、別のユーザー、AI ツールの代役が、保管庫にいろいろなものを求めます。
- 週に 1 回、マッチャーとマスクのコードに対するテストそのものをテストします。あるツールがコードに小さな変更を加え、テストがそのうちいくつに気づくかを数えます（直近の数は [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) にあります）。毎晩、マッチャーと、PostgreSQL ブローカーの SQL を読む部分に、変わった入力を数分間与えます。

上記はすべて Linux で実行します。macOS では単体テストとエンドツーエンドテストを、Windows では単体テストを、GitHub のマシンで実行します。直近の実行結果と、そこでまだ失敗しているものは、[docs/PLATFORMS.md](../docs/PLATFORMS.md) に記録しています。まだ確認していないのは、外部によるレビュー、長期間の日常的な使用（どのシステムでも）、上の 6 つ以外の AI ツール、AI サービスの本物のアカウント、本物のチャットサイト、Firefox と Edge、上の 2 つ以外のエディタです。

## <a name="questions"></a>よくある質問

**ほかのツールとはどう違うのですか？** 同じ問題に取り組んでいる優れたツールがいくつかあり、部分的には claimtag より強力なものもあります。[docs/COMPARISON.md](../docs/COMPARISON.md) に、その名前と、どこが強力かを書いてあります。

**「AI ツールがシェルコマンドを実行できるなら、どのみちシークレットは取られてしまう」**
AI ツールは、シェルコマンドの手が届くものなら何でも読めます。ですから、シークレットがどこにあるかで決まります。シークレットを保管庫に入れ、ファイルにマスクを置いた後は、元の値は、プロジェクトのどのファイルにも、環境変数にも、コマンドラインにも、ログにもありません。元の値があるのは、保管庫ファイルの中（暗号化されています）と、保管庫のサービスのメモリの中です。このメモリは、Linux ではあなたのほかのプログラムに対して閉じられています（この保護が弱くなる環境は [docs/PLATFORMS.md](../docs/PLATFORMS.md) に書いてあります）。`claimtag reveal` はパスフレーズを尋ねますが、ツールはパスフレーズを持っていません。それでもシェルコマンドの手が届くのは、保管庫に一度も知らせていないシークレットと、`~/.aws/credentials` のようにマスクを入れられないキーファイルです。このようなファイルを名指しするコマンドは、フックが拒否します。実行中にパスを組み立てるコマンドに対しては、Linux には、必要に応じて使えるファイルオープンガードがあります。

**「本物のキーでできることは、結局すべてツールにもできる」**
バインドした送信先では、そのとおりです。claimtag が守るのは認証情報であって、アクセスではありません。アプリや `curl` を実行できるツールは、保管庫のロックが解除されている間、バインドが許す 1 つのホスト、パスの接頭辞、メソッドの範囲でリクエストを送れます。そのリクエストは、すべてログに残ります。できないのは、キーを持ち出すことです。別のホストに送ることも、コミットやチャットに書き込むことも、後で別の場所から使うこともできません。セッションがおかしなことになっても、残るのは読むためのログで、行方を捜さなければならないキーはありません。キーそのものでできることを制限するには、プロバイダー側でキーの権限を減らし、アプリに必要な最も狭いパスをバインドしてください。プロバイダーが新しいキーを発行するパスをバインドすると、claimtag が一度も見たことのないキーをツールに渡すことになります。

**シークレットは、すでに 1Password、Doppler、Infisical、SOPS、pass に入っています。**
そこに置いたままにしてください。どのツールも、パイプを通して `claimtag add` や `claimtag import -` に値を渡せます。そうすれば、値が途中でファイルや変数に入ることはありません。そのためのコマンドは [docs/RECIPES.md](../docs/RECIPES.md) にあります。

**他人の書いたコードはどのくらい入っていますか？**
プログラムは、Go の標準ライブラリと、Go プロジェクト自身が保守している 3 つのモジュール（`golang.org/x/crypto`、`golang.org/x/sys`、`golang.org/x/term`）からビルドされます。ほかのコードは組み込まれていません。ブラウザ拡張機能、VS Code プラグイン、npm パッケージには、一緒にインストールされる依存関係はありません。ビルドツールは、バージョンを固定した開発用の依存関係です。JetBrains プラグインは、IDE が提供するものを使います。

**claimtag は、シークレットや何らかのデータをどこかに送りますか？**
いいえ。テレメトリーもアカウントもありません。保管庫が行うネットワーク呼び出しは、あなたのプログラムが求めたものだけです。呼び出す先は、シークレットをバインドしたホストと、AI ツールをゲート付きで起動した場合は、そのモデルのサービスです。

**パスフレーズを忘れたらどうなりますか？**
保管庫の中のシークレットは失われます。復旧の方法はなく、ほかのコピーもありません。元の値は、プロバイダーのダッシュボードやパスワードマネージャーにも残しておいてください。（チップにバインドした保管庫の回復キーは、チップの代わりになるもので、パスフレーズの代わりには決してなりません。）

**誰かが保管庫ファイルをコピーしたらどうなりますか？**
開くにはあなたのパスフレーズが必要で、Argon2id によって、推測には 1 回ごとに時間がかかります。Linux では、さらに一歩進んだ対策ができます。`claimtag tpm bind` は、保管庫をマシンのセキュリティチップにバインドします。そうすると、どんなパスフレーズを試しても、コピーはほかのマシンでは開きません。[docs/INSTALL.md](../docs/INSTALL.md) の「Binding the vault to the security chip」を参照してください。

**アプリを変更する必要がありますか？**
変えるのは 1 つ、呼び出すアドレスです。アプリは、これまでどおり `.env` からキーを読みます。そのキーは今ではマスクです。ブローカーのアドレスは、`claimtag run` が設定する環境変数から得られます。

**アプリの接続先は、HTTP API ではなくデータベースです。**
PostgreSQL には専用のブローカーがあります。[使い始める](#first-steps)を参照してください。ほかのデータベースにはまだ対応していません。ブローカーを通せないシークレットも、ファイルやプロンプトに入れないようにすることはできます。ただし、その場合はアプリに元の値が必要です。そして、元の値がある場所では、どこであっても漏れる可能性があります。

**AI ツールが保管庫にシークレットを直接求めることはできますか？**
求めることはできます。元の値を返すのは `reveal` だけで、`reveal` にはあなたのパスフレーズが必要です。ツールはパスフレーズを持っていません。リクエストはすべてログに残ります。AI ツールには、パスフレーズを絶対に入力しないでください。

**マスクをコミットしても安全ですか？**
はい。マスクはランダムで、あなたの保管庫がなければ何も開けません。

## <a name="documents"></a>ドキュメント

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>コントリビュート

Issue と Pull Request を歓迎します。今は、macOS と Windows のマシンからの報告が特に役に立ちます。先に [CONTRIBUTING.md](../CONTRIBUTING.md) と[行動規範](../CODE_OF_CONDUCT.md)を読んでください。変更点は [CHANGELOG.md](../CHANGELOG.md) にまとめてあります。

## <a name="security"></a>セキュリティ

脆弱性は、非公開で報告してください。[SECURITY.md](../SECURITY.md) を参照してください。

## <a name="license"></a>ライセンス

MIT です。[LICENSE](../LICENSE) を参照してください。プログラムのビルドに使っている Go モジュールのライセンスは、[NOTICE](../NOTICE) にあります。
