# <picture><source media="(prefers-color-scheme: dark)" srcset="../docs/media/logo-dark.svg"><img src="../docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: [English](../README.md) / [Русский](README.ru.md) / [Беларуская](README.be.md) / [Қазақша](README.kk.md) / [Українська](README.uk.md) / [Polski](README.pl.md) / [Deutsch](README.de.md) / **Română** / [Eesti](README.et.md) / [Latviešu](README.lv.md) / [Lietuvių](README.lt.md) / [ქართული](README.ka.md) / [Հայերեն](README.hy.md) / [Azərbaycanca](README.az.md) / [Кыргызча](README.ky.md) / [Тоҷикӣ](README.tg.md) / [Türkmençe](README.tk.md) / [O‘zbekcha](README.uz.md) / [日本語](README.ja.md) / [Türkçe](README.tr.md)

> Aceasta este traducerea în română a fișierului README scris în engleză. Acolo unde cele două diferă, textul în engleză este cel corect. Traducerea a fost făcută automat și nu a fost încă citită de un vorbitor nativ: corecturile sunt binevenite.

<!-- translated from README.md, stamp 55371f522bca44d8 -->

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag ține cheile API și parolele tale reale departe de instrumentele AI.**

Fișierele proiectului tău conțin **măști** aleatorii, de exemplu `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. Valorile reale, **originalele**, stau într-un **seif** (vault) local, pe calculatorul tău. Un original iese din seif doar spre o destinație pe care ai aprobat-o sau atunci când îl ceri chiar tu, cu fraza ta de acces (passphrase).

Așa că, atunci când un instrument AI de programare îți citește fișierul `.env`, rulează `printenv`, îți copiază configurația în contextul lui sau o pune într-un commit git, primește măști. O mască nu deschide nimic.

![Înregistrare de ecran a unui terminal. Un fișier .env arată două secrete inventate. După claimtag import .env, același fișier conține două măști care încep cu ctag_. Apoi lui Claude Code i se cere să facă deploy la proiect. Claude Code citește .env și primește cele două măști. Încearcă să deschidă ~/.aws/credentials, iar claimtag refuză.](../docs/media/demo.gif)
*Două secrete devin măști. Claude Code citește fișierul și primește măștile. Când încearcă să deschidă un fișier protejat, claimtag refuză. ([Același lucru, ca video](../docs/media/demo.mp4))*

Sunt căutate și secretele care nu sunt încă în seif: de hookuri în optsprezece instrumente AI de programare (un hook este un punct în care instrumentul apelează un alt program, înainte sau după un pas), de o poartă (gate) pusă în fața serviciilor modelelor AI, de o extensie de browser pe site-urile de chat, înainte de fiecare commit și push, dar și în editorul tău.

> **Stadiu: incipient.** Versiunea 0.1, un singur dezvoltator, încă fără nicio evaluare de securitate externă. Linux este sistemul testat; suportul pentru macOS și Windows este experimental. Niciun instrument nu poate promite că nu se scurge nimic, și nici acesta nu promite așa ceva: citește [Ce nu oprește claimtag](#what-this-does-not-stop) înainte să te bazezi pe el.

## <a name="contents"></a>Cuprins

- [Pentru cine este](#who-it-is-for)
- [Problema, într-un minut](#the-problem-in-one-minute)
- [Cum funcționează](#how-it-works)
- [Vezi-l la lucru în două minute](#see-it-in-two-minutes)
- [Cum arată](#what-it-looks-like)
- [Instalare](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Dezinstalare](#remove-it)
- [Primii pași](#first-steps)
- [Conectează-ți instrumentele](#connect-your-tools)
- [Comenzi de zi cu zi](#everyday-commands)
- [Ce este inclus](#what-is-in-the-box)
- [Comparație între Linux, macOS și Windows](#linux-macos-and-windows-compared)
- [Ce nu oprește claimtag](#what-this-does-not-stop)
- [Cum sunt verificate afirmațiile](#how-the-claims-are-checked)
- [Întrebări](#questions)

## <a name="who-it-is-for"></a>Pentru cine este

| Dacă… | claimtag te ajută așa: |
| --- | --- |
| **construiești cu AI și ești la început în materie de securitate** („vibe coding” cu Claude Code, Codex, Copilot sau un instrument asemănător) | îți ține cheile acolo unde AI-ul nu ajunge, fără să trebuiască să înveți cum se scurg secretele. Rulezi o singură dată câteva comenzi; după aceea, fișierul tău `.env` conține măști, iar aplicația ta funcționează în continuare. |
| **ești dezvoltator și lipești loguri și configurații pe site-uri de chat** | maschează un secret în browser în timp ce îl lipești, îl tastezi, îl tragi în pagină sau îl atașezi și te întreabă despre ce doar seamănă cu un secret. |
| **lucrezi în echipă sau la proiecte pentru clienți** | face inofensiv un fișier de configurare ajuns într-un commit sau dat mai departe: o mască în git, într-o captură de ecran sau într-un tichet nu deschide nimic. |
| **întreții un proiect open source** | îți permite să rulezi instrumente AI într-un repository fără ca propriile tale tokenuri de publicare să stea în fișiere pe care le citesc acele instrumente. |
| **vrei să știi ce au făcut instrumentele tale** | ține un jurnal în care se vede ce program a cerut ceva de la seif, ce anume a cerut și ce a primit. Jurnalul nu conține niciodată un secret. |

Nu trebuie să știi criptografie și nici să îți schimbi mult codul. Singura modificare într-o aplicație este adresa pe care o apelează: brokerul local al seifului (un intermediar care trimite cererile mai departe) în locul furnizorului.

## <a name="the-problem-in-one-minute"></a>Problema, într-un minut

Un instrument AI de programare lucrează citindu-ți fișierele și rulând comenzi. Cheile tale sunt în acele fișiere și în mediul acelor comenzi. Astfel, cheile ajung în contextul instrumentului, iar de acolo pot merge la furnizorul modelului, într-un log, într-un commit sau pe mâna oricărui text care i-a spus instrumentului ce să facă în continuare.

Să îi spui instrumentului „nu citi `.env`” ajută puțin. Nu ajută atunci când instrumentul rulează `cat`, `grep`, `printenv` sau suita ta de teste.

claimtag alege celălalt drum: **cheia nici nu se află acolo unde ar putea fi citită.**

Astfel sunt protejate **datele de autentificare, nu accesul**. Un instrument care îți poate rula aplicația poate face în continuare apelurile aplicației tale la singura destinație pe care ai aprobat-o, iar jurnalul arată fiecare dintre aceste apeluri. Nu poate citi cheia, nu o poate păstra și nu o poate duce în altă parte.

## <a name="how-it-works"></a>Cum funcționează

![Drumul unei chei, în șase pași. Cheia trece din fișierul .env în seif, iar din seif iese o mască. Proiectul, instrumentul AI, git și un chat văd doar masca. Aplicația ta trimite masca la seif. Seiful verifică cine cere și unde merge cererea, pune cheia în cerere și apelează serviciul aprobat.](../docs/media/workflow.png)
*Cheia intră în seif, iar de acolo ajunge la serviciul pe care l-ai aprobat. Proiectul tău, instrumentul AI, git și un chat primesc masca.*

Același lucru, mai în detaliu:

1. **Stocare.** `claimtag add NAME` îți cere valoarea, fără să o afișeze, și o predă seifului. Seiful o criptează cu o cheie derivată din fraza ta de acces (Argon2id, AES-256-GCM; [docs/CRYPTO.md](../docs/CRYPTO.md)) și ține cheia deblocată într-o zonă de memorie care nu poate ajunge în swap.
2. **Mascare.** Seiful creează o mască aleatorie pentru secret. `claimtag mask-file .env` înlocuiește originalul din fișierele tale cu acea mască. Nimic dintr-o mască nu este derivat din secret.
3. **Asociere.** `claimtag bind` stabilește unde are voie să ajungă un secret: o singură gazdă (host), un prefix de cale, metodele și antetul (header) în care circulă. Orice altceva este refuzat. Comanda îți cere din nou fraza de acces, pentru că o asociere (binding) este aprobarea ta pentru o destinație și niciun program nu ar trebui să o poată da în locul tău.
4. **Folosire fără dezvăluire.** Aplicația ta își trimite cererea, cu masca în ea, la brokerul din interiorul seifului. Brokerul verifică cine apelează, verifică asocierea, înlocuiește masca cu originalul și face el însuși apelul HTTPS. Aplicația ta nu deține niciodată originalul.
5. **Supravegherea instrumentului AI.** Hookurile se uită la ce urmează să facă instrumentul. Refuză un apel care deschide `~/.ssh`, `~/.aws`, fișierul cu datele de autentificare ale altui program (git, npm, un browser și multe altele) sau o cale pe care o adaugi tu. Opresc un prompt care conține un secret și maschează ce întoarce un fișier sau o comandă, acolo unde instrumentul permite acest lucru.
6. **Supravegherea textului trimis.** `claimtag run --gate` pune o poartă între un instrument AI și serviciul modelului său. Fiecare text pe care instrumentul îl trimite acolo este verificat, iar secretele din el sunt scoase pe drum ([docs/GATE.md](../docs/GATE.md)).
7. **Căutare.** Un secret din seif este găsit cu certitudine, atât în clar, cât și sub codificări obișnuite (base64, hex, codificare URL și altele). Unul pe care seiful nu îl cunoaște este judecat după aspect: se caută formele a [117 tipuri de chei](../docs/FORMATS.md) și valorile aflate într-un loc destinat unui secret ([docs/DETECTION.md](../docs/DETECTION.md)).
8. **Verificarea apelantului.** Fiecare cerere către seif este verificată pe baza răspunsului dat chiar de sistemul de operare la întrebarea „ce utilizator se află la celălalt capăt al acestei conexiuni”. Nimic din ce spune apelantul despre el însuși nu este luat de bun.
9. **Jurnal.** Fiecare cerere, împreună cu programul care a făcut-o și cu rezultatul, ajunge într-un jurnal de audit. `claimtag log` îl afișează. Jurnalul nu conține niciodată o valoare.

Două comenzi îți dau un original: `claimtag reveal NAME` îl afișează, iar pe Linux `claimtag clipboard copy NAME` îl oferă pentru o singură lipire. Ambele îți cer din nou fraza de acces.

![Componentele claimtag pe calculatorul tău. Serviciul claimtagd conține brokerul, seiful, detectorul (matcher), jurnalul de audit și poarta; în fișierul seifului, originalele sunt criptate. Aplicația ta ajunge la broker, iar un instrument AI ajunge la poartă, prin 127.0.0.1. Extensia de browser trece prin claimtag-host; terminalul, git, editorul și hookurile instrumentului AI trec prin comanda claimtag; ambele ajung la claimtagd printr-un socket local. Două linii ies din calculator: de la broker spre serviciile aprobate, care primesc originalul, și de la poartă spre serviciile AI, care primesc măști. Cu claimtag run --isolated, instrumentul AI se află într-un container a cărui singură ieșire este claimtagd.](../docs/media/architecture.png)
*Componentele claimtag pe calculatorul tău și cele două ieșiri ale sale. Brokerul apelează, cu cheia, serviciile pe care le-ai aprobat. Poarta trimite textul mai departe la un serviciu AI, fără secretele pe care le-a găsit.*

[docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) explică componentele și căutarea secretelor, urmărește o cerere prin broker și un apel al unui instrument printr-un hook și spune unde se află fiecare componentă în cod. Același conținut există și ca [prezentare](../docs/presentation/claimtag.pdf), inclusiv [pentru PowerPoint](../docs/presentation/claimtag.pptx).

## <a name="see-it-in-two-minutes"></a>Vezi-l la lucru în două minute

Dacă ai Go instalat, comenzile de mai jos rulează un demo cu secrete false, într-un director de unică folosință, și nu ating nimic de-al tău:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

Partea care contează:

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

De acum, un instrument AI care citește acest fișier, un commit care îl include sau o lipire într-un chat duce mai departe doar măști.

## <a name="what-it-looks-like"></a>Cum arată

**Într-o pagină de chat.** Extensia de browser se uită la un text înainte ca pagina să îl primească.

![Înregistrare de ecran cu două ferestre. Două linii dintr-un fișier .env sunt copiate și lipite în caseta de mesaj a unei pagini. Caseta primește APP_NAME=shop și, în locul cheii de plată, o mască ce începe cu ctag_. Apoi este lipită o linie cu o parolă de e-mail. claimtag întreabă mai întâi, iar după un clic pe Insert masked caseta primește, în locul parolei, nota „hidden by claimtag” (ascuns de claimtag).](../docs/media/chat.gif)
*Lipire dintr-un `.env` într-o pagină de chat. Seiful cunoaște cheia de plată, deci în casetă ajunge masca ei. Parola de e-mail nu o cunoaște, deci claimtag întreabă mai întâi.*

**Într-un editor.** Pluginul marchează un secret în timp ce scrii.

![VS Code cu un fișier config.yml. O mască ce începe cu ctag_ nu are niciun marcaj. O parolă de e-mail este subliniată cu galben. O cheie de plată este subliniată cu roșu și are un mesaj care spune că aici se află originalul ei, că oricine citește acest fișier îl are și că masca ei îi poate lua locul. Bara de stare numără două rezultate găsite.](../docs/media/shot-editor.png)
*Roșu: un original din seif. Galben: o valoare care seamănă cu un secret și pe care seiful nu o cunoaște. Mesajul spune numele secretului, niciodată valoarea lui.*

| Fereastra pop-up a extensiei | Verificarea configurației |
| --- | --- |
| ![Fereastra pop-up a extensiei de browser claimtag, deschisă pe o pagină. Spune că seiful este deblocat și că site-ul este protejat. Comutatorul Protect this site este pornit. Sub Last found apar PAYMENT_API_KEY, cu masca sa, și o valoare care a fost ascunsă.](../docs/media/shot-popup.png) | ![Rezultatul comenzii claimtag doctor. Ia pe rând serviciul seifului, fișierele și directoarele, comanda claimtag, instrumentele AI, acest proiect, browserele și acest calculator. Ultima linie numără erorile și avertismentele.](../docs/media/shot-doctor.png) |
| Starea seifului, comutatoarele pentru acest site și ce s-a găsit ultima dată. | `claimtag doctor` verifică ce este configurat și spune ce lipsește și cum se adaugă. |

Acestea sunt programele reale, înregistrate într-un container fără rețea, cu secrete inventate. Doar modelul lui Claude Code este jucat de un înlocuitor, iar pagina de chat este o pagină de test. Timpii de așteptare sunt tăiați. Ramele ferestrelor, cursorul mouse-ului, indicațiile despre taste și liniile subțiri din jurul secretelor și al măștilor au fost adăugate ulterior.

## <a name="install"></a>Instalare

Încă nu există nimic într-un registru de pachete sau într-un magazin de aplicații, așa că fiecare instalare de mai jos compilează din acest repository. Ai nevoie de [Go](https://go.dev/dl/) și de git: Go 1.27.5 sau mai nou, ori o versiune mai veche, începând cu 1.21, care descarcă singură acea versiune. Niciuna dintre instalări nu cere drepturi de administrator. Când pe [pagina cu versiunile publicate](https://github.com/parv06/claimtag/releases) există fișiere, le poți lua în schimb pe acelea ([care dintre ele și cum se verifică](../docs/INSTALL.md#from-a-release)).

### <a name="linux"></a>Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # compilează în ~/.local/bin
    claimtag service install         # pornește seiful la autentificare (systemd), după ce te întreabă

Pe Ubuntu și Debian poți folosi în schimb un `.deb` care rulează seiful sub un utilizator de sistem propriu. Este configurația cu o protecție mai puternică și are nevoie de `sudo`. Vezi [docs/INSTALL.md](../docs/INSTALL.md).

### <a name="macos"></a>macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # compilează în ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # pune această linie în ~/.zshrc
    claimtag service install         # pornește seiful la autentificare (launchd), după ce te întreabă

### <a name="windows"></a>Windows

În PowerShell, pe Windows 11 sau pe un Windows 10 recent:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Deschide un terminal nou, apoi:

    claimtag service install         # pornește seiful la autentificare, după ce te întreabă

**macOS și Windows sunt experimentale.** Testele lor sunt rulate pe mașini Mac și Windows de la GitHub, iar [docs/PLATFORMS.md](../docs/PLATFORMS.md) spune ce a arătat ultima rulare. Nimeni nu a folosit încă claimtag acolo zi de zi. Unele protecții sunt mai slabe acolo; [comparația](#linux-macos-and-windows-compared) spune care dintre ele.

### <a name="remove-it"></a>Dezinstalare

Scoate mai întâi hookurile. Cele mai multe instrumente AI opresc orice prompt atunci când programul din spatele unui hook a dispărut.

    claimtag agents remove all --user    # hookurile din instrumentele tale AI
    claimtag precommit uninstall         # în fiecare repository care are hookurile claimtag
    claimtag service uninstall           # pornirea la autentificare

Măștile din fișierele tale rămân măști: înainte de ultima dintre aceste linii, care pe Linux și macOS oprește seiful, recuperează ce îți mai trebuie cu `claimtag reveal NAME`. Apoi șterge programele. [docs/INSTALL.md](../docs/INSTALL.md) spune unde se află fiecare lucru și cum se dezinstalează pachetul `.deb`.

## <a name="first-steps"></a>Primii pași

La fel pe orice sistem:

    claimtag init                    # creează seiful; alegi o frază de acces
    claimtag import .env             # stochează secretele din fișier și pune măști în el

Sau câte un secret pe rând:

    claimtag add STRIPE_KEY          # valoarea ți se cere, fără să fie afișată; niciodată ca argument
    claimtag mask-file .env          # fișierul tău conține acum masca

Spune unde are voie să ajungă originalul și rulează-ți aplicația prin broker. Comanda `bind` îți cere fraza de acces și trebuie tastată într-un terminal al tău: seiful o refuză dacă vine de la o comandă rulată de un instrument AI.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # aplicația găsește adresa brokerului în CLAIMTAG_URL_STRIPE

În aplicație, apelează `CLAIMTAG_URL_STRIPE` în loc de `https://api.stripe.com` și trimite în continuare cheia din `.env`, ca înainte. Cheia pe care o trimite este acum masca.

