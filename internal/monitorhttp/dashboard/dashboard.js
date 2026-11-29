"use strict";

const byId = (id) => document.getElementById(id);
const shortTime = new Intl.DateTimeFormat("ru-RU", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
const fullTime = new Intl.DateTimeFormat("ru-RU", { dateStyle: "short", timeStyle: "medium" });
const number = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });
const formatTime = (at) => at ? fullTime.format(new Date(at)) : "—";
const api = "/api/v1";
let series = [];
let points = [];
let historyRequest = 0;
let plottedSeries = "";
const metrics = {
  app_cpu_percent: ["Процессор", "%", "Загрузка CPU медиасервера. В Compose 100 % соответствует выделенному ядру."],
  app_memory_used_mb: ["Оперативная память", "МБ", "Память медиасервера. В контейнере учитывается также файловый кэш."],
  app_memory_percent: ["Доля лимита памяти", "%", "Память медиаконтейнера относительно его лимита."],
  app_memory_limit_mb: ["Лимит памяти", "МБ", "Лимит оперативной памяти для медиаконтейнера."],
  app_demo_disk_mb: ["Тестовая запись на диск", "МБ", "Размер файла, созданного кнопкой демонстрации."],
  app_disk_percent: ["Заполненность диска", "%", "Занятое место на файловой системе медиасервера."],
  app_disk_used_mb: ["Занято на диске", "МБ", "Общий объём занятых блоков на файловой системе медиасервера."],
  app_go_heap_mb: ["Память Go", "МБ", "Объём занятых объектов в куче Go."],
  app_http_last_ms: ["Задержка ответа", "мс", "Время обработки последнего запроса к медиа."],
  app_http_mean_ms: ["Средняя задержка", "мс", "Среднее время ответа сервера с момента запуска."],
  app_http_requests_total: ["Запросы к медиа", "шт.", "Число запросов к медиаресурсам с момента запуска."],
  app_http_errors_total: ["Ошибки HTTP", "шт.", "Число ответов 4xx и 5xx с момента запуска."],
  app_media_mb_total: ["Передано данных", "МБ", "Объём ответов медиасервера с момента запуска. 1 МБ = 1 000 000 байт."],
  app_media_bytes_total: ["Передано данных", "байт", "Объём ответов медиасервера в байтах."],
  app_up: ["Доступность", "", "1 — агент получает метрики, 0 — опрос не удался."],
  host_cpu_percent: ["Процессор хоста агента", "%", ""],
  host_memory_percent: ["Память хоста агента", "%", ""],
  host_disk_percent: ["Диск хоста агента", "%", ""]
};
const primary = [
  "app_cpu_percent", "app_memory_used_mb", "app_demo_disk_mb", "app_http_last_ms",
  "app_http_requests_total", "app_media_mb_total"
];
const info = (name) => Object.hasOwn(metrics, name) ? metrics[name] : [name, "", ""];
const nameOf = (name) => info(name)[0];
const sourceName = (source) => source === "media-demo" ? "Медиастудия" : source;
const unitOf = (name) => info(name)[1];
function quantity(name, value) {
  if (name === "app_up") return value === 1 ? "Доступен" : "Недоступен";
  const unit = unitOf(name);
  return number.format(value) + (unit ? " " + unit : "");
}
function fillDatalist(id, values, labels) {
  byId(id).replaceChildren(...values.map((value) => {
    const option = document.createElement("option");
    option.value = value;
    option.label = labels(value);
    return option;
  }));
}
function ruleUnit() {
  const unit = unitOf(byId("rule-form").elements.metric.value);
  byId("threshold-label").textContent = unit ? "Порог, " + unit : "Порог";
}
function renderCards() {
  const cards = byId("metric-cards");
  const source = byId("source").value, selected = byId("metric").value;
  const focused = cards.contains(document.activeElement) ? document.activeElement.dataset.metric : null;
  const available = new Map(series.filter((item) => item.source === source).map((item) => [item.name, item]));
  const featured = primary.filter((name) => available.has(name));
  cards.hidden = featured.length === 0;
  cards.replaceChildren(...featured.map((name) => {
    const button = document.createElement("button");
    button.type = "button";
    button.title = info(name)[2];
    button.dataset.metric = name;
    button.setAttribute("aria-pressed", String(name === selected));
    const label = document.createElement("span");
    label.textContent = nameOf(name);
    const value = document.createElement("strong");
    value.textContent = quantity(name, available.get(name).latest.value);
    button.append(label, value);
    return button;
  }));
  if (focused) [...cards.children].find((button) => button.dataset.metric === focused)?.focus({ preventScroll: true });
}
byId("metric-cards").addEventListener("click", (event) => {
  const button = event.target.closest("button[data-metric]");
  if (!button) return;
  byId("metric").value = button.dataset.metric;
  loadHistory().catch(showError);
  byId("metric-cards").querySelector('[aria-pressed="true"]')?.focus();
});

