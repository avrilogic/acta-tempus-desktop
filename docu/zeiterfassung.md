# Von Fenstern zu Buchungen

## Zeiten messen (`internal/tracker`)

Alle 2 Sekunden sieht der Tracker nach, welches Fenster vorn ist. Solange
Programm und Titel gleich bleiben, wächst ein Abschnitt; wechselt eines davon,
beginnt ein neuer. Gespeichert wird in der Tabelle `activity` in `recorder.db`,
spätestens alle 10 Sekunden, damit ein Absturz höchstens so viel kostet.

Ein Abschnitt endet,

- wenn so lange keine Eingabe kam wie unter *Pause nach* eingestellt; die Zeit
  seit der letzten Eingabe wird dann wieder abgezogen,
- bei Pause, außerhalb des Zeitplans und bei gesperrtem Bildschirm,
- wenn zwischen zwei Blicken mehr als 30 Sekunden liegen (Ruhezustand).

Titel werden bereinigt: Zähler wie `(3)` und Ladezeichen am Anfang machen aus
einem Fenster nicht viele.

**Warum nicht aus den Bildern?** Version 1 zählte Bilder mal Intervall. Bilder
entstehen aber nur, wenn sich etwas ändert: Wer eine halbe Stunde liest, hat fast
keine. In einer echten Aufnahme kamen so 0,89 statt 1,72 Stunden heraus. Für alte
Aufnahmen schätzt das Programm die Zeiten beim ersten Start einmal aus den
Abständen der Bilder (`db.Backfill`, Lücken über 5 Minuten zählen nicht).

## Blöcke bilden (`internal/blocks`)

1. Jeder Abschnitt bekommt ein Thema: die erste Regel, die passt, sonst der
   Ordner im Editor (VS Code, JetBrains und andere), sonst das Programm.
2. Nachbarn mit gleichem Thema gehören zusammen. Ein Programm ohne eigenes Thema
   (Browser, Terminal, Mail) zählt zum Thema daneben.
3. Eine Lücke ab *Neuer Block nach* trennt, kürzere Blöcke als *Kürzester Block*
   kommen zum Nachbarn.
4. Was in ActaTempus schon gebucht ist, auch der laufende Timer, wird
   ausgeschnitten. Bucht man nur einen Teil eines Blocks, bleibt deshalb der Rest
   als eigener Block stehen.

**Regeln** (*Einstellungen → Regeln für Projekte*, oder *Regel anlegen* am Block)
suchen im Fenstertitel oder im Programm und legen Projekt, Tätigkeit und
Beschreibung fest. Passen mehrere, zählt zuerst eine mit *Hat Vorrang*, dann ein
Fenstertitel vor einem Programm, dann der längere Suchtext. *Außer der Titel
enthält* nimmt einzelne Fenster aus.

**Privat, nicht buchen** ist eine Regel ohne Projekt: Diese Zeit steht nicht bei
*Noch offen*, nur ihre Summe ist zu sehen, und kein Agent erfährt davon, auch nicht
von wenigen Minuten zwischen der Arbeit. Zeit ohne Thema daneben wird nie privat.

Blöcke werden nicht gespeichert, sondern bei jedem Öffnen neu gerechnet. Nur was
ausgeblendet wurde, merkt sich das Fenster (`localStorage`); wächst ein
ausgeblendeter Block weiter, erscheint er wieder.

## Projekte vorschlagen (`internal/suggest`)

Ohne Regel vergleicht das Programm einen Block mit den Buchungen der letzten sechs
Wochen, egal woher sie kamen: Welche Fenster waren damals vorn? Alles geschieht auf
dem Rechner.

1. **Merkmale** eines Fensters sind der Ordner im Editor, Webadressen im Titel, die
   Teile des Titels, seine Wörter und das Programm (bei Browsern nicht, dort
   geschieht alles). Die Adresszeile des Browsers liest das Programm nicht.
2. **Gewicht:** Welcher Teil der Zeit mit diesem Merkmal ging an das Projekt? Es zählt
   weniger, wenn das Merkmal nur Minuten oder in einer einzigen Buchung vorkam. Zeit,
   die man nicht gebucht hat, zählt dagegen, sonst bekäme das Video am Mittag ein
   Projekt. Tage ganz ohne Buchung zählen nicht.
3. Je Fenster gilt das stärkste Merkmal, gewichtet mit seiner Dauer im Block. Was
   direkt davor und danach gebucht ist, hilft mit (bis 15 Minuten Abstand).