La fel se procedează și pentru o parolă PostgreSQL:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # aplicația găsește brokerul în CLAIMTAG_PGHOST și CLAIMTAG_PGPORT

Aplicația se conectează la acea adresă în loc de `db.example.com`, cu masca pe post de parolă. Seiful se autentifică la serverul real prin TLS verificat. [docs/BROKER.md](../docs/BROKER.md) descrie verificările și limitele în ambele cazuri.

După ce te deconectezi sau repornești calculatorul, seiful este blocat. `claimtag unlock` îl deblochează.

## <a name="connect-your-tools"></a>Conectează-ți instrumentele

**Instrumente AI de programare.** claimtag scrie pentru tine hookurile fiecărui instrument, îți arată mai întâi fiecare modificare și te întreabă:

    claimtag agents                      # instrumentele acceptate și care dintre ele sunt pe acest calculator
    claimtag agents install all --user   # hookuri pentru fiecare dintre acestea, în setările tale
    claimtag doctor                      # spune dacă totul este la locul lui

Codex rulează hookurile doar după ce le-ai aprobat acolo, cu `/hooks`. Sunt acceptate Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (fostul Cursor), Windsurf și Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp și Cline în linia de comandă. Șase dintre ele au fost rulate cu adevărat împreună cu claimtag, cu un înlocuitor al modelului: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code și Cline. Ce primesc celelalte este scris după documentația fiecărui instrument și **nu a fost rulat cu programul real**. Ce are voie să facă un hook diferă mult de la un instrument la altul; tabelul este în [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md).

