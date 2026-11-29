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

async function request(path, options) {
  const response = await fetch(api + path, { cache: "no-store", ...options });
  const body = await response.json();
  if (!response.ok) throw new Error(body.error || ("HTTP " + response.status));
  return body;
}

function fillSelect(select, values) {
  const current = select.value;
  select.replaceChildren(...values.map((value) => new Option(value, value)));
  if (values.includes(current)) select.value = current;
}

function updateMetrics() {
  fillSelect(byId("metric"), series.filter((row) => row.source === byId("source").value).map((row) => row.name));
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
  const min = Math.min(...values), max = Math.max(...values);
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

async function history() {
  const id = ++historyRequest;
  const source = byId("source").value, name = byId("metric").value;
  const row = series.find((series) => series.source === source && series.name === name);
  byId("value").textContent = row ? number.format(row.latest.value) : "—";
  byId("sample-time").textContent = row ? formatTime(row.latest.observed_at) : "";
  let next = [];
  if (row) {
    const from = new Date(Date.now() - Number(byId("range").value) * 60000).toISOString();
    next = await request("/series/" + encodeURIComponent(source) + "/" + encodeURIComponent(name) + "/history?from=" + encodeURIComponent(from) + "&limit=1000");
  }
  if (id !== historyRequest) return;
  points = next;
  byId("points").replaceChildren(...points.slice(-10).reverse().map((point) => tableRow([formatTime(point.observed_at), number.format(point.value)])));
  draw();
}

function condition(rule) {
  return (rule.operator === "gt" ? "> " : "< ") + number.format(rule.threshold);
}

function showAlerts(alerts, active) {
  byId("active-count").textContent = active.length === 100 ? "100+" : active.length;
  const rows = alerts.filter((alert) => !byId("active-only").checked || !alert.resolved_at);
  byId("alerts").replaceChildren(...rows.map((alert) => {
    const row = tableRow(["", alert.rule.source + " / " + alert.rule.metric, condition(alert.rule),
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
    fillSelect(byId("source"), [...new Set(series.map((row) => row.source))]);
    updateMetrics();
    showAlerts(byId("active-only").checked ? active : alerts, active);
    byId("rules").replaceChildren(...rules.map((rule) => {
      const li = document.createElement("li");
      li.textContent = rule.source + " / " + rule.metric + " " + condition(rule);
      return li;
    }));
    await history();
    byId("updated").textContent = "Обновлено в " + shortTime.format(new Date());
    byId("error").hidden = true;
  } catch (error) { showError(error); }
  finally { busy = false; }
}

byId("source").addEventListener("change", () => { updateMetrics(); history().catch(showError); });
byId("metric").addEventListener("change", () => history().catch(showError));
byId("range").addEventListener("change", () => history().catch(showError));
byId("active-only").addEventListener("change", refresh);
new ResizeObserver(draw).observe(byId("plot"));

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