4. **Vorschlag** (ab 0,55 und deutlich vor dem zweiten Projekt) ist im Feld schon
   eingetragen, **Vielleicht** (ab 0,3) steht nur da und lässt sich übernehmen, sonst
   heißt der Block **Unklar**. Daneben stehen die Gründe, etwa „Ordner „shop“ (8
   Buchungen), davor dasselbe Projekt“. Die Tätigkeit kommt mit, wenn sie in früheren
   Buchungen fast immer dieselbe war.

Von selbst gebucht wird nichts. *… sichere buchen* bucht auf einen Klick alle Blöcke
mit Regel oder Vorschlag, so wie sie dastehen; was erst in den letzten fünf Minuten
endete, wartet noch, weil es wachsen kann. Vorgeschlagen werden nur Projekte, auf die
man gerade buchen kann.

Die Buchungen dafür holt das Programm einmal am Tag und beim Start (`list_entries`)
und merkt sie sich wie für den Kalender.

## Buchen (`internal/acta`)

ActaTempus hat einen MCP-Dienst (`POST /mcp`, JSON-RPC, `Authorization: Bearer
atk_…`). Benutzt werden `whoami`, `list_projects`, `get_day`, `list_entries`,
`create_entry` und `revert_change`, dazu die Werkzeuge für Uhr und Stempeluhr
([uhr-und-offline.md](uhr-und-offline.md)). Der Schlüssel braucht das Recht
„Buchen“.

- **Nicht doppelt:** Jede Buchung hat eine Kennung (`requestId`). Geht die
  Antwort verloren, schickt der nächste Klick dieselbe Kennung, und ActaTempus
  gibt die erste Antwort noch einmal. Nach einer Ablehnung (etwa einer
  Überschneidung) bekommt der nächste Versuch eine neue.
- **Zurücknehmen** geht nur für Buchungen von hier: Die Tabelle `bookings` merkt
  sich die `operationId`.
- **Ohne Verbindung** wartet die Buchung im Programm und geht hinaus, sobald
  ActaTempus erreichbar ist, mit ihren gemerkten Bildern. Der Tag zeigt so lange
  den zuletzt bekannten Stand und was noch wartet.
- **Schlüssel:** kommt aus der Anmeldung im Browser (nächster Abschnitt) oder von
  Hand und liegt in der Windows-Anmeldeinformationsverwaltung. Die Oberfläche
  bekommt ihn nie zu sehen, und er geht nur an die Adresse, zu der er gehört.
  Andere Adressen als `https` sind nur auf dem eigenen Rechner erlaubt.

## Anmelden (`internal/signin`)

Niemand soll einen Schlüssel anlegen und kopieren müssen. Das Programm öffnet
deshalb ActaTempus im Browser, die Person klickt dort auf *Erlauben*, und der
Schlüssel kommt von selbst. Es ist OAuth 2.1 mit PKCE, wie es für Programme auf dem
Rechner gedacht ist (RFC 8252):

1. `GET <Adresse>/.well-known/oauth-authorization-server` sagt, wo es weitergeht.
   Antwortet dort kein JSON, ist der Server zu alt dafür; dann bleibt der Schlüssel
   von Hand. Alle Adressen müssen zum selben Server gehören.
2. Das Programm lauscht auf einem freien Port von `127.0.0.1` (die Firewall fragt
   dabei nicht) und öffnet die Seite von ActaTempus, mit den Rechten „read describe
   book clock“ und dem Namen des Rechners.
3. Der Browser kommt mit einem Code auf diesen Port zurück. Er zählt nur mit dem
   richtigen `state`; jede andere Anfrage wird abgewiesen und beendet nichts.
4. Der Code und das Geheimnis dazu werden gegen den Schlüssel getauscht. Er wird
   geprüft und gespeichert wie einer von Hand, und die Adresse in den Einstellungen
   wird die, die der Server selbst nennt.

- **Eine Anmeldung zur Zeit.** Eine neue beendet die alte, nach zehn Minuten endet
  sie von selbst.
- **Kein Browser zu sehen?** Nach *Browser noch einmal öffnen* zeigt die Oberfläche
  eine Adresse zum Kopieren. Sie führt über den eigenen Port auf die Seite von
  ActaTempus, damit die Oberfläche `state` nicht kennen muss.
- **Zurückgeben:** *Trennen* beendet den Schlüssel in ActaTempus, ebenso ein neuer
  Schlüssel den alten. Das gilt nur für Schlüssel aus einer Anmeldung
  (`acta_signed_in` in `config.yaml`), nie für einen von Hand. Ist der Server gerade
  nicht erreichbar, trennt das Programm trotzdem; der Schlüssel läuft dann in
  ActaTempus ab.
