"use strict";

const $ = selector => document.querySelector(selector);
const labels = document.querySelectorAll("[data-en]");
labels.forEach(node => node.dataset.zh = node.textContent);
let english = false;
const t = (zh, en) => english ? en : zh;

const states = {
  idle: ["空闲", "Idle"], buffering: ["缓冲中", "Buffering"], playing: ["播放中", "Playing"],
  paused: ["暂停", "Paused"], ended: ["已播完", "Ended"], error: ["出错", "Error"]
};
const errors = {
  400: ["参数无效，请重新选择。", "Invalid request. Check your selection."],
  401: ["请重新输入管理员密钥。", "Please re-enter the admin key."],
  409: ["音箱状态已变化，请等待同步后重试。", "State changed. Wait for an update and try again."],
  503: ["服务暂不可用，请稍后重试。", "Service unavailable. Try again later."],
  timeout: ["请求超时，请检查连接。", "Request timed out. Check your connection."],
  response: ["状态数据无效。", "Invalid speaker status."],
  server: ["请求失败，请检查服务端。", "Request failed. Check the server."],
  network: ["连接中断，请检查网络。", "Connection lost. Check your network."]
};
// 同时保留固件错误码和可执行的处理建议，只有当前代号的回报参与提示。
function playbackIssue(device) {
  if (!device || device.error === "none" || device.generation !== state.generation) return "";
  switch (device.error) {
    case "connect": case "headers": case "read": case "server_busy":
      return t("音频传输暂时中断，设备会从缓存末尾重试。请检查网络与服务端。", "Stream interrupted. Retrying after the last buffered packet. Check the network and server.");
    case "unauthorized":
      return t("音频请求未获授权，请核对设备密钥和代理设置。", "Stream unauthorized. Check the device key and proxy.");
    case "not_found":
      return t("找不到曲目，请确认媒体目录并重新选择。", "Track missing. Check the media directory and select a track again.");
    case "range": case "etag": case "length": case "redirect": case "http_status":
      return t("媒体响应不符合续传要求，请检查文件版本、代理和响应头后重播。", "Unexpected media response. Check the file version, proxy and range headers before replaying.");
    case "decode": case "decoder_reset":
      return t("音频解码失败，请重新导入曲目后再试。", "Decode failed. Import the track again and retry.");
    case "speaker":
      return t("扬声器输出失败，请检查板型、供电和串口日志。", "Speaker output failed. Check board, power and serial logs.");
    case "psram": case "output_task": case "fetch_task": case "decoder":
      return t("播放器初始化失败，请检查 PSRAM 和任务内存后重启。", "Player initialization failed. Check PSRAM and task memory, then restart.");
    default:
      return t("请根据错误码查看串口日志。", "Check the error code in the serial log.");
  }
}

const metrics = {
  state: ["播放状态", "Playback"], generation: ["播放代号", "Generation"], volume: ["音量", "Volume"],
  playedMs: ["已播放", "Elapsed"], bufferedMs: ["已缓冲", "Buffered"], retries: ["重试次数", "Retries"],
  underruns: ["播放断供次数", "Underruns"], listening: ["正在聆听", "Listening"],
  wakes: ["唤醒次数", "Wake events"], clips: ["削波次数", "Clips"], error: ["错误码", "Error code"]
};
const levels = {
  mic1: ["麦克风 1", "Mic 1"], mic2: ["麦克风 2", "Mic 2"],
  ref: ["硬件回采", "Reference"], clean: ["处理后", "Processed"]
};

let key = "";
let state = null;
let currentRequest;
let timer;
let busy = false;
let adjusting = false;
let failure = "";
let action = "";
let rows = new Map();

// 曲目按钮共用动作名称，切换语言时只改这一处。
const playLabel = element("span", "播放");
playLabel.id = "play-label";
playLabel.hidden = true;
$("#library").append(playLabel);

// 长曲目保留小时，未收到的播放时间不显示为零。
function duration(ms) {
  const seconds = Math.floor(ms / 1000);
  const pad = n => String(n).padStart(2, "0");
  const hours = Math.floor(seconds / 3600);
  return (hours ? hours + ":" : "") + pad(Math.floor(seconds / 60) % 60) + ":" + pad(seconds % 60);
}

function element(tag, text) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}

// 先在离线节点中构建整个新曲库，校验失败时保留原来的列表和版本。
function replaceTracks(tracks) {
  if (!Array.isArray(tracks)) throw "response";
  const next = new Map();
  const list = document.createDocumentFragment();
  for (const track of tracks) {
    if (typeof track?.title !== "string" || !track.id || next.has(track.id)) throw "response";
    const item = element("li");
    const button = element("button");
    const title = element("span", track.title);
    title.id = "track-title-" + next.size;
    const length = element("span", duration(track.durationMs));
    length.className = "duration";
    button.append(title, length);
    button.setAttribute("aria-labelledby", playLabel.id + " " + title.id);
    button.onclick = () => control("play", {track: track.id});
    button.dataset.id = track.id;
    item.append(button);
    list.append(item);
    next.set(track.id, {track, button});
  }
  const focused = document.activeElement?.dataset.id;
  rows = next;
  $("#tracks").replaceChildren(list);
  $("#empty").hidden = rows.size !== 0;
  $("#count").textContent = rows.size;
  rows.get(focused)?.button.focus({preventScroll: true});
}

