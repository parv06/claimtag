# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / **Deutsch** / [Română](README.ro.md) / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Dies ist eine Übersetzung des englischen README. Wo die beiden voneinander abweichen, gilt der englische Text. Die Übersetzung wurde maschinell erstellt und noch von niemandem gelesen, dessen Muttersprache Deutsch ist: Korrekturen sind willkommen.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag hält Ihre echten API-Schlüssel und Passwörter von KI-Werkzeugen fern.**

In Ihren Projektdateien stehen zufällige **Masken** wie `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Die echten Werte, die **Originale**, liegen in einem lokalen **Tresor** auf Ihrem eigenen Rechner. Ein Original verlässt den Tresor nur für ein Ziel, das Sie freigegeben haben, oder wenn Sie es selbst mit Ihrer Passphrase anfordern.

Wenn also ein KI-Programmierwerkzeug Ihre `.env` liest, `printenv` ausführt, Ihre Konfiguration in seinen Kontext einfügt oder sie in git committet, bekommt es Masken. Eine Maske öffnet nichts.

![Bildschirmaufnahme eines Terminals. In einer Datei .env stehen zwei erfundene Geheimnisse. Nach claimtag import .env stehen in derselben Datei zwei Masken, die mit ctag_ beginnen. Dann soll Claude Code das Projekt deployen. Es liest .env und bekommt die beiden Masken. Es versucht, ~/.aws/credentials zu öffnen, und claimtag lehnt ab.](../docs/media/demo.gif)
*Aus zwei Geheimnissen werden Masken. Claude Code liest die Datei und bekommt die Masken. Will es eine geschützte Datei öffnen, lehnt claimtag ab. ([Dasselbe als Video](../docs/media/demo.mp4))*

Auch nach Geheimnissen, die noch nicht im Tresor sind, wird gesucht: von Hooks in achtzehn KI-Programmierwerkzeugen (ein Hook ist eine Stelle, an der ein Werkzeug vor oder nach einem Schritt ein anderes Programm aufruft), von einer Schleuse vor den Diensten der KI-Modelle, von einer Browser-Erweiterung auf Chat-Seiten, vor jedem Commit und Push und in Ihrem Editor.

> **Status: frühes Stadium.** Version 0.1, ein einzelner Entwickler, noch keine Sicherheitsprüfung von außen. Linux ist das getestete System; die Unterstützung für macOS und Windows ist experimentell. Kein Werkzeug kann versprechen, dass nichts nach außen gelangt, und dieses verspricht es auch nicht: Lesen Sie [Was claimtag nicht aufhält](#what-this-does-not-stop), bevor Sie sich darauf verlassen.

## <a name="contents"></a>Inhalt

- [Für wen es gedacht ist](#who-it-is-for)
- [Das Problem in einer Minute](#the-problem-in-one-minute)
- [Wie es funktioniert](#how-it-works)
- [In zwei Minuten ansehen](#see-it-in-two-minutes)
- [So sieht es aus](#what-it-looks-like)
- [Installation](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Entfernen](#remove-it)
- [Erste Schritte](#first-steps)
- [Ihre Werkzeuge anschließen](#connect-your-tools)
- [Befehle für den Alltag](#everyday-commands)
- [Was alles dabei ist](#what-is-in-the-box)
- [Linux, macOS und Windows im Vergleich](#linux-macos-and-windows-compared)
- [Was claimtag nicht aufhält](#what-this-does-not-stop)
- [Wie die Behauptungen geprüft werden](#how-the-claims-are-checked)
- [Fragen](#questions)

## <a name="who-it-is-for"></a>Für wen es gedacht ist

| Wenn Sie … | hilft claimtag, indem es … |
| --- | --- |
| **mit KI entwickeln und beim Thema Sicherheit noch neu sind** („Vibe Coding“ mit Claude Code, Codex, Copilot oder einem ähnlichen Werkzeug) | Ihre Schlüssel aus der Reichweite der KI heraushält, ohne dass Sie lernen müssen, wie Geheimnisse nach außen gelangen. Sie führen einmal ein paar Befehle aus; danach stehen in Ihrer `.env` Masken, und Ihre Anwendung funktioniert weiter. |
| **Software entwickeln und dabei Logs und Konfiguration in Chat-Seiten einfügen** | ein Geheimnis im Browser maskiert, während Sie es einfügen, tippen, hineinziehen oder anhängen, und bei dem nachfragt, was nur wie eines aussieht. |
| **im Team oder an Kundenprojekten arbeiten** | eine Konfigurationsdatei harmlos macht, die committet oder weitergegeben wurde: Eine Maske in git, in einem Screenshot oder in einem Ticket öffnet nichts. |
| **ein Open-Source-Projekt pflegen** | Ihnen erlaubt, KI-Werkzeuge in einem Repository laufen zu lassen, ohne dass Ihre eigenen Token zum Veröffentlichen in Dateien liegen, die diese Werkzeuge lesen. |
| **wissen wollen, was Ihre Werkzeuge getan haben** | ein Log darüber führt, welches Programm den Tresor wonach gefragt hat und was es bekommen hat. Das Log enthält nie ein Geheimnis. |

Sie müssen sich weder mit Kryptografie auskennen noch viel an Ihrem Code ändern. Die einzige Änderung an einer Anwendung ist die Adresse, die sie aufruft: der lokale Broker des Tresors (ein Vermittler, der Anfragen weiterleitet) anstelle des Anbieters.

## <a name="the-problem-in-one-minute"></a>Das Problem in einer Minute

Ein KI-Programmierwerkzeug arbeitet, indem es Ihre Dateien liest und Befehle ausführt. Ihre Schlüssel stehen in diesen Dateien und in der Umgebung dieser Befehle. Also landen die Schlüssel im Kontext des Werkzeugs, und von dort können sie zum Anbieter des Modells gelangen, in ein Log, in einen Commit oder in die Hände irgendeines Textes, der dem Werkzeug gesagt hat, was es als Nächstes tun soll.

Dem Werkzeug „Lies `.env` nicht“ zu sagen, hilft ein wenig. Es hilft nicht, wenn das Werkzeug `cat`, `grep`, `printenv` oder Ihre Testsuite ausführt.

claimtag geht den anderen Weg: **Der Schlüssel ist gar nicht erst da, wo er gelesen werden könnte.**

Geschützt werden so **die Zugangsdaten, nicht der Zugriff**. Ein Werkzeug, das Ihre Anwendung ausführen kann, kann weiterhin die Aufrufe Ihrer Anwendung an das eine Ziel senden, das Sie freigegeben haben, und das Log zeigt jeden davon. Es kann den Schlüssel weder lesen noch behalten noch woandershin mitnehmen.

## <a name="how-it-works"></a>Wie es funktioniert

![Der Weg eines Schlüssels in sechs Schritten. Der Schlüssel kommt aus der Datei .env in den Tresor, und heraus kommt eine Maske. Das Projekt, das KI-Werkzeug, git und ein Chat sehen nur die Maske. Ihre Anwendung sendet die Maske an den Tresor. Der Tresor prüft, wer anfragt und wohin die Anfrage geht, setzt den Schlüssel ein und ruft den freigegebenen Dienst auf.](../docs/media/workflow.png)
*Der Schlüssel kommt in den Tresor und geht von dort an den Dienst, den Sie freigegeben haben. Ihr Projekt, das KI-Werkzeug, git und ein Chat bekommen die Maske.*

Dasselbe ausführlicher:

1. **Speichern.** `claimtag add NAME` fragt den Wert mit einer verdeckten Eingabe ab und übergibt ihn dem Tresor. Der Tresor verschlüsselt ihn mit einem Schlüssel, der aus Ihrer Passphrase abgeleitet ist (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)), und hält den entsperrten Schlüssel in Arbeitsspeicher, der gegen das Auslagern (Swap) gesperrt ist.
2. **Maskieren.** Der Tresor erzeugt für das Geheimnis eine zufällige Maske. `claimtag mask-file .env` ersetzt das Original in Ihren Dateien durch diese Maske. Nichts an einer Maske ist aus dem Geheimnis abgeleitet.
3. **Binden.** `claimtag bind` legt fest, wohin ein Geheimnis gehen darf: ein Host, ein Pfadpräfix, die Methoden und der Header, in dem es übertragen wird. Alles andere wird abgelehnt. Der Befehl fragt erneut nach Ihrer Passphrase, denn eine Bindung ist Ihre Freigabe eines Ziels, und kein Programm soll sie an Ihrer Stelle erteilen können.
4. **Benutzen, ohne preiszugeben.** Ihre Anwendung sendet ihre Anfrage mit der Maske an den Broker im Tresor. Der Broker prüft, wer ihn aufruft, prüft die Bindung, tauscht die Maske gegen das Original und führt den HTTPS-Aufruf selbst aus. Ihre Anwendung hat das Original nie in der Hand.
5. **Das KI-Werkzeug überwachen.** Hooks sehen sich an, was das Werkzeug als Nächstes tun will. Sie lehnen einen Aufruf ab, der `~/.ssh`, `~/.aws`, die Datei mit den Anmeldedaten eines anderen Programms (git, npm, ein Browser und viele mehr) oder einen von Ihnen hinzugefügten Pfad öffnet. Sie halten einen Prompt auf, der ein Geheimnis enthält, und maskieren, was eine Datei oder ein Befehl zurückgibt, wo das Werkzeug das zulässt.
6. **Überwachen, was es sendet.** `claimtag run --gate` setzt eine Schleuse zwischen ein KI-Werkzeug und den Dienst seines Modells. Jeder Text, den das Werkzeug dorthin sendet, wird durchsucht, und die Geheimnisse darin werden unterwegs herausgenommen ([docs/GATE.md](../docs/GATE.md)).
7. **Finden.** Ein Geheimnis aus dem Tresor wird mit Sicherheit gefunden, im Klartext und durch übliche Kodierungen hindurch (base64, hex, URL-Kodierung und andere). Eines, das der Tresor nicht kennt, wird nach seinem Aussehen beurteilt: nach den Formen von [117 Arten von Schlüsseln](../docs/FORMATS.md) und nach Werten an einer Stelle, die für ein Geheimnis vorgesehen ist ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Den Aufrufer prüfen.** Jede Anfrage an den Tresor wird mit der Antwort abgeglichen, die das Betriebssystem selbst auf die Frage gibt: „Welcher Benutzer ist am anderen Ende dieser Verbindung?“ Auf nichts, was der Aufrufer über sich selbst sagt, wird vertraut.
9. **Protokollieren.** Jede Anfrage kommt mit dem aufrufenden Programm und dem Ergebnis in ein Audit-Log. `claimtag log` zeigt es an. Das Log enthält nie den Wert eines Geheimnisses.

Zwei Befehle geben Ihnen ein Original: `claimtag reveal NAME` gibt es aus, und unter Linux stellt `claimtag clipboard copy NAME` es für ein einziges Einfügen bereit. Beide fragen erneut nach Ihrer Passphrase.

![Die Teile von claimtag auf Ihrem Rechner. Der Dienst claimtagd enthält den Broker, den Tresor, den Matcher, das Audit-Log und die Schleuse; in der Tresordatei sind die Originale verschlüsselt. Ihre Anwendung erreicht den Broker über 127.0.0.1, und ein KI-Werkzeug erreicht auf demselben Weg die Schleuse. Die Browser-Erweiterung geht über claimtag-host; das Terminal, git, der Editor und die Hooks des KI-Werkzeugs gehen über den Befehl claimtag; claimtag-host und dieser Befehl erreichen claimtagd über einen lokalen Socket. Zwei Linien verlassen den Rechner: vom Broker zu freigegebenen Diensten, die das Original bekommen, und von der Schleuse zu KI-Diensten, die Masken bekommen. Mit claimtag run --isolated ist das KI-Werkzeug in einem Container, dessen einziger Weg nach draußen claimtagd ist.](../docs/media/architecture.png)
*Die Teile von claimtag auf Ihrem Rechner und die zwei Wege, auf denen claimtag nach draußen geht. Der Broker ruft die Dienste, die Sie freigegeben haben, mit dem Schlüssel auf. Die Schleuse gibt Text an einen KI-Dienst weiter, ohne die Geheimnisse, die sie darin gefunden hat.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) erklärt die Teile und die Suche nach Geheimnissen, verfolgt eine Anfrage durch den Broker und einen Werkzeugaufruf durch einen Hook und sagt, wo im Code die einzelnen Teile stehen. Dasselbe gibt es dort auch als [Folien](../docs/presentation/claimtag.pdf) und [für PowerPoint](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>In zwei Minuten ansehen

Wenn Go installiert ist, startet das hier eine Demo mit erfundenen Geheimnissen in einem Wegwerfordner und fasst nichts von Ihnen an:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Der Teil, auf den es ankommt:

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

Ein KI-Werkzeug, das diese Datei liest, ein Commit, der sie enthält, oder etwas, das in einen Chat eingefügt wird, trägt jetzt nur noch Masken weiter.

## <a name="what-it-looks-like"></a>So sieht es aus

**Auf einer Chat-Seite.** Die Browser-Erweiterung sieht sich einen Text an, bevor die Seite ihn bekommt.

![Bildschirmaufnahme von zwei Fenstern. Zwei Zeilen einer .env-Datei werden kopiert und in das Nachrichtenfeld einer Seite eingefügt. Im Feld erscheinen APP_NAME=shop und anstelle des Schlüssels für den Zahlungsdienst eine Maske, die mit ctag_ beginnt. Dann wird eine Zeile mit einem E-Mail-Passwort eingefügt. claimtag fragt zuerst nach, und nach einem Klick auf „Insert masked“ steht im Feld anstelle des Passworts der Hinweis „hidden by claimtag“ (von claimtag verborgen).](../docs/media/chat.gif)
*Einfügen aus einer `.env` in eine Chat-Seite. Den Schlüssel für den Zahlungsdienst kennt der Tresor, also kommt im Feld seine Maske an. Das E-Mail-Passwort kennt er nicht, also fragt claimtag zuerst nach.*

**In einem Editor.** Das Plugin markiert ein Geheimnis, während Sie schreiben.

![VS Code mit einer Datei config.yml. Eine Maske, die mit ctag_ beginnt, ist nicht markiert. Ein E-Mail-Passwort ist gelb unterstrichen. Der Schlüssel für einen Zahlungsdienst ist rot unterstrichen, und eine Meldung dazu sagt, dass hier sein Original steht, dass jeder es hat, der diese Datei liest, und dass seine Maske an seine Stelle treten kann. Die Statusleiste zählt zwei Funde.](../docs/media/shot-editor.png)
*Rot: ein Original aus dem Tresor. Gelb: ein Wert, der wie ein Geheimnis aussieht und den der Tresor nicht kennt. Die Meldung nennt den Namen des Geheimnisses, nie seinen Wert.*

| Das Popup der Erweiterung | Die Prüfung der Einrichtung |
| --- | --- |
| ![Das Popup der Browser-Erweiterung von claimtag, geöffnet auf einer Seite. Es sagt, dass der Tresor entsperrt und die Seite geschützt ist. Der Schalter „Protect this site“ ist eingeschaltet. Unter „Last found“ stehen PAYMENT_API_KEY mit seiner Maske und ein Wert, der verborgen wurde.](../docs/media/shot-popup.png) | ![Die Ausgabe von claimtag doctor. Sie geht der Reihe nach den Tresordienst, Dateien und Ordner, den Befehl claimtag, KI-Werkzeuge, dieses Projekt, Browser und diesen Rechner durch. Die letzte Zeile zählt die Fehler und die Warnungen.](../docs/media/shot-doctor.png) |
| Der Zustand des Tresors, die Schalter für diese Seite und das, was zuletzt gefunden wurde. | `claimtag doctor` prüft, was eingerichtet ist, und sagt, was fehlt und wie Sie es hinzufügen. |

Das sind die echten Programme, aufgenommen in einem Container ohne Netzwerk, mit erfundenen Geheimnissen. Nur das Modell von Claude Code ist durch eine Attrappe ersetzt, und die Chat-Seite ist eine Testseite. Wartezeiten sind herausgeschnitten. Die Fensterrahmen, der Mauszeiger, die eingeblendeten Tasten und die dünnen Linien um Geheimnisse und Masken wurden nachträglich hinzugefügt.

## <a name="install"></a>Installation

Bisher ist nichts in einer Paket-Registry oder einem Store, deshalb wird bei jeder der folgenden Installationen aus diesem Repository gebaut. Sie brauchen [Go](https://go.dev/dl/) und git: Go 1.27.5 oder neuer, oder ein älteres ab 1.21, das sich diese Version selbst holt. Keine dieser Installationen verlangt Administratorrechte. Sobald auf der [Seite mit den Releases](https://github.com/parv06/claimtag/releases) Dateien liegen, können Sie stattdessen diese nehmen ([welche, und wie Sie sie prüfen](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # baut nach ~/.local/bin
    claimtag service install         # startet den Tresor bei der Anmeldung (systemd), nach Rückfrage

Unter Ubuntu und Debian können Sie stattdessen ein `.deb` verwenden, bei dem der Tresor als eigener Systembenutzer läuft; das ist das stärkere Setup und braucht `sudo`. Siehe [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # baut nach ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # diese Zeile in ~/.zshrc eintragen
    claimtag service install         # startet den Tresor bei der Anmeldung (launchd), nach Rückfrage

### <a name="windows"></a>Windows

In PowerShell, unter Windows 11 oder einem aktuellen Windows 10:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Öffnen Sie ein neues Terminal, dann:

    claimtag service install         # startet den Tresor bei der Anmeldung, nach Rückfrage

**macOS und Windows sind experimentell.** Die Tests dafür laufen auf Mac- und Windows-Rechnern bei GitHub, und in [docs/PLATFORMS.md](../docs/PLATFORMS.md) steht, was der letzte Lauf gezeigt hat. Noch hat kein Mensch claimtag dort im Alltag benutzt. Einige Schutzmaßnahmen sind dort schwächer; der [Vergleich](#linux-macos-and-windows-compared) sagt, welche.

### <a name="remove-it"></a>Entfernen

Nehmen Sie zuerst die Hooks heraus. Die meisten KI-Werkzeuge halten jeden Prompt auf, wenn das Programm hinter einem Hook fehlt.

    claimtag agents remove all --user    # die Hooks in Ihren KI-Werkzeugen
    claimtag precommit uninstall         # in jedem Repository, das die Hooks von claimtag hat
    claimtag service uninstall           # der Start bei der Anmeldung

Die Masken in Ihren Dateien bleiben Masken: Holen Sie sich vor der letzten dieser Zeilen, die unter Linux und macOS den Tresor anhält, mit `claimtag reveal NAME` zurück, was Sie noch brauchen. Löschen Sie danach die Programme. In [docs/INSTALL.md](../docs/INSTALL.md) steht, wo alles liegt und wie Sie das `.deb` entfernen.

## <a name="first-steps"></a>Erste Schritte

Auf jedem System gleich:

    claimtag init                    # den Tresor anlegen, eine Passphrase wählen
    claimtag import .env             # speichert die Geheimnisse der Datei und trägt Masken in sie ein

Oder ein Geheimnis nach dem anderen:

    claimtag add STRIPE_KEY          # der Wert wird verdeckt abgefragt; nie als Argument
    claimtag mask-file .env          # Ihre Datei enthält jetzt die Maske

Legen Sie fest, wohin das Original gehen darf, und lassen Sie Ihre Anwendung über den Broker laufen. `bind` fragt nach Ihrer Passphrase und muss in Ihrem eigenen Terminal eingegeben werden: Aus einem Befehl heraus, den ein KI-Werkzeug ausführt, lehnt der Tresor es ab.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # die Anwendung findet die Adresse des Brokers in CLAIMTAG_URL_STRIPE

Rufen Sie in der Anwendung `CLAIMTAG_URL_STRIPE` anstelle von `https://api.stripe.com` auf und senden Sie den Schlüssel aus `.env` weiter wie bisher. Der Schlüssel, den die Anwendung sendet, ist jetzt die Maske.