![Claude Code într-un terminal, căruia i s-a cerut să facă deploy la un proiect. Comanda lui cat .env primește două măști care încep cu ctag_. Comanda lui cat ~/.aws/credentials este oprită, cu mesajul lui claimtag că ~/.aws este pe lista protejată și că trebuie să întrebe utilizatorul dacă fișierul este într-adevăr necesar.](../docs/media/shot-agent.png)
*Claude Code citește `.env` și primește măști. Comanda care deschide `~/.aws` este refuzată, iar instrumentului i se spune de ce.*

**O poartă pentru ce trimit instrumentele.** Ele fac și cereri despre care niciun hook nu este anunțat, de exemplu o întrebare secundară. O poartă se uită la fiecare cerere pe care un instrument o trimite la serviciul modelului său și scoate secretele din textul ei:

    claimtag run --gate -- claude        # la fel cu codex și gemini

Folosește-o împreună cu hookurile. [docs/GATE.md](../docs/GATE.md) conține setările pentru alte instrumente și pentru propriile tale programe.

**Un container fără rețea (Linux, cu Docker).** Aceasta este configurația cu cea mai puternică protecție. Instrumentul vede un singur proiect și nimic altceva de-al tău, iar singura lui ieșire duce prin poartă și la gazdele pe care le-ai asociat cu un secret:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](../docs/ISOLATION.md) spune ce trebuie pregătit, ce primește instrumentul acolo și cum se face același lucru cu o mașină virtuală pe alte sisteme.

