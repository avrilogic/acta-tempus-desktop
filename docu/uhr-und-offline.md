# Uhr, Stempeluhr und Arbeiten ohne Verbindung

Alles in `internal/clock`. Die Oberfläche und das Menü im Infobereich rufen nur
dieses Paket; mit ActaTempus spricht `internal/acta`.

## Der Grundsatz

Was die Person tut, steht zuerst in der Tabelle `outbox` und geht danach an
ActaTempus, der Reihe nach. Mit Verbindung dauert das einen Augenblick, ohne
wartet es. Es gibt keinen zweiten Weg für den Fall ohne Verbindung, deshalb
verhält sich das Programm in beiden Fällen gleich.

Was die Oberfläche zeigt, ist immer: der letzte bekannte Stand von ActaTempus
(Tabelle `cache`) und darauf die wartenden Schritte (`state.go`).

| Schritt | Werkzeug in ActaTempus |
| --- | --- |
| `entry` | `create_entry` |
| `start` | `start_timer` mit dem Zeitpunkt; ein Wechsel ist `stop` und `start` |
| `stop` | `stop_timer` mit dem Zeitpunkt |
| `text` | `describe_timer` |
| `clock_in`, `clock_out` | gleiche Namen, mit dem Zeitpunkt; Recht „Stempeln“ |

## Übertragen (`sync.go`)

Jede Minute und sofort nach jedem Schritt.

- **Nicht doppelt:** Jeder Schritt hat eine eigene Kennung (`requestId`). Ging die
  Antwort verloren, geht er mit derselben Kennung noch einmal hinaus, und
  ActaTempus gibt die erste Antwort zurück.
- **Start und Ende ohne Verbindung** werden zu einer gewöhnlichen Buchung. So
  stört es nicht, wenn inzwischen im Web eine andere Uhr läuft.
- **Weniger als eine Minute** wird nicht gebucht.
- **Woanders angehalten:** Läuft die Uhr dort nicht mehr, entfällt der Schritt.
- **Abgelehnt** (etwa eine Überschneidung): Der Schritt bleibt stehen, mit der
  Begründung von ActaTempus, und blockiert die anderen nicht. *Mein Tag* zeigt ihn
  unter „Braucht dich“: ändern, noch einmal schicken oder verwerfen. Von selbst
  verwirft das Programm nichts.

## Stempeluhr

Sie erscheint nur, wenn ActaTempus die Arbeitszeit an diesem Tag aus der
Stempeluhr nimmt und der Schlüssel stempeln darf. Ausstempeln hält die laufende
Uhr an, wie in ActaTempus auch. Ein vergessenes Ausstempeln gilt nach Mitternacht
als offen; nachtragen lässt es sich nur in ActaTempus.

## Andere Person, anderer Server

Solange etwas wartet, lässt sich das Programm nicht mit einer anderen Person oder
Organisation verbinden: Die Schritte gehören zu der alten. Danach wird der Stand
im `cache` verworfen. Heißt derselbe Server nur anders, weil er umgezogen ist und
die alte Adresse beim Anmelden auf die neue führt, geht es dort weiter.