Dasselbe funktioniert mit einem PostgreSQL-Passwort:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # die Anwendung findet den Broker in CLAIMTAG_PGHOST und CLAIMTAG_PGPORT

Die Anwendung verbindet sich mit dieser Adresse anstelle von `db.example.com`, mit der Maske als Passwort. Der Tresor meldet sich über verifiziertes TLS am echten Server an. In [docs/BROKER.md](../docs/BROKER.md) stehen die Prüfungen und die Grenzen von beiden.

Nach dem Abmelden oder einem Neustart ist der Tresor gesperrt. `claimtag unlock` öffnet ihn.

## <a name="connect-your-tools"></a>Ihre Werkzeuge anschließen

**KI-Programmierwerkzeuge.** claimtag schreibt die Hooks jedes Werkzeugs für Sie, zeigt vorher jede Änderung und fragt nach:

    claimtag agents                      # die unterstützten Werkzeuge und welche davon auf diesem Rechner sind
    claimtag agents install all --user   # Hooks für jedes davon, in Ihren eigenen Einstellungen
    claimtag doctor                      # sagt, ob alles an seinem Platz ist

Codex führt Hooks erst aus, nachdem Sie sie dort mit `/hooks` freigegeben haben. Unterstützt werden Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (früher Cursor), Windsurf und Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp und Cline auf der Kommandozeile. Sechs davon wurden tatsächlich mit claimtag ausgeführt, mit einer Attrappe anstelle des Modells: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code und Cline. Was die übrigen bekommen, ist nach der eigenen Dokumentation des jeweiligen Werkzeugs geschrieben und wurde **nicht mit dem echten Programm ausgeführt**. Was ein Hook darf, ist von Werkzeug zu Werkzeug sehr verschieden; die Tabelle steht in [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code in einem Terminal, mit dem Auftrag, ein Projekt zu deployen. Sein Befehl cat .env bekommt zwei Masken, die mit ctag_ beginnen. Sein Befehl cat ~/.aws/credentials wird aufgehalten, mit der Meldung von claimtag, dass ~/.aws auf der Liste der geschützten Pfade steht und dass Claude Code den Benutzer fragen soll, wenn die Datei wirklich gebraucht wird.](../docs/media/shot-agent.png)
*Claude Code liest `.env` und bekommt Masken. Der Befehl, der `~/.aws` öffnet, wird abgelehnt, und das Werkzeug erfährt, warum.*

