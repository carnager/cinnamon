// Add: downloads waiting to become library titles. Nothing is imported on its
// own. Every release is reviewed here, can be skipped, and files from anywhere
// on the server (a transcode, say) can be added by hand.
import { html, useState, useEffect, useRef, useCallback, cx } from "../lib/html.js";
import { api, q } from "../lib/api.js";
import { replaceQuery, Link } from "../lib/router.js";
import { paths, formatBytes } from "../lib/paths.js";
import { toast } from "../lib/toast.js";
import { Icon } from "../ui/icons.js";
import { Empty, ErrorState, Modal } from "../ui/controls.js";

const TABS = [
  { id: "new", label: "New", statuses: ["new", "partial"] },
  { id: "review", label: "Needs review", statuses: ["review"] },
  { id: "skipped", label: "Skipped", statuses: ["skipped"] },
  { id: "library", label: "In library", statuses: ["in_library"] },
  { id: "busy", label: "Downloading", statuses: ["busy"] },
  { id: "ignored", label: "Ignored", statuses: ["ignored"] },
];
const KIND_LABEL = { movie: "Movie", episode: "Episode", season: "Season", series: "Seasons", unknown: "Unclear", ignored: "Not a video" };
const STATUS_TONE = { new: "good", partial: "good", review: "warn", in_library: "muted", skipped: "muted", busy: "muted", ignored: "muted" };
const PAGE = 80;

const posterUrl = (path, size = "w154") => (path ? `https://image.tmdb.org/t/p/${size}${path}` : "");

function kindLabel(r) {
  if (r.kind === "season" && r.seasons?.length === 1) return `Season ${r.seasons[0]}`;
  if (r.kind === "series" && r.seasons?.length) return `Seasons ${r.seasons[0]}–${r.seasons[r.seasons.length - 1]}`;
  return KIND_LABEL[r.kind] || r.kind;
}

function Poster({ path, title }) {
  return html`<span class="inbox-poster">${path ? html`<img src=${posterUrl(path, "w92")} alt="" loading="lazy" decoding="async" />` : html`<span>${(title || "?").slice(0, 1)}</span>`}</span>`;
}

function ReleaseRow({ release: r, onOpen, selected, cursor, onSelect }) {
  const title = r.match?.title || r.title || r.entry;
  const year = r.match?.year || r.year;
  return html`<li class=${cx("inbox-item", selected && "is-selected", cursor && "is-cursor")}>
    <label class="inbox-check"><input type="checkbox" checked=${selected} aria-label=${`Select ${title}`} onClick=${(e) => onSelect(r.id, e.currentTarget.checked, e.shiftKey)} /></label>
    <button type="button" class="inbox-row" onClick=${() => onOpen(r.id)}>
    <${Poster} path=${r.match?.poster} title=${title} />
    <span class="inbox-copy">
      <strong>${title}${year ? html` <small>(${year})</small>` : ""}</strong>
      <span title=${r.entry}>${r.entry}</span>
    </span>
    <span class="inbox-tags">
      ${r.incoming && html`<span class="chip" title="Moves into the library when added">Incoming</span>`}
      ${r.manual && html`<span class="chip">Added by hand</span>`}
      ${r.archived && html`<span class="chip">Archive</span>`}
      <span class="chip">${kindLabel(r)}${r.fileCount > 1 ? ` · ${r.fileCount}` : ""}</span>
    </span>
    <span class=${cx("inbox-status", `tone-${STATUS_TONE[r.status]}`)}>${r.statusText}</span>
    <span class="inbox-size">${formatBytes(r.size)}</span>
  </button></li>`;
}

// The folder is shown once above the list; each row only needs what differs.
const shortTarget = (target) => target.split("/").pop().replace(/^.*? - (S\d+E\d+)/, "$1");

function FileRow({ file: f, isShow, onChange, onToggle }) {
  const [season, setSeason] = useState(f.numbered ? String(f.season) : "");
  const [episode, setEpisode] = useState(f.numbered ? String(f.episode) : "");
  useEffect(() => { setSeason(f.numbered ? String(f.season) : ""); setEpisode(f.numbered ? String(f.episode) : ""); }, [f.season, f.episode, f.numbered]);
  const commit = () => {
    if (season === "" || episode === "") return;
    const s = Number(season), e = Number(episode);
    if (f.numbered && s === f.season && e === f.episode) return;
    onChange(f.source, { season: s, episode: e });
  };
  const name = f.source.split("/").pop();
  return html`<li class=${cx("plan-file", `is-${f.state}`)}>
    <label class="plan-use" title="Shift-click for a range">
      <input type="checkbox" checked=${!f.excluded} aria-label=${`Include ${name}`} onClick=${(e) => onToggle(f.source, e.currentTarget.checked, e.shiftKey)} />
    </label>
    ${isShow && html`<span class="plan-num">
      <label>S<input inputmode="numeric" aria-label="Season" value=${season} disabled=${f.excluded} onInput=${(e) => setSeason(e.currentTarget.value.replace(/\D/g, ""))} onBlur=${commit} onKeyDown=${(e) => e.key === "Enter" && commit()} /></label>
      <label>E<input inputmode="numeric" aria-label="Episode" value=${episode} disabled=${f.excluded} onInput=${(e) => setEpisode(e.currentTarget.value.replace(/\D/g, ""))} onBlur=${commit} onKeyDown=${(e) => e.key === "Enter" && commit()} /></label>
    </span>`}
    <span class="plan-names">
      <span class="plan-from" title=${f.source}>${f.archive ? "📦 " : ""}${name}</span>
      ${f.target ? html`<strong class="plan-to" title=${f.target}>${shortTarget(f.target)}</strong>` : ""}
      ${f.note && html`<small>${f.note}</small>`}
    </span>
    <span class=${cx("plan-state", `state-${f.state}`)}>${{ new: "New", exists: "Already there", excluded: "Left out", unresolved: "Needs input" }[f.state]}</span>
  </li>`;
}

