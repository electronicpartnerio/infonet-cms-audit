# Infonet CMS-Audit

„Letzte Änderungen“ zeigt die im aktuellen Iceberg-Stand verfügbaren Strapi-Ereignisse. Bestandsaufnahmen bleiben ausgeblendet. Wenn ein neuer Stand frühere Änderungen überschreibt, fehlen diese in der Ansicht. Für eine vollständige Historie braucht es eine gesonderte Aufbewahrung der Ereignisse.

## Lokal starten

Vorausgesetzt sind Go ab 1.24 mit CGO, ein C-Compiler, eine gültige AWS-Sitzung mit Lesezugriff und die DuckDB-Erweiterungen `aws`, `httpfs` und `iceberg` für DuckDB 1.5.4. Bei Bedarf lassen sich die Erweiterungen mit der passenden DuckDB-CLI installieren.

```sh
duckdb -c 'INSTALL aws; INSTALL httpfs; INSTALL iceberg;'
export AWS_PROFILE='<lokales AWS-Profil>'
export AWS_REGION='<AWS-Region>'
export AUDIT_TABLE='s3://<bucket>/<iceberg-tabellenpfad>'
go run ./api/cmd/local
```

[Lokale Ansicht öffnen](http://127.0.0.1:8766/). Der Server bindet ausschließlich an die Loopback-Adresse. Alle lokalen Prozesse mit Zugriff auf diesen Port können die Daten lesen. Nur auf einem vertrauenswürdigen Rechner mit berechtigter Sitzung verwenden. Vor einem gemeinsamen Betrieb die Admin-Berechtigung prüfen lassen. JWT-Anbindung und Storybook stehen noch aus.

Die Tabellenwurzel muss die Versionsdatei `metadata/version-hint.text` und die zugehörige `metadata/vN.metadata.json` enthalten. Der Adapter erwartet `content_key`, `app`, `model`, `document_id`, `locale`, `state` und JSON in `payload`. Die Anzeige nutzt Titel, Name oder URL-Pfad und zeigt bei fehlendem Titel die Dokumentkennung in der zweiten Zeile.

## Betriebsverhalten

- DuckDB liest den Stand beim Start. Der Server prüft jede Minute die Versionsnummer und wechselt erst nach erfolgreichem Einlesen. Bei Lesefehlern bleibt der zuletzt geladene Stand im Speicher. Das Serverlog weist darauf hin. Bei abgelaufenen Zugangsdaten die Sitzung erneuern und den Server neu starten.
- Für die lokale Version liegen alle verfügbaren Änderungen einschließlich Feldwerten im Arbeitsspeicher. Die Web-Komponente fordert die Feldwerte erst beim Aufklappen an.
- Die Oberfläche zeigt lokale Uhrzeiten. Die Suche umfasst Titel und Dokumentkennung über alle Ergebnisse. Mandant, Sprachvariante, Inhaltstyp und Zeitraum lassen sich kombinieren. Die Startzeit zählt mit, die Endzeit ist ausgeschlossen.
- Die [OpenAPI-Spezifikation](api/internal/adapter/rest/openapi.yaml) beschreibt Übersicht und Details. Ein Cursor gilt nur für dieselben Filter und denselben Stand. Nach einem Versionswechsel antwortet die API auf ältere Referenzen mit HTTP 410. „Neu laden“ beginnt wieder auf der ersten Seite.

## Prüfen

```sh
go test ./...
go vet ./...
node --input-type=module --check < web/cms-audit.js
```

Der optionale Integrationstest benötigt dieselbe AWS-Konfiguration und liest die Tabelle ohne Änderungen.

```sh
AUDIT_TEST_TABLE="$AUDIT_TABLE" go test -count=1 -run TestLive -v ./api/internal/adapter/iceberg
```