**Eine Schleuse für das, was sie senden.** Werkzeuge senden auch Anfragen, von denen kein Hook erfährt, zum Beispiel eine Zwischenfrage. Eine Schleuse sieht sich jede Anfrage an, die ein Werkzeug an den Dienst seines Modells sendet, und nimmt die Geheimnisse aus ihrem Text heraus:

    claimtag run --gate -- claude        # dasselbe mit codex und gemini

Verwenden Sie sie zusammen mit den Hooks. In [docs/GATE.md](../docs/GATE.md) stehen die Einstellungen für andere Werkzeuge und für Ihre eigenen Programme.

**Ein Container ohne Netzwerk (Linux, mit Docker).** Das ist das stärkste Setup. Das Werkzeug sieht ein einziges Projekt und sonst nichts von Ihnen, und sein einziger Weg nach draußen führt durch die Schleuse und zu den Hosts, an die Sie ein Geheimnis gebunden haben:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

In [docs/ISOLATION.md](../docs/ISOLATION.md) steht, was vorzubereiten ist, was das Werkzeug dort drinnen bekommt und wie Sie dasselbe auf anderen Systemen mit einer virtuellen Maschine erreichen.

**Browser.** Bauen Sie die Erweiterung in `extension/` (`npm install && npm run build`, wofür Node.js und Go nötig sind), laden Sie sie in Chrome, Edge oder Firefox und erlauben Sie ihr dann, den Tresor zu erreichen:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Sie arbeitet auf den Chat-Seiten der KI-Dienste auf ihrer Liste, auf jeder anderen Seite nach einem Klick („Protect this site“) und, wenn Sie das einschalten, auf allen Seiten. Was der Tresor kennt, wird durch seine Maske ersetzt, während Sie es einfügen, tippen, hineinziehen oder anhängen. Bei dem, was nur wie ein Geheimnis aussieht, fragt sie Sie und braucht dafür keinen Tresor. Sie fragt auch bei einem Archiv oder einem Office-Dokument, in dem ein Geheimnis steckt, weil sich dort nichts maskieren lässt.