// Changes for every file in a release at once.
function PlanTools({ isShow, canFill, busy, onFill, onNumber, onInclude, onInvert }) {
  const [season, setSeason] = useState("1");
  const [first, setFirst] = useState("1");
  const digits = (set) => (e) => set(e.currentTarget.value.replace(/\D/g, ""));
  return html`<div class="plan-tools">
    ${canFill && html`<button type="button" class="tool tool-primary" disabled=${busy} onClick=${onFill}>Fill in episodes</button>`}
    ${isShow && html`<form class="plan-order" title="Numbers the included files in name order" onSubmit=${(e) => { e.preventDefault(); if (season !== "" && first !== "") onNumber(Number(season), Number(first)); }}>
      <label>S<input inputmode="numeric" aria-label="Season" value=${season} onInput=${digits(setSeason)} /></label>
      <label>E<input inputmode="numeric" aria-label="First episode" value=${first} onInput=${digits(setFirst)} /></label>
      <button type="submit" class="tool" disabled=${busy || season === "" || first === ""}>Number in order</button>
    </form>`}
    <span class="set-spacer"></span>
    <span class="tool-group">
      <button type="button" class="tool" disabled=${busy} onClick=${() => onInclude(true)}>All</button>
      <button type="button" class="tool" disabled=${busy} onClick=${() => onInclude(false)}>None</button>
      <button type="button" class="tool" disabled=${busy} onClick=${onInvert}>Invert</button>
    </span>
  </div>`;
}

