const actions = new Map(
  Object.entries({
    create: "Angelegt",
    delete: "Gelöscht",
    update: "Gespeichert",
    publish: "Veröffentlicht",
    unpublish: "Veröffentlichung aufgehoben",
  }),
);
const countries = new Intl.DisplayNames("de", { type: "region" });
const languages = new Intl.DisplayNames("de", { type: "language" });
function label(value, kind = "application") {
  const region = /(?:^|-)(de|ch|at|nl)$/i.exec(value);
  if (kind === "application" && region)
    return countries.of(region[1].toUpperCase());
  if (kind === "locale" && /^[a-z]{2}-[A-Z]{2}$/.test(value))
    return languages.of(value);
  return value;
}
function element(tag, text, cls) {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  if (cls) el.className = cls;
  return el;
}
function displayValue(change, key) {
  if (!Object.hasOwn(change, key))
    return element("i", key === "old" ? "Nicht vorhanden" : "Entfernt");
  const value = change[key];
  if (value === null) return element("i", "null");
  if (value === "") return element("i", "Leerer Text");
  if (typeof value === "string") return element("span", value);
  return element("code", JSON.stringify(value, null, 2));
}
function comparison(entry, changes) {
  const title =
    entry.action === "delete"
      ? "Inhalt gelöscht"
      : entry.action === "create"
        ? "Inhalt angelegt"
        : "Feldvergleich";
  const box = element("section", null, "detail");
  box.append(element("h3", title));
  if (!changes.length) {
    box.append(element("p", "Keine Feldänderungen protokolliert."));
    return box;
  }
  const keys =
    entry.action === "delete"
      ? ["old"]
      : entry.action === "create"
        ? ["new"]
        : ["old", "new"];
  const table = element("table");
  const header = table.createTHead().insertRow();
  header.append(element("th", "Feld"));
  for (const key of keys)
    header.append(element("th", key === "old" ? "Alt" : "Neu"));
  const body = table.createTBody();
  for (const c of changes) {
    const row = body.insertRow();
    row.insertCell().textContent = c.path
      .replace(/^\//, "")
      .split("/")
      .map((x) => x.replaceAll("~1", "/").replaceAll("~0", "~"))
      .join(" › ");
    for (const key of keys) {
      const cell = row.insertCell();
      cell.className = key;
      cell.append(displayValue(c, key));
    }
  }
  box.append(table);
  return box;
}
function options(select, values) {
  const current = select.value;
  const unique = [...new Set(values.filter(Boolean))];
  select.replaceChildren(
    select.options[0],
    ...unique.map((v) => new Option(label(v, select.name), v)),
  );
  if (current && !unique.includes(current))
    select.add(new Option(current, current));
  select.value = current;
}
async function request(path, signal) {
  const response = await fetch(path, { signal });
  if (!response.ok)
    throw new Error(
      response.status === 410
        ? "Datenstand nicht mehr verfügbar"
        : response.status === 422
          ? "Bitte Filter prüfen."
          : "Laden fehlgeschlagen.",
    );
  return response.json();
}
export class CmsAudit extends HTMLElement {
  connectedCallback() {
    this.innerHTML = `<main><div class="bar"><div><h1>Letzte Änderungen</h1>
 <small>Aktueller Tabellenstand · Neueste zuerst · Lokale Zeit</small></div>
 <form><div class="filters">
 <select name="application" aria-label="Mandant"><option value="">Alle Mandanten</option></select>
 <select name="locale" aria-label="Sprache"><option value="">Alle Sprachen</option></select>
 <select name="model" aria-label="Inhaltstyp"><option value="">Alle Inhaltstypen</option></select>
 <input type="search" name="q" aria-label="Inhalte durchsuchen" placeholder="Titel oder Dokumentkennung suchen">
 </div><div class="range">
 <label>Von · Ortszeit<input type="datetime-local" name="from"></label>
 <label>Bis · Ende ausgeschlossen<input type="datetime-local" name="to"></label>
 <button type="submit">Filter anwenden</button><button type="reset">Alle Filter zurücksetzen</button>
 </div></form></div>
 <p role="status"></p><button hidden class="reload">Neu laden</button>
 <div class="panel"><div class="row labels"><span>Inhalt</span><span>Aktion</span><span>Benutzer</span><span>Zeitpunkt ↓</span></div><div class="items"></div></div>
 <footer><button hidden>Weitere laden</button></footer></main>`;
    this.form = this.querySelector("form");
    this.fields = this.form.elements;
    this.status = this.querySelector("[role=status]");
    this.items = this.querySelector(".items");
    this.more = this.querySelector("footer button");
    this.reload = this.querySelector(".reload");
    this.reload.onclick = () => this.load();
    this.more.onclick = () => this.load(this.cursor);
    this.form.onsubmit = (e) => {
      e.preventDefault();
      this.load();
    };
    this.form.onreset = () => {
      this.fields.to.setCustomValidity("");
      queueMicrotask(() => this.load());
    };
    this.form.onchange = (e) => {
      if (e.target === this.fields.application) this.fields.locale.value = "";
      if (e.target.tagName === "SELECT") this.load();
    };
    this.form.oninput = (e) => {
      this.fields.to.setCustomValidity("");
      this.more.hidden = true;
      if (e.target === this.fields.q) {
        clearTimeout(this.delay);
        this.delay = setTimeout(() => this.load(), 250);
      }
    };
    this.load();
  }
  disconnectedCallback() {
    clearTimeout(this.delay);
    this.listRequest?.abort();
    this.detailRequest?.abort();
  }
  async load(cursor) {
    clearTimeout(this.delay);
    const { from, to } = this.fields;
    if (from.value && to.value && from.value >= to.value) {
      to.setCustomValidity("Bitte ein späteres Ende wählen.");
      to.reportValidity();
      return;
    }
    const q = new URLSearchParams();
    for (const [key, value] of new FormData(this.form))
      if (value)
        q.set(
          key,
          key === "from" || key === "to"
            ? new Date(value).toISOString()
            : value,
        );
    if (cursor && this.lastQuery === q.toString()) q.set("cursor", cursor);
    else {
      this.lastQuery = q.toString();
      this.items.replaceChildren();
      this.detailRequest?.abort();
      this.open = null;
    }
    this.listRequest?.abort();
    const { signal } = (this.listRequest = new AbortController());
    this.status.textContent = "Änderungen werden geladen …";
    this.more.hidden = this.reload.hidden = true;
    try {
      const page = await request("/v1/changes?" + q, signal);
      if (signal.aborted) return;
      options(
        this.fields.application,
        page.options.map((o) => o.application),
      );
      options(
        this.fields.locale,
        page.options
          .filter(
            (o) =>
              !this.fields.application.value ||
              o.application === this.fields.application.value,
          )
          .map((o) => o.locale),
      );
      options(this.fields.model, page.models);
      for (const entry of page.items) this.items.append(this.row(entry));
      this.cursor = page.nextCursor;
      this.more.hidden = !this.cursor;
      this.status.textContent = page.total
        ? this.items.childElementCount + " von " + page.total + " geladen"
        : "Keine Änderungen für diese Auswahl.";
    } catch (e) {
      if (!signal.aborted) this.error(e);
    }
  }
  error(e) {
    this.status.textContent = e.message;
    this.reload.hidden = false;
    this.more.hidden = true;
  }
  row(entry) {
    const wrapper = element("div");
    const b = element("button", null, "row");
    b.setAttribute("aria-expanded", "false");
    const content = element("span");
    content.append(
      element("b", entry.title || "Ohne Titel"),
      element(
        "small",
        [entry.model, label(entry.application), entry.locale, entry.documentId]
          .filter(Boolean)
          .join(" · "),
      ),
    );
    const action = element("span");
    action.append(
      element(
        "span",
        actions.get(entry.action) || entry.action || "Unbekannt",
        actions.has(entry.action) ? "tag " + entry.action : "tag",
      ),
    );
    const name = entry.actor.name || "Benutzer unbekannt";
    const person = element("span", null, "who");
    const initials = element(
      "em",
      name
        .split(/\s+/)
        .slice(0, 2)
        .map((p) => p[0])
        .join(""),
    );
    initials.setAttribute("aria-hidden", "true");
    person.append(initials, name);
    const time = entry.timestamp
      ? new Date(entry.timestamp).toLocaleString("de-DE", {
          dateStyle: "medium",
          timeStyle: "medium",
        })
      : "Zeitpunkt unbekannt";
    b.append(
      content,
      action,
      person,
      element("time", time),
      element("strong", "+"),
    );
    b.onclick = () => this.toggle(b, entry);
    wrapper.append(b);
    return wrapper;
  }
  async toggle(button, entry) {
    this.detailRequest?.abort();
    const previous = this.open;
    if (previous) {
      previous.setAttribute("aria-expanded", "false");
      previous.lastChild.textContent = "+";
      previous.nextElementSibling?.remove();
      this.open = null;
    }
    if (previous === button) return;
    this.open = button;
    button.setAttribute("aria-expanded", "true");
    button.lastChild.textContent = "−";
    const loading = element("div", "Details werden geladen …", "detail");
    button.after(loading);
    const { signal } = (this.detailRequest = new AbortController());
    try {
      const detail = await request(
        "/v1/changes/" + encodeURIComponent(entry.id),
        signal,
      );
      if (!signal.aborted)
        loading.replaceWith(comparison(entry, detail.changes));
    } catch (e) {
      if (!signal.aborted) {
        loading.textContent = e.message;
        this.error(e);
      }
    }
  }
}
customElements.define("cms-audit", CmsAudit);