// 版本一致才复用列表。无版本的旧响应必须携带完整曲库。
function acceptSnapshot(result) {
  if (typeof result?.online !== "boolean" || typeof result.playing !== "boolean" ||
      !Number.isInteger(result.generation) || !Number.isInteger(result.volume)) throw "response";
  const version = result.catalogVersion;
  if (version !== undefined && (typeof version !== "string" || !/^[0-9a-f]{64}$/.test(version))) throw "response";
  if (version && version === state?.catalogVersion) {
    result.tracks = state.tracks;
  } else {
    replaceTracks(result.tracks);
  }
  if (result.tracks !== state?.tracks || result.selected !== state?.selected) {
    rows.get(state?.selected)?.button.removeAttribute("aria-current");
    rows.get(result.selected)?.button.setAttribute("aria-current", "true");
  }
  state = result;
}

function renderScan() {
  // 指令处理中统一暂停曲库交互，无需逐个禁用曲目按钮。
  if ($("#library").inert !== busy) $("#library").inert = busy;
  const s = state.scan;
  const enabled = s && s.state !== "disabled";
  $("#scan").hidden = !enabled;
  $("#scan").disabled = busy || s?.state === "running" || s?.state === "pending";
  const note = !enabled ? t("独立模式。请导入定长包后重启。", "Standalone mode. Restart after importing prepared tracks.")
    : s.state === "error" ? t("扫描失败，请检查音频目录权限或其他扫描任务。", "Scan failed. Check source permissions or other scan jobs.")
    : s.state === "protected" ? t("没有找到有效音频，已保留上次曲库。请检查挂载和格式。", "No valid media found. Previous library kept. Check the mount and format.")
    : s.state === "done" ? t(`新增或更新 ${s.imported} · 复用 ${s.reused} · 失败 ${s.failed} · 保留旧版 ${s.retained}`,
        `Imported ${s.imported} · Reused ${s.reused} · Failed ${s.failed} · Retained ${s.retained}`)
    : t("正在扫描并转换音频，完成后自动更新曲库…", "Scanning and converting audio. Tracks will refresh automatically…");
  if ($("#scan-status").textContent !== note) $("#scan-status").textContent = note;
}

function renderReport(online) {
  const d = state.device;
  $("#online").classList.toggle("connected", online);
  const status = failure ? t("连接异常", "Connection issue")
    : online ? t("音箱在线", "Online") : t("音箱离线", "Offline");
  if ($("#online").textContent !== status) $("#online").textContent = status;
  const seconds = Math.floor(state.ageMs / 1000);
  $("#age").textContent = !d || seconds < 0 ? t("尚未收到设备回报", "No device report yet")
    : failure ? t("以下为断开前的数据", "Last known values")
    : t("上次回报 · " + seconds + " 秒前", "Last report · " + seconds + " s ago");
  const sync = d && d.generation !== state.generation
    ? t("设备回报的播放代号与当前目标不一致。", "Playback generation differs from the target.") : "";
  if ($("#sync").textContent !== sync) $("#sync").textContent = sync;
  const values = d ? {
    ...d, state: Object.hasOwn(states, d.state) ? t(...states[d.state]) : d.state,
    volume: d.volume + " / 60", playedMs: duration(d.playedMs), bufferedMs: d.bufferedMs + " ms",
    listening: d.listening ? t("是", "Yes") : t("否", "No"),
    error: d.error === "none" ? t("无", "None") : d.error
  } : {};
  $("#metrics").replaceChildren();
  for (const [id, label] of Object.entries(metrics)) {
    $("#metrics").append(element("dt", t(...label)), element("dd", values[id] ?? "—"));
  }
  $("#levels").replaceChildren();
  for (const [id, label] of Object.entries(levels)) {
    const row = element("label", t(...label));
    row.className = "level";
    const meter = element("meter");
    meter.max = 32768;
    meter.value = d?.[id] ?? 0;
    meter.hidden = !d;
    row.append(d ? meter : element("span"), element("span", d?.[id] ?? "—"));
    $("#levels").append(row);
  }
}