const languageNames = (() => {
  try { return new Intl.DisplayNames(["en"], { type: "language" }); } catch { return null; }
})();
const languageName = (code) => {
  if (!code) return "Unknown";
  try { return languageNames?.of(code) || code; } catch { return code; }
};
const formatRuntime = (s) => {
  const m = Math.round(s / 60);
  return m >= 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${m} min`;
};
const formatBitrate = (b) => `${(b / 1e6).toFixed(b >= 1e7 ? 0 : 1)} Mbit/s`;

// What is in the download, as opposed to what the title is about.
function ReleaseInfo({ id, version }) {
  const [info, setInfo] = useState(null);
  useEffect(() => {
    let live = true;
    api(`/api/inbox/releases/${id}/info`).then((i) => live && setInfo(i)).catch(() => live && setInfo({ failed: true }));
    return () => { live = false; };
  }, [id, version]);
  if (!info) return html`<section class="release-info is-loading" aria-busy="true"><h3>This download</h3><div class="release-skeleton"></div></section>`;
  if (info.failed) return null;
  const d = info.details;
  const facts = [formatBytes(info.size), `${info.files} file${info.files === 1 ? "" : "s"}`, info.archived && "Archive"].filter(Boolean);
  const video = d ? [d.resolution, d.codec, d.hdr, d.seconds > 0 && formatRuntime(d.seconds), d.bitrate > 0 && formatBitrate(d.bitrate)].filter(Boolean) : [];
  return html`<section class="release-info">
    <h3>This download</h3>
    <p class="release-facts">${facts.join(" · ")}</p>
    ${video.length > 0 && html`<p class="release-tags">${video.map((v) => html`<span key=${v}>${v}</span>`)}</p>`}
    ${d && html`<dl>
      <dt>Audio</dt>
      <dd>${d.audio?.length ? d.audio.map((a, i) => html`<span key=${i}>${languageName(a.language)} <small>${a.codec}${a.channels ? ` ${a.channels}` : ""}</small></span>`) : "None"}</dd>
      <dt>Subtitles</dt>
      <dd>${d.subtitles?.length ? d.subtitles.map((t, i) => html`<span key=${i}>${languageName(t.language)}${t.forced ? html` <small>forced</small>` : ""}</span>`) : "None"}</dd>
    </dl>`}
    ${info.files > 1 && info.sample && d && html`<p class="release-note" title=${info.sample}>Tracks from the largest file</p>`}
    ${info.note && html`<p class="release-note">${info.note}</p>`}
  </section>`;
}

function TitlePreview({ match }) {
  const [state, setState] = useState(null);
  useEffect(() => {
    let live = true;
    // The previous title stays, dimmed, until the next one is here: no jump.
    api(q("/api/inbox/preview", { kind: match.kind, id: match.id }))
      .then((p) => live && setState({ p, poster: match.poster }))
      .catch(() => live && setState({ failed: true }));
    return () => { live = false; };
  }, [match.kind, match.id]);
  if (!state) return html`<section class="preview is-loading" aria-busy="true"><div class="preview-skeleton"></div></section>`;
  if (state.failed) return html`<p class="review-none">Story and cast could not be loaded.</p>`;
  const p = state.p;
  const stale = p.id !== match.id || p.kind !== match.kind;
  const facts = [p.year, p.runtime ? `${p.runtime} min` : "", p.rating ? `★ ${p.rating.toFixed(1)}` : "", (p.genres || []).join(", ")].filter(Boolean);
  return html`<section class=${cx("preview", stale && "is-stale")}>
    <div class="preview-top">
      ${state.poster ? html`<img class="preview-poster" src=${posterUrl(state.poster, "w342")} alt="" decoding="async" />` : html`<${Poster} path="" title=${p.title} />`}
      <div class="preview-copy">
        <strong>${p.title}</strong>
        ${p.originalTitle && p.originalTitle !== p.title && html`<em>${p.originalTitle}</em>`}
        <p class="preview-facts">${facts.join(" · ")}</p>
        ${p.tagline && html`<p class="preview-tagline">${p.tagline}</p>`}
        <p class="preview-story">${p.overview || "No description on TMDb."}</p>
        ${p.directors?.length > 0 && html`<p class="preview-facts">Directed by ${p.directors.join(", ")}</p>`}
      </div>
    </div>
    ${p.cast?.length > 0 && html`<ul class="preview-cast" aria-label="Cast">
      ${p.cast.map((c) => html`<li key=${`${c.name}:${c.role}`}>
        ${c.image ? html`<img src=${`https://image.tmdb.org/t/p/w185${c.image}`} alt="" loading="lazy" />` : html`<span class="preview-noface">${c.name.slice(0, 1)}</span>`}
        <strong>${c.name}</strong>
        ${c.role && html`<span>${c.role}</span>`}
      </li>`)}
    </ul>`}
  </section>`;
}

function Candidates({ list, current, onPick }) {
  if (!list?.length) return null;
  return html`<ul class="cand-list">
    ${list.map((c) => {
      const on = current && current.id === c.id && current.kind === c.kind;
      return html`<li key=${`${c.kind}:${c.id}`}><button type="button" class=${cx("cand", on && "is-on")} aria-pressed=${on} onClick=${() => onPick(c)}>
        <${Poster} path=${c.poster} title=${c.title} />
        <span class="cand-copy">
          <strong>${c.title}${c.year ? html` <small>(${c.year})</small>` : ""}</strong>
          ${c.originalTitle && c.originalTitle !== c.title && html`<em>${c.originalTitle}</em>`}
          <span>${c.kind === "tv" ? "Show" : "Movie"}${c.overview ? ` · ${c.overview}` : ""}</span>
        </span>
        ${on && html`<${Icon} name="check" size=${18} />`}
      </button></li>`;
    })}
  </ul>`;
}

const jobActive = (j) => j.status === "queued" || j.status === "running";

function JobProgress({ job }) {
  const pct = job.total ? Math.min(100, (job.done / job.total) * 100) : null;
  return html`<div class="job-progress" role="status">
    <span>${job.status === "queued" ? "Waiting in line" : job.stage || "Starting"}${pct != null ? ` · ${Math.floor(pct)}%` : ""}</span>
    <div class=${cx(pct == null && "is-indeterminate")}><span style=${pct != null ? `width:${pct}%` : ""}></span></div>
  </div>`;
}

const EXTRA_LABELS = [["actors", "actor images"], ["poster", "posters"], ["fanart", "backgrounds"], ["logo", "logos"], ["stills", "episode previews"], ["seasons", "season posters"], ["theme", "theme songs"]];

function missingText(m) {
  return EXTRA_LABELS.filter(([k]) => m[k] > 0).map(([k, label]) => `${m[k].toLocaleString()} ${label}`).join(" · ");
}

function taskResult(t) {
  if (t.error) return `Failed: ${t.error}`;
  const stop = t.cancelled ? "Stopped. " : "";
  if (t.kind === "extras") {
    return `${stop}${t.added.toLocaleString()} images added${t.unavailable ? `, ${t.unavailable.toLocaleString()} not available online` : ""}${t.failed ? `, ${t.failed.toLocaleString()} failed` : ""}.`;
  }
  const n = (t.changed || 0).toLocaleString();
  return `${stop}${t.dry ? `${n} NFO files would get new ratings` : `${n} NFO files updated`}${t.failed ? `, ${t.failed.toLocaleString()} failed` : ""}.`;
}

function UpkeepDialog({ onClose }) {
  const [st, setSt] = useState(null);
  const [filter, setFilter] = useState("");
  const load = useCallback(() => api("/api/inbox/upkeep").then((s) => { setSt(s); return s; }), []);
  const post = async (path, body) => {
    try {
      setSt(await api(`/api/inbox/upkeep/${path}`, { method: "POST", body }));
    } catch (e) {
      toast(e.message, { tone: "error" });
    }
  };
  useEffect(() => {
    load().then((s) => { if (!s.audit.at && !s.audit.auditing && !s.task?.running) post("audit", {}); }).catch(() => {});
  }, []);
  const running = Boolean(st?.task?.running);
  const busy = running || Boolean(st?.audit.auditing);
  useEffect(() => {
    if (!busy) return undefined;
    const t = setInterval(() => load().catch(() => {}), 1000);
    return () => clearInterval(t);
  }, [busy]);
  if (!st) return html`<${Modal} title="Library upkeep" onClose=${onClose}><div class="set-loading"></div><//>`;
  const { audit, task } = st;
  const total = EXTRA_LABELS.reduce((sum, [k]) => sum + audit.totals[k], 0);
  const needle = filter.trim().toLowerCase();
  const rows = audit.list.filter((t) => !needle || t.title.toLowerCase().includes(needle));
  const dryDone = task && !task.running && task.kind === "ratings" && task.dry && !task.error && !task.cancelled;
  return html`<${Modal} title="Library upkeep" onClose=${onClose} class="modal-wide">
    <div class="upkeep">
      ${running && html`<div class="upkeep-progress">
        <${JobProgress} job=${{ status: "running", stage: task.stage, done: task.done, total: task.total }} />
        <button type="button" class="btn btn-text" onClick=${() => post("cancel", {}).then(load)}>Stop</button>
        ${task.current && html`<small>${task.current}</small>`}
      </div>`}
      ${task && !task.running && html`<p class=${cx("upkeep-result", task.error && "is-error")}>${taskResult(task)}</p>`}
      <section>
        <header class="review-head"><h3>Missing images</h3>
          <button type="button" class="btn btn-text" disabled=${busy} onClick=${() => post("audit", {})}>${audit.auditing ? "Checking…" : "Check again"}</button>
        </header>
        ${audit.error && html`<p class="set-result is-error">${audit.error}</p>`}
        ${audit.auditing && !audit.at && html`<p class="review-none">Checking your library…</p>`}
        ${audit.at && html`<p class="upkeep-sum">${total ? missingText(audit.totals) : "Nothing is missing."}</p>
          <p class="review-none">Saved into each title's own folder. Existing files are never replaced.</p>`}
        ${total > 0 && html`<div class="upkeep-bar">
          <input type="search" aria-label="Filter titles" placeholder=${`Filter ${audit.list.length.toLocaleString()} titles`} value=${filter} onInput=${(e) => setFilter(e.currentTarget.value)} />
          <button type="button" class="btn btn-primary" disabled=${busy} onClick=${() => post("extras", { all: true })}>Fill in all</button>
        </div>
        <ul class="upkeep-list">
          ${rows.slice(0, 150).map((t) => html`<li key=${t.id}>
            <span><strong>${t.title}${t.year ? html` <small>(${t.year})</small>` : ""}</strong><small>${missingText(t.missing)}</small></span>
            <button type="button" class="btn btn-ghost" disabled=${busy} onClick=${() => post("extras", { ids: [t.id] })}>Fill in</button>
          </li>`)}
          ${rows.length > 150 && html`<li class="review-none">${(rows.length - 150).toLocaleString()} more. Filter to find one.</li>`}
        </ul>`}
      </section>
      <section>
        <header class="review-head"><h3>IMDb and TMDb ratings</h3></header>
        <p class="review-none">Updates the ratings inside your NFO files and changes nothing else in them. Check first to see how many would change.</p>
        <div class="upkeep-actions">
          <button type="button" class="btn btn-ghost" disabled=${busy} onClick=${() => post("ratings", { dry: true })}>Check ratings</button>
          <button type="button" class="btn btn-primary" disabled=${busy || !dryDone || !task.changed} onClick=${() => post("ratings", { dry: false })}>${dryDone && task.changed ? `Update ${task.changed.toLocaleString()} files` : "Update ratings"}</button>
        </div>
      </section>
    </div>
  <//>`;
}

const BATCH_ACTIONS = {
  new: [["import", "Add", "a"], ["skip", "Skip", "s"]],
  review: [["confirm", "Confirm", "c"], ["import", "Add", "a"], ["skip", "Skip", "s"]],
  skipped: [["unskip", "Bring back", "u"]],
  library: [["skip", "Skip", "s"]],
  busy: [],
  ignored: [],
};
const BATCH_DONE = { import: "queued", confirm: "confirmed", skip: "skipped", unskip: "brought back" };

function BatchBar({ tab, rows, selected, setSelected, busy, onRun }) {
  const count = rows.filter((r) => selected.has(r.id)).length;
  const all = rows.length > 0 && count === rows.length;
  if (!rows.length) return null;
  return html`<div class=${cx("batch-bar", count > 0 && "is-active")}>
    <label><input type="checkbox" checked=${all} onChange=${(e) => setSelected(new Set(e.currentTarget.checked ? rows.map((r) => r.id) : []))} /> ${count ? `${count} selected` : `${rows.length} items`}</label>
    ${count > 0 && (BATCH_ACTIONS[tab] || []).map(([action, label, key]) => html`<button type="button" key=${action} class=${cx("tool", action === "import" && "tool-primary")} disabled=${busy} onClick=${() => onRun(action)}>${label} <kbd>${key}</kbd></button>`)}
    <span class="batch-keys"><kbd>j</kbd><kbd>k</kbd> move <kbd>x</kbd> select <kbd>⇧</kbd> click range <kbd>↵</kbd> open <kbd>f</kbd> filter</span>
  </div>`;
}

function JobsPanel({ jobs, onCancel, onOpen }) {
  const active = jobs.filter(jobActive);
  const recent = jobs.filter((j) => !jobActive(j) && j.status !== "cancelled").slice(0, 3);
  if (!active.length && !recent.length) return null;
  return html`<section class="jobs" aria-label="Imports">
    ${active.map((j) => html`<div class="job" key=${j.id}>
      <button type="button" class="job-title" onClick=${() => onOpen(j.releaseId)}>${j.title}</button>
      <${JobProgress} job=${j} />
      ${j.stage !== "Publishing" && j.stage !== "Updating library" && html`<button type="button" class="btn btn-text" onClick=${() => onCancel(j.id)}>Cancel</button>`}
    </div>`)}
    ${recent.map((j) => html`<div class=${cx("job", j.status === "failed" && "is-failed")} key=${j.id}>
      <button type="button" class="job-title" onClick=${() => onOpen(j.releaseId)}>${j.title}</button>
      <span class="job-result">${j.status === "done" ? "Added to library" : j.error}${j.warnings?.length ? ` · ${j.warnings.join(" · ")}` : ""}</span>
    </div>`)}
  </section>`;
}

function ReleaseDialog({ id, jobs, onClose, onChanged }) {
  const [detail, setDetail] = useState(null);
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState(null);

  useEffect(() => {
    let live = true;
    api(`/api/inbox/releases/${id}`).then((d) => { if (live) { setDetail(d); setQuery(d.title || ""); } }).catch((e) => live && setError(e));
    return () => { live = false; };
  }, [id]);

  const save = async (next) => {
    setBusy(true);
    try {
      const d = next === null
        ? await api(`/api/inbox/releases/${id}/choice`, { method: "DELETE" })
        : await api(`/api/inbox/releases/${id}/choice`, { method: "PUT", body: next });
      setDetail(d);
      setResults(null);
      onChanged();
      return d;
    } catch (e) {
      toast(`Not saved: ${e.message}`, { tone: "error" });
      return null;
    } finally {
      setBusy(false);
    }
  };
  const choice = detail?.choice || {};
  const pick = (c) => save({ ...choice, kind: c.kind, tmdbId: c.id });
  const setKind = (kind) => save({ ...choice, kind, tmdbId: 0 });
  const setFile = (path, patch) => {
    const files = { ...(choice.files || {}) };
    files[path] = { ...(files[path] || {}), ...patch };
    if ("season" in patch || "episode" in patch) delete files[path].auto;
    save({ ...choice, files });
  };
  const fillEpisodes = async () => {
    const d = await save({ ...choice, kind: detail.match.kind, tmdbId: detail.match.id });
    if (d?.plan.unresolved) toast(`${d.plan.unresolved} file${d.plan.unresolved === 1 ? "" : "s"} could not be matched to an episode`);
  };
  const numberInOrder = (season, first) => {
    const files = { ...(choice.files || {}) };
    const included = detail.plan.files.filter((f) => !f.excluded)
      .sort((a, b) => a.source.localeCompare(b.source, undefined, { numeric: true }));
    included.forEach((f, i) => {
      const { auto, ...kept } = files[f.source] || {};
      files[f.source] = { ...kept, season, episode: first + i };
    });
    save({ ...choice, files });
  };
  const includeAll = (on) => {
    const files = { ...(choice.files || {}) };
    for (const f of detail.plan.files) files[f.source] = { ...(files[f.source] || {}), excluded: !on };
    save({ ...choice, files });
  };
  const invertFiles = () => {
    const files = { ...(choice.files || {}) };
    for (const f of detail.plan.files) files[f.source] = { ...(files[f.source] || {}), excluded: !f.excluded };
    save({ ...choice, files });
  };
  const lastFile = useRef(null);
  const toggleFile = (path, on, range) => {
    const list = detail.plan.files.map((f) => f.source);
    const from = range && lastFile.current ? list.indexOf(lastFile.current) : -1;
    const to = list.indexOf(path);
    const targets = from < 0 ? [path] : list.slice(Math.min(from, to), Math.max(from, to) + 1);
    lastFile.current = path;
    const files = { ...(choice.files || {}) };
    for (const p of targets) files[p] = { ...(files[p] || {}), excluded: !on };
    save({ ...choice, files });
  };
  const search = async (e) => {
    e.preventDefault();
    const term = query.trim();
    if (!term) return;
    const kinds = detail.plan.kind ? [detail.plan.kind] : ["movie", "tv"];
    setBusy(true);
    try {
      const lists = await Promise.all(kinds.map((k) => api(q("/api/inbox/search", { kind: k, q: term }))));
      setResults(lists.flat());
    } catch (err) {
      toast(`Search failed: ${err.message}`, { tone: "error" });
    } finally {
      setBusy(false);
    }
  };
  const job = jobs.find((j) => j.releaseId === id && jobActive(j));
  const lastJob = jobs.find((j) => j.releaseId === id);
  const wasActive = useRef(false);
  useEffect(() => {
    // When the import ends, show the release as it now stands.
    if (job) wasActive.current = true;
    else if (wasActive.current) {
      wasActive.current = false;
      api(`/api/inbox/releases/${id}`).then(setDetail).catch(() => {});
    }
  }, [Boolean(job)]);
  const startImport = async () => {
    setBusy(true);
    try {
      await api(`/api/inbox/releases/${id}/import`, { method: "POST" });
      onChanged();
    } catch (e) {
      toast(`Not started: ${e.message}`, { tone: "error" });
    } finally {
      setBusy(false);
    }
  };
  const removeManual = async () => {
    await api(`/api/inbox/releases/${id}/manual`, { method: "DELETE" });
    onChanged();
    onClose();
  };

  const primary = useRef(null);
  useEffect(() => {
    const onKey = (e) => {
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && primary.current) { e.preventDefault(); primary.current(); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  primary.current = null;
  if (detail && !busy && !job && detail.status !== "in_library" && !detail.choice?.skip) {
    if (detail.match && !detail.match.confident) primary.current = () => pick(detail.match);
    else if (detail.plan.ready) primary.current = startImport;
  }
  if (error) return html`<${Modal} title="Release" onClose=${onClose}><${ErrorState} error=${error} /><//>`;
  if (!detail) return html`<${Modal} title="Loading…" onClose=${onClose}><div class="set-loading"></div><//>`;
  const plan = detail.plan;
  const isShow = plan.kind === "tv";
  const skipped = Boolean(choice.skip);
  const list = results ?? detail.candidates;
  return html`<${Modal} title=${detail.match?.title || detail.title || detail.entry} onClose=${onClose} class="modal-wide modal-review">
    <div class=${cx("review", busy && "is-busy")}>
      <p class="review-entry" title=${`${detail.folder}/${detail.entry}`}>${detail.entry}</p>
      <p class=${cx("inbox-status", `tone-${STATUS_TONE[detail.status]}`)}>${detail.statusText}</p>
      ${detail.problems?.length > 0 && html`<ul class="review-problems">${detail.problems.map((p) => html`<li key=${p}>${p}</li>`)}</ul>`}
      ${detail.matchError && html`<p class="set-result is-error">TMDb: ${detail.matchError}</p>`}

      ${detail.kind !== "ignored" && html`
        <div class="review-pick">
        <section class="review-matches">
          <${ReleaseInfo} id=${id} version=${JSON.stringify(choice.files || {})} />
          <header class="review-head"><h3>What is it?</h3>
            <span class="segmented" role="group" aria-label="Type">
              <button type="button" class=${cx(plan.kind === "movie" && "is-on")} aria-pressed=${plan.kind === "movie"} onClick=${() => setKind("movie")}>Movie</button>
              <button type="button" class=${cx(isShow && "is-on")} aria-pressed=${isShow} onClick=${() => setKind("tv")}>Show</button>
            </span>
          </header>
          <form class="review-search" onSubmit=${search}>
            <input type="search" aria-label="Search TMDb" placeholder="Search TMDb" value=${query} onInput=${(e) => setQuery(e.currentTarget.value)} />
            <button type="submit" class="btn btn-ghost" disabled=${busy}><${Icon} name="search" size=${16} /> Search</button>
          </form>
          <${Candidates} list=${list} current=${detail.match} onPick=${pick} />
          ${list && !list.length && html`<p class="review-none">No matches. Try another spelling.</p>`}
        </section>
        ${detail.match ? html`<${TitlePreview} match=${detail.match} />` : html`<p class="review-none review-nopick">Pick a match to see its story and cast.</p>`}
        </div>
        <section>
          <header class="review-head"><h3>Files and final names</h3>
            <span class="plan-count">${plan.new} new${plan.existing ? ` · ${plan.existing} already there` : ""}${plan.unresolved ? ` · ${plan.unresolved} need input` : ""}</span>
          </header>
          ${plan.root && plan.folder && html`<p class="plan-root" title=${plan.root}>${plan.existsAs ? "Into existing: " : plan.maybeAs ? "Probably already in your library: " : "New folder: "}<code>${plan.maybeAs ? plan.maybeAs.split("/").pop() : plan.folder}</code></p>`}
          ${plan.files.length > 1 && html`<${PlanTools} isShow=${isShow} canFill=${isShow && Boolean(detail.match) && plan.unresolved > 0} busy=${busy} onFill=${fillEpisodes} onNumber=${numberInOrder} onInclude=${includeAll} onInvert=${invertFiles} />`}
          <ul class="plan-files">${plan.files.map((f) => html`<${FileRow} key=${f.source} file=${f} isShow=${isShow} onChange=${setFile} onToggle=${toggleFile} />`)}</ul>
        </section>`}
      ${detail.kind === "ignored" && html`<p class="review-none">${detail.reason}</p>`}
    </div>
    <footer class="review-foot">
      <button type="button" class="btn btn-ghost" disabled=${busy} onClick=${() => save({ ...choice, skip: !skipped })}>${skipped ? "Bring back" : "Skip"}</button>
      ${detail.choice && html`<button type="button" class="btn btn-text" disabled=${busy} onClick=${() => save(null)}>Reset my changes</button>`}
      ${detail.manual && html`<button type="button" class="btn btn-text" onClick=${removeManual}>Remove from inbox</button>`}
      <span class="set-spacer"></span>
      ${job ? html`<${JobProgress} job=${job} />`
        : html`${lastJob?.status === "failed" && html`<span class="review-block is-error" title=${lastJob.error}>Failed: ${lastJob.error}</span>`}
          ${detail.status === "in_library"
            ? html`<span class=${cx("inbox-status", `tone-${STATUS_TONE.in_library}`)}>In your library</span>`
            : detail.match && !detail.match.confident && !skipped
              ? html`<button type="button" class="btn btn-primary btn-confirm" disabled=${busy} onClick=${() => pick(detail.match)}title="Ctrl+Enter">This is the right match</button>`
              : html`${plan.blockers?.[0] && !(lastJob?.status === "failed") && html`<span class="review-block">${plan.blockers[0]}</span>`}
                <button type="button" class="btn btn-primary" title="Ctrl+Enter" disabled=${!plan.ready || busy || skipped} onClick=${startImport}>
                  ${isShow && plan.new > 0 ? `Add ${plan.new} episode${plan.new === 1 ? "" : "s"}` : "Add to library"}
                </button>`}`}
    </footer>
  <//>`;
}

function BrowseDialog({ onClose, onAdded }) {
  const [state, setState] = useState(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const open = useCallback(async (path) => {
    setError("");
    try {
      setState(await api(q("/api/inbox/browse", { path })));
    } catch (e) {
      setError(e.message);
    }
  }, []);
  useEffect(() => { open(""); }, []);
  const add = async (path) => {
    setAdding(true);
    setError("");
    try {
      const { id } = await api("/api/inbox/manual", { method: "POST", body: { path } });
      onAdded(id);
    } catch (e) {
      setError(e.message);
    } finally {
      setAdding(false);
    }
  };
  return html`<${Modal} title="Add from elsewhere" onClose=${onClose} class="modal-wide">
    <p class="browse-help">Pick a file or folder on the server, like a finished transcode. It's only read and stays where it is.</p>
    ${state && html`<div class="browse-roots">${state.roots.map((r) => html`<button type="button" key=${r} class=${cx("chip-btn", state.path.startsWith(r) && "is-on")} onClick=${() => open(r)}>${r}</button>`)}</div>
    <div class="browse-path">
      <button type="button" class="btn btn-icon" aria-label="Up one folder" disabled=${!state.parent} onClick=${() => open(state.parent)}><${Icon} name="chevronLeft" size=${18} /></button>
      <code title=${state.path}>${state.path}</code>
      <button type="button" class="btn btn-ghost" disabled=${adding} onClick=${() => add(state.path)}>Add this folder</button>
    </div>`}
    ${error && html`<p class="set-result is-error" role="alert">${error}</p>`}
    ${state && html`<ul class="browse-list">
      ${state.entries.length === 0 && html`<li class="review-none">No folders, videos or archives here.</li>`}
      ${state.entries.map((e) => html`<li key=${e.path}>
        ${e.dir
          ? html`<button type="button" class="browse-name" onClick=${() => open(e.path)}><${Icon} name="layers" size=${16} /> <span>${e.name}</span></button>`
          : html`<span class="browse-name is-file"><${Icon} name="film" size=${16} /> <span>${e.name}</span><small>${formatBytes(e.size)}</small></span>`}
        <button type="button" class="btn btn-text" disabled=${adding} onClick=${() => add(e.path)}>Add</button>
      </li>`)}
    </ul>`}
  <//>`;
}

export function AddView({ query, user }) {
  const [state, setState] = useState(null);
  const [error, setError] = useState(null);
  const [openId, setOpenId] = useState(null);
  const [browsing, setBrowsing] = useState(false);
  const [upkeep, setUpkeep] = useState(false);
  const [shown, setShown] = useState(PAGE);
  const [selected, setSelected] = useState(() => new Set());
  const [cursor, setCursor] = useState(-1);
  const [batching, setBatching] = useState(false);
  const sentinel = useRef(null);
  const tab = query.get("tab") || "new";
  const filter = query.get("q") || "";

  const load = useCallback(async () => {
    try {
      setState(await api("/api/inbox"));
      setError(null);
    } catch (e) {
      setError(e);
    }
  }, []);
  useEffect(() => { load(); }, []);
  const importing = (state?.jobs || []).some(jobActive);
  const working = state?.scanning || state?.matching;
  useEffect(() => {
    if (!working && !importing) return undefined;
    const t = setInterval(load, importing ? 1000 : 1500);
    return () => clearInterval(t);
  }, [working, importing]);
  // A download that is still settling moves on by itself; keep the list current.
  const settling = state?.counts?.busy || 0;
  useEffect(() => {
    if (!settling || working) return undefined;
    const t = setInterval(load, 5000);
    return () => clearInterval(t);
  }, [settling, working]);
  // New files in _incoming show up by themselves while the page is open.
  const revision = useRef(null);
  useEffect(() => {
    const t = setInterval(async () => {
      if (document.hidden) return;
      try {
        const { revision: now } = await api("/api/inbox/pulse");
        if (revision.current !== null && now !== revision.current) load();
        revision.current = now;
      } catch { /* the next tick tries again */ }
    }, 4000);
    return () => clearInterval(t);
  }, []);
  useEffect(() => { setShown(PAGE); setSelected(new Set()); setCursor(-1); window.scrollTo(0, 0); }, [tab]);

  const active = TABS.find((t) => t.id === tab) || TABS[0];
  const needle = filter.trim().toLowerCase();
  const rows = (state?.releases || []).filter((r) => active.statuses.includes(r.status)
    && (!needle || r.entry.toLowerCase().includes(needle) || (r.match?.title || "").toLowerCase().includes(needle) || (r.title || "").toLowerCase().includes(needle)));

  useEffect(() => {
    const el = sentinel.current;
    if (!el || shown >= rows.length) return undefined;
    const io = new IntersectionObserver((e) => { if (e.some((x) => x.isIntersecting)) setShown((n) => n + PAGE); }, { rootMargin: "800px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [shown, rows.length]);

  const lastPicked = useRef(null);
  const selectOne = (id, on, range) => {
    const list = rows.map((r) => r.id);
    const from = range && lastPicked.current ? list.indexOf(lastPicked.current) : -1;
    const to = list.indexOf(id);
    const targets = from < 0 ? [id] : list.slice(Math.min(from, to), Math.max(from, to) + 1);
    lastPicked.current = id;
    setSelected((old) => {
      const next = new Set(old);
      for (const t of targets) { if (on) next.add(t); else next.delete(t); }
      return next;
    });
  };
  const runBatch = async (action, list) => {
    if (!list.length || batching) return;
    setBatching(true);
    try {
      const res = await api("/api/inbox/batch", { method: "POST", body: { action, ids: list } });
      const failed = res.failed || [];
      toast(`${res.done} ${BATCH_DONE[action]}${failed.length ? `, ${failed.length} not: ${failed[0].error}` : ""}`, failed.length ? { tone: "error" } : undefined);
      setSelected(new Set(failed.map((f) => f.id)));
      await load();
    } catch (e) {
      toast(`Failed: ${e.message}`, { tone: "error" });
    } finally {
      setBatching(false);
    }
  };
  useEffect(() => {
    const onKey = (e) => {
      if (openId || browsing || upkeep || e.ctrlKey || e.metaKey || e.altKey) return;
      const el = e.target;
      if (el instanceof HTMLElement && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))) {
        if (e.key === "Escape") el.blur();
        return;
      }
      if (!rows.length) return;
      const at = Math.min(cursor, rows.length - 1);
      const move = (n) => {
        e.preventDefault();
        const next = Math.max(0, Math.min(rows.length - 1, at + n));
        setCursor(next);
        if (next >= shown) setShown(next + PAGE);
        requestAnimationFrame(() => document.querySelector(".inbox-item.is-cursor")?.scrollIntoView({ block: "nearest" }));
      };
      const bound = (BATCH_ACTIONS[active.id] || []).find(([, , key]) => key === e.key);
      if (e.key === "j" || e.key === "ArrowDown") move(1);
      else if (e.key === "k" || e.key === "ArrowUp") move(-1);
      else if (e.key === "x" && at >= 0) { e.preventDefault(); selectOne(rows[at].id, !selected.has(rows[at].id), false); }
      else if (e.key === "Enter" && at >= 0 && el === document.body) { e.preventDefault(); setOpenId(rows[at].id); }
      else if (e.key === "f") { e.preventDefault(); document.querySelector(".add-filter")?.focus(); }
      else if (bound) {
        const picked = rows.filter((r) => selected.has(r.id)).map((r) => r.id);
        const list = picked.length ? picked : at >= 0 ? [rows[at].id] : [];
        e.preventDefault();
        runBatch(bound[0], list);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  if (!user?.isAdmin) return html`<main class="page"><${Empty} title="Admins only" /></main>`;
  const rescan = async () => {
    await api("/api/inbox/scan", { method: "POST" }).catch(() => {});
    setTimeout(load, 200);
  };
  const count = (t) => t.statuses.reduce((n, s) => n + (state?.counts?.[s] || 0), 0);
  return html`<main class="page add">
    <header class="page-head add-head">
      <h1 class="display">Add</h1>
      <span class="add-actions">
        <button type="button" class="tool" disabled=${working} onClick=${rescan}>${state?.scanning ? "Scanning…" : "Rescan"}</button>
        <button type="button" class="tool" onClick=${() => setUpkeep(true)}>Library upkeep</button>
        <button type="button" class="tool tool-primary" onClick=${() => setBrowsing(true)}>Add from elsewhere</button>
      </span>
    </header>
    ${error && html`<${ErrorState} error=${error} retry=${load} />`}
    ${state?.incoming && html`<p class="add-incoming">Drop files into <code>${state.incoming}</code></p>`}
    ${state && !state.folders.length && !state.incoming && html`<div class="set-result">No download folder set yet. <${Link} href=${paths.settings("library")}>Choose one in Settings → Library<//>.</div>`}
    ${state && !state.tmdb && html`<div class="set-result is-error">TMDb isn't configured, so releases can't be matched.</div>`}
    ${state?.error && html`<div class="set-result is-error">${state.error}</div>`}
    ${state?.matching && html`<div class="add-progress" role="status"><span>Matching ${state.matchDone} of ${state.matchTotal}</span>
      <div><span style=${`width:${state.matchTotal ? (state.matchDone / state.matchTotal) * 100 : 0}%`}></span></div></div>`}
    ${settling > 0 && active.id !== "busy" && html`<button type="button" class="add-settling" onClick=${() => replaceQuery({ tab: "busy" })}>
      <span class="dot-spinner"></span> ${settling === 1 ? "1 download is" : `${settling} downloads are`} still being written and will appear here when finished
    </button>`}
    ${state && html`<${JobsPanel} jobs=${state.jobs || []} onOpen=${setOpenId} onCancel=${async (id) => {
      await api(`/api/inbox/jobs/${id}/cancel`, { method: "POST" }).catch((e) => toast(`Not cancelled: ${e.message}`, { tone: "error" }));
      load();
    }} />`}
    <div class="add-bar">
      <nav class="tabs" aria-label="Inbox">
        ${TABS.map((t) => html`<button type="button" key=${t.id} class=${cx("tab", t.id === active.id && "is-active")} aria-current=${t.id === active.id ? "true" : undefined}
          onClick=${() => replaceQuery({ tab: t.id === "new" ? "" : t.id })}>${t.label} <span class="count">${count(t)}</span></button>`)}
      </nav>
      <input class="add-filter" type="search" placeholder="Filter" aria-label="Filter this list" value=${filter} onInput=${(e) => replaceQuery({ q: e.currentTarget.value })} />
    </div>
    ${!state && !error ? html`<div class="set-loading"></div>`
      : state && !rows.length ? html`<${Empty} title=${state.scanning ? "Scanning…" : "Nothing here"} />`
      : html`<${BatchBar} tab=${active.id} rows=${rows} selected=${selected} setSelected=${setSelected} busy=${batching} onRun=${(action) => runBatch(action, rows.filter((r) => selected.has(r.id)).map((r) => r.id))} />
        <ul class="inbox-list">${rows.slice(0, shown).map((r, i) => html`<${ReleaseRow} key=${r.id} release=${r} onOpen=${setOpenId} cursor=${i === cursor} selected=${selected.has(r.id)} onSelect=${selectOne} />`)}</ul>`}
    <div ref=${sentinel} class="sentinel" aria-hidden="true"></div>
    ${openId && html`<${ReleaseDialog} key=${openId} id=${openId} jobs=${state?.jobs || []} onClose=${() => setOpenId(null)} onChanged=${load} />`}
    ${upkeep && html`<${UpkeepDialog} onClose=${() => setUpkeep(false)} />`}
    ${browsing && html`<${BrowseDialog} onClose=${() => setBrowsing(false)} onAdded=${(id) => { setBrowsing(false); load(); setOpenId(id); }} />`}
  </main>`;
}
