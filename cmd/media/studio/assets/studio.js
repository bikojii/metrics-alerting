"use strict";
const id = (name) => document.getElementById(name);
const audio = id("audio");
const choices = [...document.querySelectorAll(".track")];
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
const wave = id("wave");
let current = 0;
let frame = 0;
const timestamp = (seconds) => Math.floor(seconds / 60) + ":" + String(Math.floor(seconds % 60)).padStart(2, "0");
const url = () => "/media/" + encodeURIComponent(choices[current].dataset.file);

function renderWave(t = 0) {
  const scale = devicePixelRatio || 1;
  const width = wave.clientWidth, height = wave.clientHeight;
  if (!width || !height) return;
  if (wave.width !== Math.round(width * scale) || wave.height !== Math.round(height * scale)) {
    wave.width = Math.round(width * scale);
    wave.height = Math.round(height * scale);
  }
  const ctx = wave.getContext("2d");
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  ctx.clearRect(0, 0, width, height);
  for (let i = 0; i < 70; i++) {
    const x = width * (.1 + .8 * i / 69);
    const envelope = Math.sin(Math.PI * i / 69) ** 1.3;
    const amplitude = height * (.025 + .26 * envelope * Math.abs(Math.sin(i * (.2 + current * .035) + t) * Math.cos(i * .37 - t / 2)));
    ctx.fillStyle = i / 69 <= audio.currentTime / (audio.duration || 1) ? "#fff8ff" : "#fae1ffb3";
    ctx.fillRect(x, height / 2 - amplitude / 2, Math.max(1, width / 255), amplitude);
  }
}
function animate(time) {
  renderWave(time / 620);
  frame = requestAnimationFrame(animate);
}
function playerState() {
  const playing = !audio.paused;
  id("play").textContent = playing ? "❚❚" : "▶";
  id("play").setAttribute("aria-label", playing ? "Пауза" : "Воспроизвести");
  cancelAnimationFrame(frame);
  if (playing && !reducedMotion.matches) frame = requestAnimationFrame(animate);
  else renderWave();
}
async function play() {
  try { await audio.play(); id("play-status").textContent = ""; }
  catch (error) { if (error.name !== "AbortError") id("play-status").textContent = "Не удалось воспроизвести композицию."; }
}
function select(index, start = false) {
  current = (index + choices.length) % choices.length;
  const item = choices[current].dataset;
  id("track-title").textContent = item.title;
  id("genre").textContent = item.genre;
  choices.forEach((choice, i) => choice.setAttribute("aria-current", String(i === current)));
  audio.src = url();
  id("duration").textContent = timestamp(Number(item.seconds));
  id("elapsed").textContent = "0:00";
  id("seek").value = "0";
  id("play-status").textContent = "";
  renderWave();
  if (start) void play();
}
choices.forEach((choice, i) => choice.addEventListener("click", () => {
  if (i !== current) select(i, true);
  else if (audio.paused) void play();
  else audio.pause();
}));
id("play").addEventListener("click", () => audio.paused ? play() : audio.pause());
id("prev").addEventListener("click", () => select(current - 1, !audio.paused));
id("next").addEventListener("click", () => select(current + 1, !audio.paused));
id("repeat").addEventListener("click", () => {
  audio.loop = !audio.loop;
  id("repeat").setAttribute("aria-pressed", String(audio.loop));
});
id("volume").addEventListener("input", () => { audio.volume = Number(id("volume").value); });
id("seek").addEventListener("input", () => {
  if (Number.isFinite(audio.duration)) audio.currentTime = audio.duration * Number(id("seek").value) / 100;
});
for (const event of ["play", "pause"]) audio.addEventListener(event, playerState);
audio.addEventListener("ended", () => select(current + 1, true));
audio.addEventListener("error", () => { id("play-status").textContent = "Медиасервер не смог отдать аудио."; });
audio.addEventListener("timeupdate", () => {
  id("elapsed").textContent = timestamp(audio.currentTime);
  id("seek").value = Number.isFinite(audio.duration) ? 100 * audio.currentTime / audio.duration : 0;
  if (reducedMotion.matches) renderWave();
});
new ResizeObserver(() => renderWave()).observe(wave);
audio.volume = .7;
select(0);
audio.controls = false;
document.querySelector(".player-controls").hidden = false;

const dialog = id("demo");
if (dialog) {
  const actions = [...dialog.querySelectorAll("[data-action]")];
  let pending = false;
  const controls = [
    ["cpu", "Загрузить CPU", "Остановить CPU", (state) => state.cpu],
    ["memory", "Занять 96 МБ ОЗУ", "Освободить ОЗУ", (state) => state.memory_mb > 0],
    ["disk", "Записать 32 МБ на диск", "Удалить тестовый файл", (state) => state.disk_mb > 0]
  ].map(([action, start, stop, active]) => ({ action, start, stop, active, button: dialog.querySelector('[data-action="' + action + '"]') }));
  function renderState(state) {
    for (const control of controls) {
      const active = control.active(state);
      control.button.dataset.action = control.action + (active ? "-off" : "");
      control.button.textContent = active ? control.stop : control.start;
      control.button.setAttribute("aria-pressed", String(active));
    }
    id("demo-state").textContent = "CPU: " + (state.cpu ? "нагрузка" : "выкл.") +
      " · ОЗУ: " + state.memory_mb + " МБ · Диск: " + state.disk_mb + " МБ";
  }
  async function state() {
    const response = await fetch("/demo/load", { cache: "no-store" });
    if (!response.ok) throw Error("HTTP " + response.status);
    renderState(await response.json());
  }
  function openDemo() {
    if (!dialog.open) dialog.showModal();
    state().catch((error) => { id("demo-status").textContent = error.message; });
  }
  id("open-demo").addEventListener("click", openDemo);
  addEventListener("keydown", (event) => {
    if (event.altKey && event.shiftKey && event.code === "KeyL") {
      event.preventDefault();
      openDemo();
    }
  });
  async function probe(slow) {
    const response = await fetch(url() + "?delay_ms=" + (slow ? 450 : 0) + "&probe=" + Date.now(), {
      cache: "no-store", headers: { Range: "bytes=0-4095" }
    });
    if (!response.ok) throw Error("HTTP " + response.status);
    await response.arrayBuffer();
  }
  async function act(action) {
    if (pending) return;
    pending = true;
    actions.forEach((button) => { button.disabled = true; });
    try {
      if (action === "slow") {
        await probe(true);
        id("demo-status").textContent = "Запрос с задержкой выполнен.";
      } else if (action === "error") {
        const response = await fetch("/media/unavailable", { cache: "no-store" });
        if (response.status !== 503) throw Error("Получен HTTP " + response.status);
        id("demo-status").textContent = "Получен тестовый HTTP 503.";
      } else {
        const response = await fetch("/demo/load", {
          method: "POST", headers: { "Content-Type": "application/json", "X-Studio-Demo": "1" },
          body: JSON.stringify({ action })
        });
        if (!response.ok) throw Error("HTTP " + response.status);
        renderState(await response.json());
        if (action === "stop") await probe(false);
        id("demo-status").textContent = action === "stop" ? "Нагрузка сброшена." : action.endsWith("-off") ? "Нагрузка остановлена." : "Нагрузка включена.";
      }
    } catch (error) { id("demo-status").textContent = "Команда не выполнена. " + error.message; }
    finally { pending = false; actions.forEach((button) => { button.disabled = false; }); }
  }
  actions.forEach((button) => button.addEventListener("click", () => act(button.dataset.action)));
  setInterval(() => { if (dialog.open && !pending) state().catch(() => {}); }, 3000);
}