async function request(path, options) {
  const response = await fetch(api + path, { cache: "no-store", ...options });
  const body = await response.json();
  if (!response.ok) throw new Error(body.error || ("HTTP " + response.status));
  return body;
}

function fillSelect(select, values, labels = (value) => value) {
  const current = select.value;
  select.replaceChildren(...values.map((value) => new Option(labels(value), value)));
  if (values.includes(current)) select.value = current;
}

function updateMetrics() {
  const names = series.filter((row) => row.source === byId("source").value).map((row) => row.name);
  const preferred = primary.filter((name) => names.includes(name));
  fillSelect(byId("metric"), [...preferred, ...names.filter((name) => !preferred.includes(name))],
    (name) => unitOf(name) ? nameOf(name) + ", " + unitOf(name) : nameOf(name));
}

function cell(text) {
  const td = document.createElement("td");
  td.textContent = text;
  return td;
}

function tableRow(values) {
  const row = document.createElement("tr");
  row.append(...values.map(cell));
  return row;
}

function draw() {
  const canvas = byId("plot");
  const width = canvas.clientWidth;
  const height = canvas.clientHeight;
  if (!width || !height) return;
  const scale = window.devicePixelRatio || 1;
  canvas.width = width * scale;
  canvas.height = height * scale;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  ctx.scale(scale, scale);
  byId("empty").hidden = points.length > 0;
  if (!points.length) return;
  const values = points.map((point) => point.value);
  const first = Date.parse(points[0].observed_at);
  const last = Date.parse(points[points.length - 1].observed_at);
  const unit = unitOf(byId("metric").value);
  const min = unit === "%" ? Math.min(0, ...values) : Math.min(...values);
  const max = unit === "%" ? Math.max(100, ...values) : Math.max(...values);
  const margin = { left: 68, right: 22, top: 16, bottom: 30 };
  const plotWidth = width - margin.left - margin.right;
  const plotHeight = height - margin.top - margin.bottom;
  if (plotWidth <= 0) return;
  // Rescale before subtracting to keep extreme finite API values drawable.
  const factor = Math.max(1, Math.abs(min), Math.abs(max));
  const low = min / factor, high = max / factor;
  const x = (point) => margin.left + (last === first ? .5 : (Date.parse(point.observed_at) - first) / (last - first)) * plotWidth;
  const y = (value) => margin.top + (high === low ? .5 : (high - value / factor) / (high - low)) * plotHeight;
  ctx.font = "11px system-ui";
  ctx.fillStyle = "#465b50";
  ctx.textAlign = "right";
  for (let step = 0; step <= 4; step++) {
    const lineY = margin.top + step * plotHeight / 4;
    ctx.strokeStyle = "#dbe4dc";
    ctx.beginPath();
    ctx.moveTo(margin.left, lineY);
    ctx.lineTo(width - margin.right, lineY);
    ctx.stroke();
    if (high !== low || step === 2) {
      const label = high === low ? max : factor * (high * (1 - step / 4) + low * step / 4);
      ctx.fillText(Math.abs(label) >= 10000 ? label.toExponential(1) : number.format(label), margin.left - 7, lineY + 4);
    }
  }
  ctx.strokeStyle = "#167b63";
  ctx.lineWidth = 2;
  ctx.beginPath();
  points.forEach((point, i) => {
    if (i === 0) ctx.moveTo(x(point), y(point.value));
    else ctx.lineTo(x(point), y(point.value));
  });
  ctx.stroke();
  if (points.length === 1) {
    ctx.fillStyle = "#167b63";
    ctx.beginPath();
    ctx.arc(x(points[0]), y(points[0].value), 4, 0, 2 * Math.PI);
    ctx.fill();
  }
  ctx.fillStyle = "#465b50";
  ctx.textAlign = "left";
  ctx.fillText(shortTime.format(new Date(first)), margin.left, height - 9);
  ctx.textAlign = "right";
  if (last !== first) ctx.fillText(shortTime.format(new Date(last)), width - margin.right, height - 9);
}