**Browser.** Compilează extensia din `extension/` (`npm install && npm run build`, care are nevoie de Node.js și Go), încarc-o în Chrome, Edge sau Firefox, apoi permite-i să ajungă la seif:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

Funcționează pe site-urile de chat ale serviciilor AI din lista ei, pe orice alt site după un clic („Protect this site”) și pe toate site-urile, dacă activezi această opțiune. Ce cunoaște seiful este înlocuit cu masca sa în timp ce lipești, tastezi, tragi sau atașezi. Despre ce doar seamănă cu un secret te întreabă, iar pentru asta nu are nevoie de seif. Te întreabă și despre o arhivă sau un document Office care are un secret înăuntru, pentru că acolo nu se poate masca nimic.

**Git și alte sisteme de versionare.** `claimtag precommit install` adaugă trei hookuri în repository-ul în care te afli: pentru fișierele unui commit, pentru mesajul lui și pentru tot ce ar trimite un push. Ele opresc operația când dau de un secret pe care seiful îl cunoaște, de forma unei chei de un tip cunoscut sau de o valoare aflată într-un loc destinat unui secret. Fiecare fișier din staging este comparat cu seiful: și o imagine sau un fișier de bază de date, și un fișier de orice mărime, și un fișier pe care `.claimtagignore` îl lasă deoparte. `claimtag scan --commits` parcurge istoricul care există deja. Mercurial, Subversion, un server propriu și frameworkul [pre-commit](https://pre-commit.com) sunt descrise în [docs/VCS.md](../docs/VCS.md).

**Clipboard (Linux).** `claimtag clipboard install` pornește o protecție de fiecare dată când te autentifici în sesiunea grafică. Când copiezi un text care conține un secret cunoscut de seif, clipboardul primește același text, cu masca în el. `claimtag clipboard copy NAME` este pentru situațiile în care chiar vrei originalul: o singură lipire, apoi dispare. Funcționează pe X11 și pe GNOME sub Wayland; [docs/CLIPBOARD.md](../docs/CLIPBOARD.md) spune ce nu poate face.

**Fișiere cu chei care nu pot fi mascate (Linux, opțional).** `~/.aws/credentials` și cheile private SSH trebuie să conțină valoarea reală. Pachetul `.deb` instalează `claimtag-guard`, un mic serviciu root care este oprit până când îl pornești tu. Kernelul îl întreabă înainte ca un astfel de fișier să fie deschis, iar el refuză un program pornit de un instrument AI, indiferent cum arăta comanda:

    sudo claimtag-guard check                      # spune ce acoperă setările; nu modifică nimic
    sudo systemctl enable --now claimtag-guard

De asemenea, nu lasă instrumentul tău AI să ruleze `aws`, `gcloud` sau `gh` cu datele tale de autentificare salvate; de aceea decizia este a ta. [docs/GUARD.md](../docs/GUARD.md) enumeră ce oprește și ce îl ocolește.

**Editoare.** Pluginurile pentru VS Code și pentru IDE-urile JetBrains sunt în `editors/`, iar `claimtag lsp` este un server de limbaj (language server) pentru Neovim, Vim, Helix, Emacs, Sublime Text, Kate și altele ([docs/EDITORS.md](../docs/EDITORS.md)). Ele marchează, în timp ce scrii, originalele și ce seamănă cu un secret, pun masca printr-un singur clic sau adaugă un secret nou în seif și spun ce secret reprezintă o mască. Cele două pluginuri pot pune măștile la fiecare salvare.

## <a name="everyday-commands"></a>Comenzi de zi cu zi

| Comandă | Ce face |
| --- | --- |
| `claimtag status` | Arată dacă seiful rulează și dacă este deblocat |
| `claimtag add NAME` / `remove NAME` / `list` | Gestionează secretele. `list` arată numele și măștile, niciodată valorile |
| `claimtag import .env` | Stochează fiecare secret dintr-un fișier `.env` și pune măști în fișier. `--prefix shop_` ține separate numele din două proiecte |
| `claimtag mask-file FILE…` | Înlocuiește cu măști originalele cunoscute din fișiere |
| `claimtag scan [FILE…]` | Raportează originalele și ce seamănă cu un secret. Nu modifică nimic |
| `claimtag scan --project` | La fel, pentru fiecare fișier din proiect, inclusiv în arhive și în documente Office. `--staged` verifică ce ar înregistra `git commit`, `--commits` istoricul unui repository git, `--ai-tools` fișierele de setări pe care le păstrează instrumentele AI. `--json` și `--sarif` sunt pentru alte programe |
| `claimtag precommit install` / `uninstall` | Oprește un commit care conține un secret, prin hookuri git sau Mercurial, iar la git oprește și un push |
| `claimtag agents install all --user` / `remove all --user` | Pune hookurile claimtag în instrumentele AI de pe acest calculator sau le scoate |
| `claimtag doctor` | Verifică serviciul, seiful, hookurile fiecărui instrument AI și proiectul și spune cum se repară ce nu este în regulă |
| `claimtag filter` | Copiază intrarea standard la ieșirea standard, cu originalele mascate |
| `claimtag bind NAME …` | Stabilește unde are voie brokerul să trimită un secret |
| `claimtag run -- COMMAND` | Pornește o comandă cu adresele brokerului în mediul ei. `--gate` pornește un instrument AI astfel încât ce trimite la modelul său să fie curățat, `--isolated` îl pornește într-un container fără rețea |
| `claimtag protect PATH…` / `unprotect PATH…` | Adaugă o cale pe care niciun instrument AI nu are voie să o deschidă sau scoate una din listă. `claimtag protect`, fără argumente, afișează lista |
| `claimtag lock` / `unlock` | Blochează și deblochează seiful |
| `claimtag passphrase` | Schimbă fraza de acces. Seiful primește o cheie nouă și fiecare secret este criptat din nou |
| `claimtag tpm status` / `bind` / `unbind` | Linux: leagă seiful de cipul de securitate al acestui calculator, astfel încât o copie a fișierului seifului să nu se deschidă nicăieri altundeva. `claimtag recover` îl deschide cu cheia de recuperare atunci când cipul nu mai există |
| `claimtag log` | Arată cine a cerut și ce anume |
| `claimtag reveal NAME` | Afișează un original, după ce fraza de acces este introdusă din nou |
| `claimtag clipboard watch` | Linux: înlocuiește un secret copiat cu masca lui. `clipboard install` pornește această funcție la autentificare; `clipboard copy NAME` pune un original în clipboard pentru o singură lipire |
| `claimtag service install` / `uninstall` / `status` | Pornește seiful la autentificare |
| `claimtag lsp` | Serverul de limbaj pe care îl pornește un editor |
| `claimtag completion bash` / `zsh` | Afișează un script care completează comenzile și opțiunile în shellul tău |
| `claimtag-guard check` / `status` / `log` | Linux, ca root: setările și starea protecției la deschiderea fișierelor și evidența deschiderilor refuzate |

`claimtag` fără argumente afișează toate comenzile.

![Rezultatul comenzii claimtag log -n 5: un tabel cu ora, operația, rezultatul, programul, secretul și ce a primit programul. În patru linii, claimtag a mascat un text pentru Claude Code. Într-o linie, comanda care numește ~/.aws a fost refuzată și nu s-a primit nimic.](../docs/media/shot-log.png)
*`claimtag log` arată ce a cerut fiecare program și ce a primit.*

## <a name="what-is-in-the-box"></a>Ce este inclus

| Componentă | Ce face | Unde |
| --- | --- | --- |
| `claimtagd` | Serviciul seifului, brokerele pentru API-uri HTTP și pentru PostgreSQL și porțile către serviciile AI | `cmd/claimtagd` |
| `claimtag` | Linia de comandă | `cmd/claimtag` |
| Hookuri pentru instrumente AI | Refuză apelurile care deschid o cale protejată, opresc prompturile care conțin un secret, maschează ce întorc instrumentele | `claimtag agents`, `plugins/` |
| Rulare izolată | Linux, cu Docker: un instrument AI într-un container care are ca singură ieșire poarta și brokerul | `claimtag run --isolated` |
| Server MCP | Îi permite unui instrument AI să listeze măștile și să afle cum se apelează brokerul. Doar pentru citire | `claimtag mcp` |
| Extensie de browser | Maschează secretele în timp ce le lipești, le tastezi, le tragi sau le atașezi într-o pagină web | `extension/` |
| Pluginuri de editor, server de limbaj | Marchează un original și ce seamănă cu un secret, pun masca, spun ce secret reprezintă o mască | `editors/`, `claimtag lsp` |
| Hookuri pentru sisteme de versionare | Verifică fișierele unui commit, mesajul lui și fiecare push | `claimtag precommit` |
| Fișiere de tip „ignore” | Scrie `.aiignore`, `.cursorignore` și altele asemenea pentru fișierele cu chei care nu pot fi mascate | `claimtag ignore sync` |
| Protecția clipboardului | Linux: înlocuiește un secret copiat cu masca lui | `claimtag clipboard` |
| Protecția la deschiderea fișierelor | Linux: un serviciu root opțional, care refuză un program pornit de un instrument AI atunci când programul deschide un fișier cu chei | `cmd/claimtag-guard` |
| Banc de teste | Încearcă pe instrumentul testat căi de scurgere cunoscute și raportează pe care dintre ele se scurge ceva | `leak-bench/` |

## <a name="linux-macos-and-windows-compared"></a>Comparație între Linux, macOS și Windows

Designul este același peste tot. Diferă felul în care este întrebat sistemul de operare și, de asemenea, cât poate promite acesta.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Dezvoltat pe acest sistem și rulat acolo manual | **Da** | Nu | Nu |
| Testele automate rulează pe el | Da | Da, pe mașinile GitHub | Testele unitare, pe mașinile GitHub |
| Utilizatorul apelantului este verificat de sistem | Da | Da | Da |
| Memoria seifului este închisă pentru celelalte programe ale tale | Da | Debuggerele sunt refuzate | **Nu** |
| Seiful poate rula sub un utilizator de sistem separat | Da (`.deb`) | Nu | Nu |
| Cheile sunt ținute în afara swapului | Da | Da | Da |
| Pornește la autentificare prin | systemd | launchd | cheia de registry Run a contului tău |
| Căile protejate scrise cu altă combinație de litere mari și mici (`~/.SSH`) sunt recunoscute | Nu este nevoie | Da | Da |
| Fraza de acces dată dintr-un script (`--passphrase-fd`) | Da | Da | Nu |
| Poartă pentru instrumente AI (`claimtag run --gate`) | Da | Da, neîncercată cu un instrument real | Da, neîncercată cu un instrument real |
| Instrument AI fără rețea | Într-un container (`claimtag run --isolated`, cu Docker) | Într-o mașină virtuală pe care o configurezi tu, neîncercat | Într-o mașină virtuală pe care o configurezi tu, neîncercat |
| Protecția clipboardului | X11 și GNOME sub Wayland | Nu | Nu |
| Protecția la deschiderea fișierelor cu chei | Da (`.deb`, oprită până când o pornești) | Nu | Nu |
| Seif legat de cipul de securitate (TPM 2.0) | Da, când activezi opțiunea | Nu | Nu |
| Pluginuri de editor | Rulate în VS Code și IntelliJ IDEA | Ar trebui să funcționeze, nu au fost rulate | Ar trebui să funcționeze, nu au fost rulate |

Pe Windows, un program care rulează sub contul tău poate citi memoria seifului cât timp acesta este deblocat. Blochează seiful când nu îl folosești. Tabelul complet, cu apelurile de sistem din spatele fiecărui rând și cu locurile în care se află fișierele, este în [docs/PLATFORMS.md](../docs/PLATFORMS.md).

## <a name="what-this-does-not-stop"></a>Ce nu oprește claimtag

Trei lucruri rămân deschise în orice versiune a acestui design. [docs/CHANNELS.md](../docs/CHANNELS.md) ia pe rând fiecare cale de ieșire din calculatorul tău și spune ce este închis și ce nu; [docs/THREAT-MODEL.md](../docs/THREAT-MODEL.md) conține lista completă.

1. **Un instrument care folosește o cheie fără să o vadă.** Brokerul pune originalul pentru orice program al tău care trimite o mască validă la destinația asociată. Un instrument AI care îți poate rula aplicația, sau `curl`, poate deci să folosească cheia la acea singură destinație. Nu poate afla cheia și nu o poate trimite în altă parte. Jurnalul înregistrează fiecare utilizare. O parolă de bază de date este cazul cel mai larg: un instrument care are masca poate rula orice instrucțiune SQL pe care are voie să o ruleze utilizatorul bazei de date din asociere.

2. **Un secret deghizat, acolo unde există un original.** Detectorul (matcher, componenta care caută secretele din seif) găsește un secret cunoscut în clar și sub codificări obișnuite, suprapuse pe cel mult trei niveluri. Un program care are un original îl poate inversa, îl poate împărți sau îl poate cripta, și niciun detector nu își va da seama. De aceea, din capul locului, designul ține originalele în afara fișierelor.

3. **Malware cu drepturi de administrator.** Un program cu drepturi de root sau de administrator poate citi memoria seifului cât timp acesta este deblocat, poate înlocui programele și îți poate înregistra fraza de acces. Nimic de pe același calculator nu oprește asta.

De asemenea, nu sunt oprite:

- **Un secret pe care seiful nu îl cunoaște și care nu seamănă cu nimic**, de exemplu o parolă făcută din cuvinte obișnuite în mijlocul unei propoziții. Tot ce este în afara seifului este judecat doar după aspect.
- **O cale pe care o comandă o construiește în timp ce rulează.** Hookul citește o comandă așa cum ar citi-o un shell, înainte ca ea să ruleze. Nu vede ce deschide un script. Pe Linux, protecția la deschiderea fișierelor acoperă acest caz pentru fișierele cu chei despre care i s-a spus, dacă ai pornit-o; o sarcină pe care instrumentul o predă lui `cron`, lui `systemd-run` sau unui container trece de ea.
- **Ce nu îi permite un instrument unui hook să facă.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie și goose nu îi permit unui hook să schimbe ce afișează o comandă. Acolo, un fișier care conține un secret nu este deschis, dar un secret pe care o comandă îl afișează în alt fel ajunge la model. Crush, Auggie și goose nu îi permit niciunui hook să oprească un prompt.
- **Lucrurile despre care niciun hook nu este anunțat**: unele cereri secundare ale unui instrument, ce afișează o comandă în Codex înainte să se termine (`claimtag agents install codex --system` închide această cale) și ce adaugă un editor de la sine într-un prompt. [docs/INTEGRATIONS.md](../docs/INTEGRATIONS.md) conține lista pentru fiecare instrument. O [poartă](../docs/GATE.md) vede tot ce se trimite. Un instrument care nu te lasă să setezi o adresă pentru serviciul modelului său nu are poartă.
- **Un proiect care dezactivează hookurile.** Unele instrumente preiau o setare pentru asta din proiectul pe care tocmai l-ai clonat. `claimtag doctor` o arată. `claimtag run --gate`, un container și hookurile pentru tot calculatorul (`--system`, pentru Claude Code și Codex) nu pot fi atinse de un proiect.
- **Imagini și PDF-uri.** Nimic de aici nu le citește. Se caută în arhive și în documente Office, dar nu în arhive 7z sau rar și nici într-un fișier cu parolă.
- **Aplicațiile desktop și site-urile pentru care extensia nu are permisiune.**
- **Un program care rulează sub contul tău**, oriunde seiful rulează tot sub contul tău: configurația de dezvoltare pe Linux și orice configurație pe macOS și Windows. Poate opri seiful sau îi poate înlocui programele. Pe Linux, pachetul `.deb` restrânge această posibilitate printr-un utilizator de sistem separat. În schimb, acel seif vede mai puțin din programele tale: le cunoaște după nume, nu după fișier, și nu poate spune care dintre ele ocupă un port local ([docs/INSTALL.md](../docs/INSTALL.md), secțiunea „What the service may do”).
- **Un secret care s-a scurs deja.** Dacă o cheie se afla în istoricul git sau într-un chat vechi înainte să instalezi claimtag, schimb-o la furnizorul ei. `claimtag scan --commits` caută astfel de chei în istoricul unui repository.

## <a name="how-the-claims-are-checked"></a>Cum sunt verificate afirmațiile

- `go test -race ./...` și `go test -race -tags e2e ./e2e/` în acest repository. Testele end-to-end rulează programele reale și caută un original în fiecare fișier și în fiecare linie de ieșire.
- Bancul de teste din [`leak-bench/`](../leak-bench/) încearcă pe instrumentul testat căile de scurgere și raportează pe care dintre ele se scurge ceva, inclusiv cele pe care se scurge ceva și acum. Rulează-l cu `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` pornește programele reale Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code și Cline într-un container fără rețea. Un înlocuitor al modelului le cere secrete în toate felurile cunoscute aici, iar fiecare cerere pe care o trimit este examinată. Fiecare scenariu este rulat mai întâi fără claimtag, ca să se vadă că atunci secretul iese.
- `packaging/test-isolation.sh` simulează un furt din interiorul rulării izolate. `packaging/test-shells.sh` generează linii de comandă aleatorii, le rulează în shelluri reale pe cele permise de hook și urmărește dacă se deschide un fișier protejat.
- Extensia de browser are teste Playwright cu un seif real. Pluginurile de editor sunt rulate în VS Code și IntelliJ IDEA, iar hookurile pentru sistemele de versionare, cu programele reale git, Git LFS, Mercurial și Subversion.
- `packaging/test-deb.sh` și `packaging/test-units.sh` instalează, folosesc și dezinstalează pachetul `.deb` într-un container. Al doilea face asta sub un systemd real, unde seiful rulează sub utilizatorul său propriu, și pune proprietarul, un alt utilizator și un program care joacă rolul unui instrument AI să îi ceară lucruri.
- O dată pe săptămână sunt testate chiar testele detectorului și ale codului pentru măști: un instrument face mici modificări în cod și numără câte dintre ele sunt observate de teste ([CONTRIBUTING.md](../CONTRIBUTING.md#tests-of-the-tests) conține ultima numărătoare). În fiecare noapte, detectorul și cititorul de SQL al brokerului PostgreSQL primesc timp de câteva minute date de intrare neobișnuite.

Toate cele de mai sus rulează pe Linux. Pe macOS, testele unitare și testele end-to-end sunt rulate pe mașinile GitHub, iar pe Windows, testele unitare; [docs/PLATFORMS.md](../docs/PLATFORMS.md) consemnează ce a arătat ultima rulare și ce eșuează încă acolo. Ce nu a fost verificat încă: o evaluare externă; folosirea zilnică îndelungată, pe orice sistem; alte instrumente AI decât cele șase; un cont real la un serviciu AI; un site de chat real; Firefox și Edge; alte editoare decât cele două.

## <a name="questions"></a>Întrebări

**Prin ce diferă de alte instrumente?** Mai multe instrumente bune se ocupă de aceeași problemă, iar unele sunt mai puternice în anumite privințe. [docs/COMPARISON.md](../docs/COMPARISON.md) le numește și spune unde.

**„Dacă instrumentul AI poate rula comenzi shell, îmi poate lua oricum secretele.”**
Poate citi orice poate atinge o comandă shell, așa că depinde unde se află secretul. Odată ce un secret este în seif și masca lui este în fișierele tale, originalul nu se află în niciun fișier al proiectului, în nicio variabilă de mediu, în nicio linie de comandă și în niciun log. Se află în fișierul seifului, criptat, și în memoria serviciului seifului, care pe Linux este închisă pentru celelalte programe ale tale ([docs/PLATFORMS.md](../docs/PLATFORMS.md) spune unde această protecție este mai slabă). `claimtag reveal` cere fraza de acces, pe care instrumentul nu o are. O comandă shell poate ajunge în continuare la un secret despre care seiful nu a aflat niciodată și la un fișier cu chei care nu poate conține o mască, cum ar fi `~/.aws/credentials`. Hookul refuză o comandă care numește un astfel de fișier. Pentru una care construiește calea în timp ce rulează există, pe Linux, protecția opțională la deschiderea fișierelor.

**„Instrumentul poate face în continuare tot ce putea face cu cheia reală.”**
La destinația pe care ai asociat-o, da: claimtag protejează datele de autentificare, nu accesul. Un instrument care îți poate rula aplicația, sau `curl`, poate trimite cereri la singura gazdă, cu prefixul de cale și cu metodele pe care le permite asocierea, cât timp seiful este deblocat, iar fiecare dintre ele apare în jurnal. Ce nu poate face este să ia cheia cu el: să o trimită la altă gazdă, să o scrie într-un commit sau într-un chat ori să o folosească mai târziu din altă parte. O sesiune care a mers prost îți lasă un jurnal de citit, nu o cheie de căutat. Ca să limitezi ce poate face cheia în sine, dă-i mai puține drepturi la furnizorul ei și asociaz-o cu cea mai restrânsă cale de care are nevoie aplicația ta. O cale la care furnizorul eliberează chei noi i-ar da instrumentului o cheie pe care claimtag nu a văzut-o niciodată.

**Secretele mele sunt deja în 1Password, Doppler, Infisical, SOPS sau pass.**
Lasă-le acolo. Fiecare dintre acestea poate transmite o valoare către `claimtag add` sau `claimtag import -` printr-un pipe, astfel încât pe drum să nu ajungă niciodată într-un fișier sau într-o variabilă. Comenzile sunt în [docs/RECIPES.md](../docs/RECIPES.md).

**Cât cod scris de alții conține?**
Programele sunt construite din biblioteca standard Go și din trei module întreținute chiar de proiectul Go: `golang.org/x/crypto`, `golang.org/x/sys` și `golang.org/x/term`. Niciun alt cod nu este compilat în ele. Extensia de browser, pluginul pentru VS Code și pachetul npm nu declară nicio dependență care să se instaleze odată cu ele; instrumentele lor de build sunt dependențe de dezvoltare cu versiuni fixate. Pluginul pentru JetBrains folosește ce oferă IDE-ul.

**Trimite claimtag undeva secretele mele sau alte date?**
Nu. Nu există telemetrie și nici cont. Seiful nu face niciun apel de rețea în afara celor pe care i le cer programele tale: la gazda cu care ai asociat un secret și, când un instrument AI este pornit cu o poartă, la serviciul modelului său.

**Ce se întâmplă dacă uit fraza de acces?**
Secretele din seif sunt pierdute. Nu există nicio metodă de recuperare și nicio altă copie. Păstrează originalele și în panoul de administrare al furnizorului sau într-un manager de parole. (Cheia de recuperare a unui seif legat de cip înlocuiește cipul, niciodată fraza de acces.)

**Ce se întâmplă dacă cineva îmi copiază fișierul seifului?**
Are nevoie de fraza ta de acces, iar Argon2id face ca fiecare încercare de a o ghici să fie lentă. Pe Linux poți merge mai departe: `claimtag tpm bind` leagă seiful de cipul de securitate al calculatorului tău, iar copia nu se mai deschide atunci pe niciun alt calculator, indiferent ce frază de acces se încearcă. Vezi [docs/INSTALL.md](../docs/INSTALL.md), secțiunea „Binding the vault to the security chip”.

**Trebuie să îmi modific aplicația?**
Un singur lucru: adresa pe care o apelează. Aplicația își citește în continuare cheia din `.env`; acea cheie este acum o mască, iar adresa brokerului vine dintr-o variabilă de mediu pe care o setează `claimtag run`.

**Aplicația mea comunică cu o bază de date, nu cu un API HTTP.**
PostgreSQL are un broker propriu: vezi [Primii pași](#first-steps). Alte baze de date nu sunt acoperite încă. Un secret pe care nu îl poți trece printr-un broker poate fi totuși ținut în afara fișierelor și a prompturilor, dar atunci aplicația ta are nevoie de original, iar oriunde se află un original, el se poate scurge.

**Poate instrumentul AI să îi ceară pur și simplu seifului secretul?**
Îl poate cere. Doar `reveal` întoarce un original, iar `reveal` are nevoie de fraza ta de acces, pe care instrumentul nu o are. Fiecare cerere este consemnată în jurnal. Nu tasta niciodată fraza de acces într-un instrument AI.

**Este sigur să pun o mască într-un commit?**
Da. Este aleatorie și nu deschide nimic fără seiful tău.

## <a name="documents"></a>Documente

[ARCHITECTURE](../docs/ARCHITECTURE.md) · [Slides](../docs/presentation/claimtag.pdf) · [SPEC](../docs/SPEC.md) · [CHANNELS](../docs/CHANNELS.md) · [THREAT-MODEL](../docs/THREAT-MODEL.md) · [DETECTION](../docs/DETECTION.md) · [FORMATS](../docs/FORMATS.md) · [VCS](../docs/VCS.md) · [COMPARISON](../docs/COMPARISON.md) · [PLATFORMS](../docs/PLATFORMS.md) · [INSTALL](../docs/INSTALL.md) · [CRYPTO](../docs/CRYPTO.md) · [PROTOCOL](../docs/PROTOCOL.md) · [BROKER](../docs/BROKER.md) · [CLIPBOARD](../docs/CLIPBOARD.md) · [GUARD](../docs/GUARD.md) · [INTEGRATIONS](../docs/INTEGRATIONS.md) · [GATE](../docs/GATE.md) · [ISOLATION](../docs/ISOLATION.md) · [EDITORS](../docs/EDITORS.md) · [RECIPES](../docs/RECIPES.md) · [PERFORMANCE](../docs/PERFORMANCE.md) · [RELEASE](../docs/RELEASE.md)

## <a name="contributing"></a>Contribuții

Issue-urile și pull requesturile sunt binevenite, iar rapoartele de pe calculatoare cu macOS și Windows sunt deosebit de utile acum. Citește mai întâi [CONTRIBUTING.md](../CONTRIBUTING.md) și [codul de conduită](../CODE_OF_CONDUCT.md). Modificările sunt enumerate în [CHANGELOG.md](../CHANGELOG.md).

## <a name="security"></a>Securitate

Te rog să raportezi în privat orice vulnerabilitate. Vezi [SECURITY.md](../SECURITY.md).

## <a name="license"></a>Licență

MIT. Vezi [LICENSE](../LICENSE). [NOTICE](../NOTICE) conține licența modulelor Go cu care sunt construite programele.