function render() {
  $("#login button").disabled = busy;
  $("#login button span").textContent = !state && busy ? t("正在验证…", "Signing in…") : t("进入控制台", "Sign in");
  $("#key").disabled = busy;
  $("#loginError").textContent = !state && failure ? t(...errors[failure]) : "";
  $("#error").textContent = state && failure ? t(...errors[failure]) : "";
  if (!state) return;

  const track = rows.get(state.selected)?.track;
  const online = state.online && !failure;
  const replay = track && state.device?.generation === state.generation && ["ended", "error"].includes(state.device.state);
  $("#generation").textContent = "#" + state.generation;
  $("#target").textContent = !track ? t("停止", "Stopped") : state.playing ? t("播放", "Play") : t("暂停", "Pause");
  $("#name").textContent = track?.title ?? state.tracks[0]?.title ?? t("暂无曲目", "No tracks");
  action = !track || replay ? "play" : state.playing ? "pause" : "resume";
  $("#symbol").setAttribute("d", action === "pause" ? "M5 4h5v16H5zM14 4h5v16h-5z" : "M6 3l15 9L6 21Z");
  $("#toggle span").textContent = action === "pause" ? t("暂停", "Pause")
    : action === "resume" ? t("继续", "Resume") : replay ? t("重播", "Replay") : t("播放", "Play");
  $("#toggle").disabled = busy || !state.tracks.length;
  $("#stop").disabled = busy || !state.selected;
  $("#volume").disabled = busy;
  if (!adjusting) $("#volume").value = state.volume;
  $("#value").textContent = $("#volume").value + " / 60";

  const note = busy ? t("正在提交…", "Sending…")
    : failure ? t("显示上次同步状态，正在重新获取。", "Showing last known values. Reconnecting.")
    : !online ? t("音箱离线，重新连接后将应用目标状态。", "Offline. The speaker will apply this target when it reconnects.")
    : playbackIssue(state.device) || t("播放与音量为目标值，实际状态见设备诊断。", "Check device diagnostics for actual playback and volume.");
  if ($("#notice").textContent !== note) $("#notice").textContent = note;
  renderScan();
  renderReport(online);
}

function logout(reason = "") {
  clearTimeout(timer);
  currentRequest?.abort();
  currentRequest = null;
  key = "";
  state = null;
  rows.clear();
  busy = adjusting = false;
  failure = reason;
  $("#login").reset();
  $("#key").value = "";
  $("#key").setAttribute("aria-invalid", String(reason === 401));
  $("#console").hidden = $("#logout").hidden = true;
  $("#welcome").hidden = false;
  $("#tracks").replaceChildren();
  $("#name").textContent = "";
  $("#metrics").replaceChildren();
  $("#levels").replaceChildren();
  render();
  $("#key").focus();
}

// 指令优先于轮询。旧响应即使在注销、重新登录后才到达，也不能更新页面。
async function request(body) {
  clearTimeout(timer);
  currentRequest?.abort();
  const controller = new AbortController();
  currentRequest = controller;
  const timeout = setTimeout(() => controller.abort(), 8000);
  const login = !state;
  const trigger = document.activeElement;
  busy = login || !!body;
  if (busy) render();
  try {
    const headers = {Authorization: "Bearer " + key};
    if (state?.catalogVersion) headers["X-ClearTone-Catalog"] = state.catalogVersion;
    const response = await fetch(body ? "/api/control" : "/api/state", {
      method: body ? "POST" : "GET", body, signal: controller.signal,
      cache: "no-store", redirect: "error", headers
    });
    if (!response.ok) throw response.status in errors ? response.status : "server";
    const result = await response.json();
    if (currentRequest !== controller) return;
    acceptSnapshot(result);
    failure = "";
    if (login) {
      $("#welcome").hidden = true;
      $("#console").hidden = $("#logout").hidden = false;
      $("#console h1").focus();
    }
  } catch (error) {
    if (currentRequest !== controller) return;
    failure = controller.signal.aborted ? "timeout" : error instanceof SyntaxError ? "response"
      : Object.hasOwn(errors, error) ? error : "network";
    if (login || failure === 401) logout(failure);
  } finally {
    clearTimeout(timeout);
    if (currentRequest === controller) {
      busy = false;
      render();
      // 提交期间禁用控件会丢失焦点。用户已主动离开时不抢回。
      if (body && document.activeElement === document.body) {
        const target = trigger.isConnected ? trigger : rows.get(trigger.dataset.id)?.button;
        (!target || target.disabled ? $("#toggle") : target).focus({preventScroll: true});
      }
      timer = setTimeout(() => request(), 2000);
    }
  }
}

function control(command, params = {}) {
  if (!busy && state) request(new URLSearchParams({action: command, ...params}));
}

$("#login").onsubmit = event => {
  event.preventDefault();
  if (busy) return;
  key = $("#key").value;
  $("#key").value = "";
  $("#key").removeAttribute("aria-invalid");
  failure = "";
  request();
};
$("#logout").onclick = () => logout();
window.addEventListener("pagehide", () => logout());
$("#lang").onclick = () => {
  english = !english;
  document.documentElement.lang = english ? "en" : "zh-CN";
  document.title = "ClearTone · " + t("音箱控制台", "Speaker console");
  $("#lang").lang = english ? "zh-CN" : "en";
  $("#lang span").textContent = t("English", "中文");
  labels.forEach(node => node.textContent = english ? node.dataset.en : node.dataset.zh);
  playLabel.textContent = t("播放", "Play");
  render();
};
$("#toggle").onclick = () => control(action, action === "play" ? {track: state.selected || state.tracks[0].id} : {});
$("#stop").onclick = () => control("stop");
$("#scan").onclick = () => control("scan");
$("#volume").oninput = event => {
  adjusting = true;
  $("#value").textContent = event.target.value + " / 60";
};
$("#volume").onchange = event => {
  adjusting = false;
  control("volume", {value: event.target.value});
};
$("#volume").onblur = () => { adjusting = false; };
