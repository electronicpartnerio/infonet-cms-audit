# GitHub Issues

Verwalte Tickets und Spezifikationen mit `gh` in `electronicpartnerio/infonet-cms-audit`.
Prüfe vor dem ersten Anlegen pro Sitzung mit `gh repo view --json nameWithOwner` das Ziel.
Bei Abweichungen kläre das Ziel mit dem Nutzer.

## Tickets bearbeiten

- Veröffentliche mit `gh issue create --title "..." --body "..."`.
  Nutze für mehrzeilige Texte `--body-file -` mit einem Heredoc.
- Lies mit `gh issue view <n> --json number,title,body,labels,comments`.
- Suche mit `gh issue list --state open` und bei Bedarf `--label`.
- Ändere Labels mit `gh issue edit <n> --add-label "..."` oder `--remove-label "..."`.
- Begründe den Abschluss mit `gh issue comment <n> --body "..."`.
  Schließe danach mit `gh issue close <n>`.

## Beziehungen

Nutze GitHub-Unteraufgaben und native Abhängigkeiten.
Verknüpfe Unteraufgaben mit `gh issue edit <parent> --add-sub-issue <child>`
und Blocker mit `gh issue edit <child> --add-blocked-by <blocker>`.
Falls diese Funktionen fehlen, verwende `Part of #<parent>` und `Blocked by: #<n>`
am Anfang der Beschreibung. Alle Blocker müssen geschlossen sein.

## Pull requests

**PRs as a request surface: no.**

Externe PRs bleiben außerhalb der Triage. Prüfe bei unklaren Nummern mit
`gh pr view <n>`, ob es sich um einen PR handelt.

## Wayfinder

Verwende ein Issue mit `wayfinder:map` und Unteraufgaben mit `wayfinder:<type>`
für `research`, `prototype`, `grilling` oder `task`. Ohne Unteraufgaben nutze
eine Aufgabenliste im Hauptticket. Wähle in Listenreihenfolge das erste offene,
nicht zugewiesene Ticket ohne offene Blocker. Übernimm es mit
`gh issue edit <n> --add-assignee @me`. Kommentiere und schließe es nach der
Bearbeitung. Ergänze Ergebnis und Link unter `## Decisions so far` im Hauptticket.