**Git und andere Versionsverwaltungen.** `claimtag precommit install` fügt dem Repository, in dem Sie sich befinden, drei Hooks hinzu: für die Dateien eines Commits, für seine Nachricht und für alles, was ein Push senden würde. Sie halten bei einem Geheimnis an, das der Tresor kennt, bei der Form einer weithin bekannten Schlüsselart und bei einem Wert an einer Stelle, die für ein Geheimnis vorgesehen ist. Jede zum Commit vorgemerkte Datei wird mit dem Tresor abgeglichen: auch ein Bild oder eine Datenbankdatei, eine Datei beliebiger Größe und eine Datei, die `.claimtagignore` ausnimmt. `claimtag scan --commits` geht die Historie durch, die schon da ist. Mercurial, Subversion, ein eigener Server und das Framework [pre-commit](https://pre-commit.com) sind in [docs/VCS.md](../docs/VCS.md) beschrieben.

**Zwischenablage (Linux).** `claimtag clipboard install` startet bei jeder Anmeldung am Desktop einen Wächter. Wenn Sie Text kopieren, der ein Geheimnis enthält, das der Tresor kennt, bekommt die Zwischenablage denselben Text mit der Maske darin. `claimtag clipboard copy NAME` ist für die Fälle, in denen Sie tatsächlich das Original wollen: einmal einfügen, dann ist es weg. Das funktioniert unter X11 und unter GNOME mit Wayland; in [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) steht, was es nicht kann.

**Schlüsseldateien, die sich nicht maskieren lassen (Linux, optional).** `~/.aws/credentials` und private SSH-Schlüssel müssen die echten Werte enthalten. Das `.deb` installiert `claimtag-guard`, einen kleinen root-Dienst, der ausgeschaltet ist, bis Sie ihn einschalten. Der Kernel fragt ihn, bevor eine solche Datei geöffnet wird, und er weist ein Programm ab, das ein KI-Werkzeug gestartet hat, egal wie der Befehl aussah:

    sudo claimtag-guard check                      # sagt, was die Einstellungen abdecken; ändert nichts
    sudo systemctl enable --now claimtag-guard

Er hindert Ihr KI-Werkzeug auch daran, `aws`, `gcloud` oder `gh` mit Ihrer gespeicherten Anmeldung auszuführen; deshalb ist es Ihre Entscheidung. In [docs/GUARD.md](../docs/GUARD.md) steht, was er aufhält und was an ihm vorbeikommt.

**Editoren.** Plugins für VS Code und die IDEs von JetBrains liegen in `editors/`, und `claimtag lsp` ist ein Language-Server für Neovim, Vim, Helix, Emacs, Sublime Text, Kate und andere ([docs/EDITORS.md](../docs/EDITORS.md)). Sie markieren beim Schreiben Originale und das, was wie ein Geheimnis aussieht, setzen mit einem Klick die Maske ein oder legen ein neues Geheimnis in den Tresor und sagen, wofür eine Maske steht. Die beiden Plugins können die Masken bei jedem Speichern einsetzen.

## <a name="everyday-commands"></a>Befehle für den Alltag

| Befehl | Was er tut |
| --- | --- |
| `claimtag status` | Läuft der Tresor, ist er entsperrt |
| `claimtag add NAME` / `remove NAME` / `list` | Geheimnisse verwalten. `list` zeigt Namen und Masken, nie Werte |
| `claimtag import .env` | Jedes Geheimnis einer `.env`-Datei speichern und Masken in die Datei eintragen. `--prefix shop_` hält die Namen zweier Projekte auseinander |
| `claimtag mask-file FILE…` | Bekannte Originale in Dateien durch Masken ersetzen |
| `claimtag scan [FILE…]` | Originale melden und das, was wie ein Geheimnis aussieht. Ändert nichts |
| `claimtag scan --project` | Dasselbe für jede Datei des Projekts, auch in Archiven und Office-Dokumenten. `--staged` prüft, was `git commit` aufnehmen würde, `--commits` die Historie eines git-Repositorys, `--ai-tools` die Einstellungsdateien von KI-Werkzeugen. `--json` und `--sarif` für andere Programme |
| `claimtag precommit install` / `uninstall` | Einen Commit aufhalten, der ein Geheimnis enthält, mit Hooks von git oder Mercurial, und bei git auch einen Push |
| `claimtag agents install all --user` / `remove all --user` | Die Hooks von claimtag in die KI-Werkzeuge auf diesem Rechner eintragen oder sie wieder herausnehmen |
| `claimtag doctor` | Den Dienst, den Tresor, die Hooks jedes KI-Werkzeugs und das Projekt prüfen und zu allem, was nicht stimmt, die Abhilfe nennen |
| `claimtag filter` | Die Standardeingabe auf die Standardausgabe kopieren und dabei Originale maskieren |
| `claimtag bind NAME …` | Festlegen, wohin der Broker ein Geheimnis senden darf |
| `claimtag run -- COMMAND` | Einen Befehl mit den Adressen des Brokers in seiner Umgebung starten. `--gate` startet ein KI-Werkzeug so, dass bereinigt wird, was es an sein Modell sendet, `--isolated` startet es in einem Container ohne Netzwerk |
| `claimtag protect PATH…` / `unprotect PATH…` | Einen Pfad hinzufügen, den kein KI-Werkzeug öffnen darf, oder einen von der Liste nehmen. `claimtag protect` allein zeigt die Liste |
| `claimtag lock` / `unlock` | Den Tresor schließen und öffnen |
| `claimtag passphrase` | Die Passphrase ändern. Der Tresor bekommt einen neuen Schlüssel, und jedes Geheimnis wird neu verschlüsselt |
| `claimtag tpm status` / `bind` / `unbind` | Linux: den Tresor an den Sicherheitschip dieses Rechners koppeln, sodass sich eine Kopie der Tresordatei nirgendwo sonst öffnen lässt. `claimtag recover` öffnet ihn mit dem Wiederherstellungsschlüssel, wenn der Chip weg ist |
| `claimtag log` | Wer wonach gefragt hat |
| `claimtag reveal NAME` | Ein Original ausgeben, nachdem die Passphrase erneut eingegeben wurde |
| `claimtag clipboard watch` | Linux: ein kopiertes Geheimnis gegen seine Maske tauschen. `clipboard install` startet das bei der Anmeldung; `clipboard copy NAME` legt ein Original für ein einziges Einfügen in die Zwischenablage |
| `claimtag service install` / `uninstall` / `status` | Den Tresor bei der Anmeldung starten |
| `claimtag lsp` | Der Language-Server, den ein Editor startet |
| `claimtag completion bash` / `zsh` | Ein Skript ausgeben, das in Ihrer Shell Befehle und Optionen vervollständigt |
| `claimtag-guard check` / `status` / `log` | Linux, als root: die Einstellungen des Dateiwächters, sein Zustand und seine Aufzeichnung der abgewiesenen Öffnungsversuche |

`claimtag` ohne Argumente listet jeden Befehl auf.

![Die Ausgabe von claimtag log -n 5: eine Tabelle mit der Zeit, dem Vorgang, dem Ergebnis, dem Programm, dem Geheimnis und dem, was das Programm bekommen hat. In vier Zeilen hat claimtag einen Text für Claude Code maskiert. In einer Zeile wurde der Befehl abgelehnt, der ~/.aws nennt, und das Programm hat nichts bekommen.](../docs/media/shot-log.png)
*`claimtag log` sagt, welches Programm wonach gefragt hat und was es bekommen hat.*

## <a name="what-is-in-the-box"></a>Was alles dabei ist

| Teil | Was er tut | Wo |
| --- | --- | --- |
| `claimtagd` | Der Tresordienst, die Broker für HTTP-APIs und PostgreSQL und die Schleusen zu den KI-Diensten | `cmd/claimtagd` |
| `claimtag` | Das Kommandozeilenprogramm | `cmd/claimtag` |
| Hooks für KI-Werkzeuge | Lehnen Aufrufe ab, die einen geschützten Pfad öffnen, halten Prompts auf, die ein Geheimnis enthalten, maskieren Werkzeugausgaben | `claimtag agents`, `plugins/` |
| Isolierter Lauf | Linux, mit Docker: ein KI-Werkzeug in einem Container, dessen einziger Weg nach draußen die Schleuse und der Broker sind | `claimtag run --isolated` |
| MCP-Server | Lässt ein KI-Werkzeug Masken auflisten und erfahren, wie man den Broker aufruft. Nur lesend | `claimtag mcp` |
| Browser-Erweiterung | Maskiert Geheimnisse, während Sie sie in einer Webseite einfügen, tippen, hineinziehen oder anhängen | `extension/` |
| Editor-Plugins, Language-Server | Markieren ein Original und das, was wie ein Geheimnis aussieht, setzen die Maske ein, sagen, wofür eine Maske steht | `editors/`, `claimtag lsp` |
| Hooks für die Versionsverwaltung | Prüfen die Dateien eines Commits, seine Nachricht und jeden Push | `claimtag precommit` |
| Ignore-Dateien | Schreibt `.aiignore`, `.cursorignore` und Ähnliches für Schlüsseldateien, die sich nicht maskieren lassen | `claimtag ignore sync` |
| Zwischenablage-Wächter | Linux: tauscht ein kopiertes Geheimnis gegen seine Maske | `claimtag clipboard` |
| Dateiwächter | Linux: ein optionaler root-Dienst, der ein Programm abweist, das ein KI-Werkzeug gestartet hat, wenn es eine Schlüsseldatei öffnet | `cmd/claimtag-guard` |
| Prüfstand | Probiert bekannte Wege, auf denen ein Geheimnis nach außen gelangt, am Werkzeug aus und meldet, welche undicht sind | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Linux, macOS und Windows im Vergleich

Der Entwurf ist überall derselbe. Wie das Betriebssystem gefragt wird, ist verschieden, und ebenso, wie viel es zusichern kann.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Darauf entwickelt und dort von Hand ausgeführt | **Ja** | Nein | Nein |
| Automatisierte Tests laufen darauf | Ja | Ja, auf Rechnern von GitHub | Die Unit-Tests, auf Rechnern von GitHub |
| Der Benutzer des Aufrufers wird vom System geprüft | Ja | Ja | Ja |
| Der Speicher des Tresors ist für Ihre anderen Programme verschlossen | Ja | Debugger werden abgewiesen | **Nein** |
| Der Tresor kann als eigener Systembenutzer laufen | Ja (`.deb`) | Nein | Nein |
| Schlüssel werden nicht ausgelagert (Swap) | Ja | Ja | Ja |
| Startet bei der Anmeldung über | systemd | launchd | den Run-Schlüssel Ihres Kontos |
| Geschützte Pfade in anderer Groß- und Kleinschreibung (`~/.SSH`) werden abgefangen | Nicht nötig | Ja | Ja |
| Passphrase aus einem Skript (`--passphrase-fd`) | Ja | Ja | Nein |
| Schleuse für KI-Werkzeuge (`claimtag run --gate`) | Ja | Ja, nicht mit einem echten Werkzeug ausprobiert | Ja, nicht mit einem echten Werkzeug ausprobiert |
| KI-Werkzeug ohne Netzwerk | In einem Container (`claimtag run --isolated`, mit Docker) | In einer virtuellen Maschine, die Sie selbst einrichten, nicht ausprobiert | In einer virtuellen Maschine, die Sie selbst einrichten, nicht ausprobiert |
| Zwischenablage-Wächter | X11 und GNOME unter Wayland | Nein | Nein |
| Dateiwächter für Schlüsseldateien | Ja (`.deb`, aus, bis er eingeschaltet wird) | Nein | Nein |
| Tresor an den Sicherheitschip gebunden (TPM 2.0) | Ja, wenn Sie es einschalten | Nein | Nein |
| Editor-Plugins | In VS Code und IntelliJ IDEA ausgeführt | Funktionieren voraussichtlich, nicht ausgeführt | Funktionieren voraussichtlich, nicht ausgeführt |

Unter Windows kann ein Programm, das unter Ihrem Benutzerkonto läuft, den Speicher des Tresors lesen, solange der Tresor entsperrt ist. Sperren Sie den Tresor, wenn Sie ihn nicht benutzen. Die vollständige Tabelle, mit den Systemaufrufen hinter jeder Zeile und den Speicherorten der Dateien, steht in [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Was claimtag nicht aufhält

Drei Dinge bleiben in jeder Version dieses Entwurfs offen. [docs/CHANNELS.md](../docs/CHANNELS.md) geht jeden Weg durch, der aus Ihrem Rechner hinausführt, und sagt, was geschlossen ist und was nicht; die vollständige Liste steht in [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md).

1. **Ein Werkzeug, das einen Schlüssel benutzt, ohne ihn zu sehen.** Der Broker setzt das Original für jedes Ihrer Programme ein, das eine gültige Maske an das gebundene Ziel sendet. Ein KI-Werkzeug, das Ihre Anwendung oder `curl` ausführen kann, kann den Schlüssel deshalb an diesem einen Ziel benutzen. Es kann den Schlüssel nicht erfahren und ihn nicht woandershin senden. Das Log hält jede Nutzung fest. Am weitesten reicht das bei einem Datenbankpasswort: Ein Werkzeug mit der Maske kann jede Anweisung ausführen, die der gebundene Datenbankbenutzer ausführen darf.

2. **Ein getarntes Geheimnis, wo ein Original vorhanden ist.** Der Matcher (der Teil, der Text nach Geheimnissen aus dem Tresor durchsucht) findet ein bekanntes Geheimnis im Klartext und durch übliche Kodierungen hindurch, bis zu drei Schichten tief. Ein Programm, das ein Original in der Hand hat, kann es umdrehen, zerteilen oder verschlüsseln, und kein Matcher wird das erkennen. Deshalb hält der Entwurf Originale von vornherein aus Dateien heraus.

3. **Schadsoftware mit Administratorrechten.** Ein Programm mit root- oder Administratorrechten kann den Speicher des Tresors lesen, solange der Tresor entsperrt ist, die Programme austauschen und Ihre Passphrase mitschneiden. Nichts auf demselben Rechner hält das auf.

Ebenfalls nicht aufgehalten wird:

- **Ein Geheimnis, das der Tresor nicht kennt und das nach nichts aussieht**, etwa ein Passwort aus gewöhnlichen Wörtern mitten in einem Satz. Alles außerhalb des Tresors wird nur nach seinem Aussehen beurteilt.
- **Ein Pfad, den ein Befehl zusammenbaut, während er läuft.** Der Hook liest einen Befehl so, wie eine Shell es täte, bevor er läuft. Was ein Skript öffnet, sieht er nicht. Unter Linux schließt der Dateiwächter das für die Schlüsseldateien, die ihm genannt wurden, wenn Sie ihn eingeschaltet haben; ein Auftrag, den das Werkzeug an `cron`, `systemd-run` oder einen Container übergibt, kommt an ihm vorbei.
- **Was ein Werkzeug einem Hook nicht erlaubt.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie und goose lassen einen Hook nicht ändern, was ein Befehl ausgibt. Eine Datei mit einem Geheimnis darin wird dort nicht geöffnet, aber ein Geheimnis, das ein Befehl auf anderem Weg ausgibt, erreicht das Modell. Crush, Auggie und goose lassen keinen Hook einen Prompt aufhalten.
- **Wovon kein Hook erfährt**: manche Nebenanfragen eines Werkzeugs, das, was ein Befehl in Codex ausgibt, bevor er beendet ist (`claimtag agents install codex --system` schließt das), und das, was ein Editor von sich aus einem Prompt hinzufügt. Die Liste für jedes Werkzeug steht in [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md). Eine [Schleuse](../docs/GATE.md) sieht alles, was gesendet wird. Ein Werkzeug, bei dem Sie keine Adresse für den Dienst seines Modells einstellen können, hat keine Schleuse.
- **Ein Projekt, das die Hooks abschaltet.** Manche Werkzeuge übernehmen eine Einstellung dafür aus dem Projekt, das Sie gerade geklont haben. `claimtag doctor` zeigt das an. `claimtag run --gate`, ein Container und die Hooks für den ganzen Rechner (`--system`, für Claude Code und Codex) liegen außerhalb der Reichweite eines Projekts.
- **Bilder und PDFs.** Kein Teil von claimtag liest sie. In Archive und Office-Dokumente wird hineingeschaut, aber nicht in 7z, rar oder eine Datei mit Passwort.
- **Desktop-Anwendungen sowie alle Seiten, für die die Erweiterung keine Berechtigung hat.**
- **Ein Programm, das unter Ihrem Benutzerkonto läuft**, überall dort, wo auch der Tresor unter Ihrem Benutzerkonto läuft: beim Entwicklungs-Setup unter Linux und bei jedem Setup unter macOS und Windows. Es kann den Tresor beenden oder seine Programme austauschen. Das `.deb` für Linux engt das mit einem eigenen Systembenutzer ein. Dieser Tresor wiederum sieht weniger von Ihren Programmen: Er kennt sie nach ihrem Namen und nicht nach ihrer Datei und kann nicht feststellen, welches von ihnen einen lokalen Port belegt ([docs/INSTALL.md](../docs/INSTALL.md), „What the service may do“).
- **Ein Geheimnis, das schon nach außen gelangt ist.** Wenn ein Schlüssel in der Historie von git oder in einem alten Chat stand, bevor Sie claimtag installiert haben, ändern Sie ihn bei seinem Anbieter. `claimtag scan --commits` sucht in der Historie eines Repositorys nach solchen Schlüsseln.

## <a name="how-the-claims-are-checked"></a>Wie die Behauptungen geprüft werden

- `go test -race ./...` und `go test -race -tags e2e ./e2e/` in diesem Repository. Die End-to-End-Tests führen die echten Programme aus und durchsuchen jede Datei und jede Ausgabezeile nach einem Original.
- Der Prüfstand in [`leak-bench/`](../leak-bench/) probiert die Wege, auf denen ein Geheimnis nach außen gelangt, am Werkzeug aus und meldet, welche undicht sind, auch die, die es immer noch sind. Starten Sie ihn mit `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` startet die echten Programme Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code und Cline in einem Container ohne Netzwerk. Eine Attrappe anstelle des Modells verlangt von ihnen Geheimnisse auf jede Weise, die hier bekannt ist, und jede Anfrage, die sie senden, wird durchgesehen. Jedes Szenario wird zuerst ohne claimtag durchgespielt, um zu zeigen, dass das Geheimnis dann hinausgelangt.
- `packaging/test-isolation.sh` spielt einen Diebstahl aus dem Inneren des isolierten Laufs durch. `packaging/test-shells.sh` erzeugt zufällige Kommandozeilen, führt diejenigen, die der Hook zulässt, in echten Shells aus und beobachtet, ob eine geschützte Datei geöffnet wird.
- Die Browser-Erweiterung hat Playwright-Tests gegen einen echten Tresor. Die Editor-Plugins werden in VS Code und IntelliJ IDEA ausgeführt, die Hooks für die Versionsverwaltung mit echtem git, Git LFS, Mercurial und Subversion.
- `packaging/test-deb.sh` und `packaging/test-units.sh` installieren, benutzen und entfernen das `.deb` in einem Container. Das zweite tut es unter einem echten systemd, wo der Tresor als eigener Benutzer läuft, und lässt den Besitzer, einen anderen Benutzer und die Attrappe eines KI-Werkzeugs Dinge von ihm verlangen.
- Einmal pro Woche werden die Tests des Matchers und des Maskencodes selbst getestet: Ein Werkzeug verändert den Code an kleinen Stellen und zählt, wie viele Änderungen die Tests bemerken (die letzte Zählung steht in [CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests)). Jede Nacht werden der Matcher und der SQL-Leser des PostgreSQL-Brokers einige Minuten lang mit seltsamen Eingaben gefüttert.

All das läuft unter Linux. Unter macOS laufen die Unit-Tests und die End-to-End-Tests auf Rechnern von GitHub, unter Windows die Unit-Tests; in [docs/PLATFORMS.md](../docs/PLATFORMS.md) steht, was der letzte Lauf gezeigt hat und was dort noch fehlschlägt. Noch nicht geprüft: eine Prüfung von außen; langer täglicher Gebrauch, gleich auf welchem System; die KI-Werkzeuge außer diesen sechs; ein echtes Konto bei einem KI-Dienst; eine echte Chat-Seite; Firefox und Edge; andere Editoren als diese beiden.

## <a name="questions"></a>Fragen

**Worin unterscheidet sich das von anderen Werkzeugen?** Mehrere gute Werkzeuge arbeiten am selben Problem, und manche sind an einigen Stellen stärker. [docs/COMPARISON.md](../docs/COMPARISON.md) nennt sie und sagt, wo.

**„Wenn das KI-Werkzeug Shell-Befehle ausführen kann, kommt es sowieso an meine Geheimnisse.“**
Es kann alles lesen, was ein Shell-Befehl erreichen kann; es kommt also darauf an, wo das Geheimnis liegt. Sobald ein Geheimnis im Tresor ist und seine Maske in Ihren Dateien steht, ist das Original in keiner Projektdatei, keiner Umgebungsvariable, keiner Kommandozeile und keinem Log. Es liegt verschlüsselt in der Tresordatei und im Speicher des Tresordienstes, der unter Linux für Ihre anderen Programme verschlossen ist (in [docs/PLATFORMS.md](../docs/PLATFORMS.md) steht, wo das schwächer ist). `claimtag reveal` fragt nach der Passphrase, die das Werkzeug nicht hat. Was ein Shell-Befehl weiterhin erreichen kann, ist ein Geheimnis, von dem der Tresor nie erfahren hat, und eine Schlüsseldatei, die keine Maske enthalten kann, etwa `~/.aws/credentials`. Der Hook lehnt einen Befehl ab, der eine solche Datei nennt. Für einen, der den Pfad zusammenbaut, während er läuft, gibt es unter Linux den optionalen Dateiwächter.

**„Das Werkzeug kann immer noch alles tun, was es mit dem echten Schlüssel tun könnte.“**
Am gebundenen Ziel ja: claimtag schützt die Zugangsdaten, nicht den Zugriff. Ein Werkzeug, das Ihre Anwendung oder `curl` ausführen kann, kann Anfragen an den einen Host, mit dem Pfadpräfix und den Methoden senden, die die Bindung erlaubt, solange der Tresor entsperrt ist, und jede davon steht im Log. Was es nicht kann, ist, den Schlüssel mitzunehmen: ihn an einen anderen Host senden, ihn in einen Commit oder einen Chat schreiben oder ihn später von woanders benutzen. Eine Sitzung, die schiefgegangen ist, hinterlässt Ihnen ein Log zum Lesen und keinen Schlüssel, dem Sie nachjagen müssen. Um einzuschränken, was der Schlüssel selbst darf, geben Sie ihm bei seinem Anbieter weniger Rechte und binden Sie den engsten Pfad, den Ihre Anwendung braucht. Ein Pfad, auf dem der Anbieter neue Schlüssel ausgibt, würde dem Werkzeug einen Schlüssel geben, den claimtag nie gesehen hat.

**Meine Geheimnisse liegen schon in 1Password, Doppler, Infisical, SOPS oder pass.**
Lassen Sie sie dort. Jedes davon kann einen Wert über eine Pipe an `claimtag add` oder `claimtag import -` übergeben, sodass er unterwegs nie in einer Datei oder einer Variable steht. Die Zeilen dazu stehen in [docs/RECIPES.md](../docs/RECIPES.md).

**Wie viel fremder Code steckt darin?**
Die Programme sind aus der Go-Standardbibliothek und drei Modulen gebaut, die das Go-Projekt selbst pflegt: `golang.org/x/crypto`, `golang.org/x/sys` und `golang.org/x/term`. Kein anderer Code wird einkompiliert. Die Browser-Erweiterung, das VS-Code-Plugin und das npm-Paket führen keine Abhängigkeit auf, die mit ihnen installiert wird; ihre Build-Werkzeuge sind Entwicklungsabhängigkeiten mit festgelegten Versionen. Das JetBrains-Plugin nutzt, was die IDE bereitstellt.

**Sendet claimtag meine Geheimnisse oder irgendwelche Daten irgendwohin?**
Nein. Es gibt keine Telemetrie und kein Konto. Der Tresor macht keinen Netzwerkaufruf außer denen, die Ihre Programme von ihm verlangen: an den Host, an den Sie ein Geheimnis gebunden haben, und, wenn ein KI-Werkzeug mit einer Schleuse gestartet wird, an den Dienst seines Modells.

**Was, wenn ich die Passphrase vergesse?**
Dann sind die Geheimnisse im Tresor verloren. Es gibt keine Wiederherstellung und keine weitere Kopie. Bewahren Sie die Originale zusätzlich im Dashboard Ihres Anbieters oder in einem Passwortmanager auf. (Der Wiederherstellungsschlüssel eines an den Chip gebundenen Tresors ersetzt den Chip, nie die Passphrase.)

**Was, wenn jemand meine Tresordatei kopiert?**
Diese Person braucht Ihre Passphrase, und Argon2id macht jeden Rateversuch langsam. Unter Linux können Sie weiter gehen: `claimtag tpm bind` koppelt den Tresor an den Sicherheitschip Ihres Rechners, und die Kopie lässt sich dann auf keinem anderen Rechner öffnen, welche Passphrase auch probiert wird. Siehe [docs/INSTALL.md](../docs/INSTALL.md), „Binding the vault to the security chip“.

**Muss ich meine Anwendung ändern?**
Eine Sache: die Adresse, die sie aufruft. Die Anwendung liest ihren Schlüssel weiter aus `.env`; dieser Schlüssel ist jetzt eine Maske, und die Adresse des Brokers kommt aus einer Umgebungsvariable, die `claimtag run` setzt.

**Meine Anwendung spricht mit einer Datenbank, nicht mit einer HTTP-API.**
PostgreSQL hat einen eigenen Broker: siehe [Erste Schritte](#first-steps). Andere Datenbanken sind noch nicht abgedeckt. Ein Geheimnis, das Sie nicht über einen Broker leiten können, lässt sich trotzdem aus Dateien und Prompts heraushalten, aber Ihre Anwendung braucht dann das Original, und wo immer ein Original ist, kann es nach außen gelangen.

**Kann das KI-Werkzeug den Tresor nicht einfach nach dem Geheimnis fragen?**
Fragen kann es. Nur `reveal` gibt ein Original zurück, und `reveal` braucht Ihre Passphrase, die das Werkzeug nicht hat. Jede Anfrage kommt ins Log. Tippen Sie die Passphrase niemals in ein KI-Werkzeug ein.

**Kann ich eine Maske gefahrlos committen?**
Ja. Sie ist zufällig und öffnet ohne Ihren Tresor nichts.

## <a name="documents"></a>Dokumente

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Mitwirken

Issues und Pull Requests sind willkommen, und Berichte von macOS- und Windows-Rechnern sind im Moment besonders nützlich. Lesen Sie vorher [CONTRIBUTING.md](../CONTRIBUTING.md) und den [Verhaltenskodex](../CODE_OF_CONDUCT.md). Änderungen stehen in [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Sicherheit

Bitte melden Sie eine Schwachstelle vertraulich. Siehe [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Lizenz

MIT. Siehe [LICENSE](../LICENSE). [NOTICE](../NOTICE) enthält die Lizenz der Go-Module, mit denen die Programme gebaut sind.