- **Gilt der Schlüssel nicht mehr** (abgelaufen oder in ActaTempus gelöscht), bietet
  das Programm das Anmelden wieder an. Was wartet, geht danach hinaus, wenn es
  dieselbe Person ist.

## Agenten lesen den Tag (`internal/share`)

Ein Agent, der mit ActaTempus verbunden ist, sieht dort nur, was gebucht ist. Wer
*Agenten dürfen meinen Tag lesen* einschaltet (`acta_share_day` in `config.yaml`),
lässt ihn auch sehen, was der Rechner aufgezeichnet hat. Von außen kommt niemand auf
den Rechner: Das Programm hält selbst eine Anfrage bei ActaTempus offen, mit
demselben Schlüssel wie sonst.

1. `POST /mcp/computer/wait` wartet. Nach etwa 45 Sekunden ohne Frage kommt 204, und
   das Programm fragt gleich wieder. Fragt ein Agent, kommen `id`, `day` und `by`,
   der Name seiner Verbindung.
2. `POST /mcp/computer/answer` schickt die Blöcke dieses Tages, oder `nothing`, wenn
   nichts aufgezeichnet ist, oder `failed`, wenn er sich nicht lesen ließ. Der Agent
   wartet nur etwa 12 Sekunden; 404 heißt, es war zu spät.

- **Die Frage kommt von selbst,** einmal je Verbindung, auf *Mein Tag* und in den
  Einstellungen (`acta_share_asked`). Ohne Antwort bleibt es aus. Wer den Schalter
  nicht kennt, wundert sich sonst, dass der Agent nichts sieht.
- **Dieselben Blöcke wie in *Mein Tag***, mit denselben Einstellungen und Regeln
  (`internal/recorded`), ohne Privates und vom ganzen Tag: Was gebucht ist, weiß der Agent von
  ActaTempus und wird hier nicht ausgeschnitten. Fenster unter einer halben Minute
  fehlen, Bilder sind nie dabei.
- **Grenzen:** 200 KB, 200 Blöcke, 12 Fenster je Block, 300 Zeichen je Text. Ein zu
  voller Tag verliert zuerst seine kürzesten Fenster.
- **Aus heißt aus:** Ohne den Schalter geht keine Anfrage hinaus. Schaltet man ihn
  aus oder ändert sich die Verbindung, bricht die offene sofort ab. Die Erlaubnis
  gilt für eine Verbindung: Bei einem anderen Server, einer anderen Person oder
  Organisation und nach *Trennen* steht der Schalter wieder auf aus. Meldet sich
  dieselbe Person am selben Server neu an, bleibt er.
- **Fehler:** Nimmt der Server den Schlüssel nicht mehr an, ist Schluss bis zur
  nächsten Anmeldung. Sonst fragt das Programm wieder, erst nach 5 Sekunden, dann
  immer seltener, höchstens alle 5 Minuten und ein wenig zufällig; bei einem Server,
  der das nicht kennt, gleich so selten. Die Einstellungen zeigen, was los ist.
- **Eine pausierte Aufnahme ändert daran nichts.** Der Agent bekommt, was da ist.

## Bilder zur Buchung

*Für Buchung merken* in der Galerie legt eine Zeile in `pins` an: das Bild und,
wenn vergrößert war, den sichtbaren Ausschnitt. Der Tag zeigt gemerkte Bilder an
dem Block, in dessen Zeit sie fallen; ändert man Anfang oder Ende, wandern sie
mit. Nach dem Buchen gehen sie an den neuen Eintrag (`POST
/mcp/entries/{id}/documents`, gleicher Schlüssel, Recht „Buchen“) und liegen dort
als Anhang.

- **Buchung und Bild sind getrennt.** Kommt ein Bild nicht an, bleibt die Buchung
  stehen und das Bild gemerkt; am gebuchten Eintrag steht dann ein Knopf zum
  Nachreichen. Damit lassen sich auch Bilder an Einträge hängen, die es schon gab.
- **Ausschnitt** heißt Ausschnitt: Der Rest des Bildes verlässt den Rechner nicht.
- **Zurücknehmen** einer Buchung löscht den Eintrag in ActaTempus; die Bilder
  gelten hier wieder als gemerkt.
- Räumt das Programm ein altes Bild weg, geht das gemerkte mit.
- Ein ActaTempus ohne diese Adresse bucht wie bisher und sagt beim Bild, dass es
  eine neuere Version braucht.