async function loadHistory() {
  const id = ++historyRequest;
  const source = byId("source").value, name = byId("metric").value;
  const row = series.find((series) => series.source === source && series.name === name);
  byId("value").textContent = row ? quantity(name, row.latest.value) : "—";
  byId("metric-description").textContent = info(name)[2];
  byId("rule-for-metric").hidden = !row;
  byId("plot").setAttribute("aria-label", name ? "График: " + nameOf(name) : "График выбранной метрики");
  renderCards();
  byId("sample-time").textContent = row ? formatTime(row.latest.observed_at) : "";
  let next = [];
  if (row) {
    const from = new Date(Date.now() - Number(byId("range").value) * 60000).toISOString();
    next = await request("/series/" + encodeURIComponent(source) + "/" + encodeURIComponent(name) + "/history?from=" + encodeURIComponent(from) + "&limit=1000");
  }
  if (id !== historyRequest) return;
  points = next;
  byId("points").replaceChildren(...points.slice(-10).reverse().map((point) => tableRow([formatTime(point.observed_at), quantity(name, point.value)])));
  draw();
}

function condition(rule) {
  const unit = unitOf(rule.metric);
  return (rule.operator === "gt" ? "> " : "< ") + number.format(rule.threshold) + (unit ? " " + unit : "");
}

function showAlerts(alerts, active) {
  byId("active-count").textContent = active.length === 100 ? "100+" : active.length;
  const rows = alerts.filter((alert) => !byId("active-only").checked || !alert.resolved_at);
  byId("alerts").replaceChildren(...rows.map((alert) => {
    const row = tableRow(["", sourceName(alert.rule.source) + " / " + nameOf(alert.rule.metric), condition(alert.rule),
      formatTime(alert.opened_at), formatTime(alert.resolved_at)]);
    const state = document.createElement("span");
    state.className = alert.resolved_at ? "status" : "status active";
    state.textContent = alert.resolved_at ? "Закрыт" : "Активен";
    row.firstChild.append(state);
    return row;
  }));
  if (!rows.length) byId("alerts").append(tableRow(["Нет инцидентов"]));
}

let busy = false;
function showError(error) {
  byId("error").textContent = "Ошибка загрузки. " + error.message;
  byId("error").hidden = false;
}

async function refresh() {
  if (busy) return;
  busy = true;
  try {
    const [catalog, alerts, active, rules] = await Promise.all([
      request("/series"), request("/alerts"), request("/alerts?active=true"), request("/rules")
    ]);
    series = catalog;
    const sources = [...new Set(series.map((row) => row.source))];
    fillSelect(byId("source"), sources, sourceName);
    fillDatalist("known-sources", sources, sourceName);
    fillDatalist("known-metrics", [...new Set(series.map((row) => row.name))], nameOf);
    updateMetrics();
    showAlerts(byId("active-only").checked ? active : alerts, active);
    byId("rules").replaceChildren(...rules.map((rule) => {
      const li = document.createElement("li");
      li.textContent = sourceName(rule.source) + " / " + nameOf(rule.metric) + " " + condition(rule);
      return li;
    }));
    await loadHistory();
    byId("updated").textContent = "Обновлено в " + shortTime.format(new Date());
    byId("error").hidden = true;
  } catch (error) { showError(error); }
  finally { busy = false; }
}

byId("source").addEventListener("change", () => { updateMetrics(); loadHistory().catch(showError); });
byId("metric").addEventListener("change", () => loadHistory().catch(showError));
byId("range").addEventListener("change", () => loadHistory().catch(showError));
byId("active-only").addEventListener("change", refresh);
new ResizeObserver(draw).observe(byId("plot"));

byId("rule-form").elements.metric.addEventListener("input", ruleUnit);
byId("rule-for-metric").addEventListener("click", () => {
  const form = byId("rule-form");
  form.elements.source.value = byId("source").value;
  form.elements.metric.value = byId("metric").value;
  ruleUnit();
  form.elements.threshold.focus();
});

byId("rule-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const input = new FormData(form);
  const button = form.querySelector("button");
  button.disabled = true;
  try {
    const token = input.get("token");
    const headers = { "Content-Type": "application/json" };
    if (token) headers.Authorization = "Bearer " + token;
    await request("/rules", { method: "POST", headers, body: JSON.stringify({
      source: input.get("source"), metric: input.get("metric"),
      operator: input.get("operator"), threshold: Number(input.get("threshold"))
    }) });
    byId("rule-message").textContent = "Правило создано. Оно действует со следующего измерения.";
    form.elements.token.value = "";
    await refresh();
  } catch (error) {
    byId("rule-message").textContent = "Не удалось создать правило. " + error.message;
  } finally { button.disabled = false; }
});

refresh();
setInterval(refresh, 4000);
