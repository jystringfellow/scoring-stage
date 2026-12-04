"use strict";

const pollEvery = 2000;
const maxTerminalLines = 1000;
const maxTailTrim = 8;
const followSlack = 16;
const expanded = new Set();
const openTails = new Set();
const terminalLogs = new Map();
const tailScroll = new Map();
const graphPick = {};
const linkedOpen = new Set();
const restingOrder = ["stopped", "gone"];
const themeKey = "stage-hall-mode";
const guideKey = "stage-hall-guide";
const sessionOrder = ["working", "waiting", "idle", "exited", "unknown"];
let graphSlug = "";
let pendingGraph = "";
let runsRepository = "";
let pendingRuns = "";
let showResting = false;
let latest = null;
let drawnStages = "";
const graphState = {
  slug: "",
  pickedId: "",
  sessionKey: "",
  treeKey: "",
  headKey: "",
  commandsKey: "",
  following: true,
  unread: 0,
  renderedBase: 0,
  renderedLines: [],
  treeEl: null,
  agentEl: null,
  headEl: null,
  barEl: null,
  countEl: null,
  followBtn: null,
  termSlot: null,
  preEl: null,
  commandsEl: null,
};

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined && text !== null) {
    node.textContent = String(text);
  }
  if (className) {
    node.className = className;
  }
  return node;
}

function stateClass(state) {
  return "state-" + String(state || "unknown").replace(/[^a-z_]/g, "");
}

function words(state) {
  return String(state || "unknown").replace(/_/g, " ");
}

function stateText(state, raw) {
  return raw ? words(state) + " (" + raw + ")" : words(state);
}

function count(number, noun) {
  return number + " " + noun + (number === 1 ? "" : "s");
}

function shortCount(value) {
  if (value >= 1e12) {
    return ">999G";
  }
  if (value >= 1e9) {
    return (value / 1e9).toFixed(1) + "G";
  }
  if (value >= 1e6) {
    return (value / 1e6).toFixed(1) + "M";
  }
  if (value >= 1e3) {
    return (value / 1e3).toFixed(0) + "k";
  }
  return Number(value).toFixed(0);
}

function activityText(stage) {
  return stage.summary.activity === "-" ? "" : stage.summary.activity;
}

function remembered(key) {
  try {
    return localStorage.getItem(key);
  } catch (error) {
    return null;
  }
}

function remember(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch (error) {
    return;
  }
}

function addSection(parent, title) {
  parent.appendChild(el("h3", title));
  const list = el("ul");
  parent.appendChild(list);
  return list;
}

function copyButton(command) {
  const button = el("button", "Copy", "copy");
  button.type = "button";
  button.setAttribute("aria-label", "Copy " + command);
  button.addEventListener("click", () => {
    if (typeof navigator === "undefined" || !navigator.clipboard) {
      button.textContent = "Select it";
      return;
    }
    navigator.clipboard.writeText(command).then(
      () => {
        button.textContent = "Copied";
      },
      () => {
        button.textContent = "Select it";
      },
    );
  });
  return button;
}

function addCommand(parent, command, why) {
  const line = el("div", null, "command");
  line.appendChild(el("code", command));
  if (why) {
    line.appendChild(el("span", why, "why"));
  }
  line.appendChild(copyButton(command));
  parent.appendChild(line);
}

function addTile(parent, label, value, note, className) {
  const tile = el("div", null, className ? "tile " + className : "tile");
  tile.appendChild(el("span", label, "label"));
  tile.appendChild(el("span", value, "value"));
  tile.appendChild(el("span", note, "note"));
  parent.appendChild(tile);
}

function isLive(stage) {
  return stage.state === "running" && !stage.remembered;
}

function drawTiles(view) {
  const tiles = document.getElementById("tiles");
  tiles.replaceChildren();
  tiles.hidden = !view.stages.length;
  if (!view.stages.length) {
    return;
  }
  const live = view.stages.filter(isLive);
  const needing = view.stages.filter((stage) => stage.attention.length);
  const states = {};
  let sessions = 0;
  for (const stage of live) {
    for (const session of stage.sessions.items || []) {
      sessions += 1;
      states[session.state] = (states[session.state] || 0) + 1;
    }
  }
  const rank = (state) => (sessionOrder.includes(state) ? sessionOrder.indexOf(state) : sessionOrder.length);
  const breakdown = Object.keys(states).sort((a, b) => rank(a) - rank(b)).map((state) => states[state] + " " + words(state));
  const board = view.scoreboard || [];
  const total = (key) => board.reduce((sum, row) => sum + row[key], 0);
  addTile(tiles, "Running", live.length, "of " + count(view.stages.length, "stage"));
  addTile(tiles, "Needs you", needing.length, needing.slice(0, 2).map((stage) => stage.slug + ": " + stage.attention.join(", ")).join("; ") || "nothing waiting", needing.length ? "needs" : "");
  addTile(tiles, "Sessions", sessions, breakdown.join(" · ") || "none running");
  addTile(tiles, "Finished runs", total("runs"), total("succeeded") + " succeeded · " + total("failed") + " failed");
}

function addStage(list, stage) {
  const open = expanded.has(stage.slug);
  const article = el("article", null, stage.attention.length ? "stage attention" : "stage");
  const head = el("button", null, "stage-head");
  head.type = "button";
  head.setAttribute("aria-expanded", open ? "true" : "false");
  head.addEventListener("click", () => {
    if (expanded.has(stage.slug)) {
      expanded.delete(stage.slug);
    } else {
      expanded.add(stage.slug);
    }
    render(latest);
  });
  const arrow = el("span", open ? "▾" : "▸", "arrow");
  arrow.setAttribute("aria-hidden", "true");
  head.appendChild(arrow);
  head.appendChild(el("span", null, "dot " + stateClass(stage.state)));
  head.appendChild(el("span", stage.slug, "slug"));
  head.appendChild(el("span", words(stage.state), stateClass(stage.state)));
  for (const reason of stage.attention) {
    head.appendChild(el("span", reason, "badge"));
  }
  head.appendChild(el("span", stage.repository ? stage.repository + (stage.base_branch ? "@" + stage.base_branch : "") : "no task", "repo"));
  head.appendChild(el("span", null, "spacer"));
  head.appendChild(el("span", stage.remembered ? stage.summary.sessions + " (last read)" : stage.summary.sessions, "sessions"));
  const used = parseInt(stage.summary.disk, 10);
  if (!Number.isNaN(used)) {
    const disk = el("span", null, "disk");
    const meter = el("span", null, "meter");
    const fill = el("span");
    fill.style.width = Math.max(0, Math.min(100, used)) + "%";
    meter.appendChild(fill);
    disk.appendChild(meter);
    disk.appendChild(el("span", "disk " + stage.summary.disk));
    head.appendChild(disk);
  }
  head.appendChild(el("span", stage.summary.age, "age"));
  article.appendChild(head);

  const line = el("div", null, "activity-line");
  const activity = activityText(stage);
  line.appendChild(el("span", activity || "No activity reported", activity && !stage.remembered ? "activity" : "activity muted"));
  const stepped = (stage.activities || []).find((activity) => activity.steps && activity.steps.length);
  if (stepped) {
    for (const step of stepped.steps) {
      const mark = step.state === "done" ? "✓ " : step.state === "active" ? "● " : "○ ";
      line.appendChild(el("span", mark + step.name, "step step-" + String(step.state).replace(/[^a-z]/g, "")));
    }
  }
  line.appendChild(el("span", null, "spacer"));
  const graph = el("button", "Graph", "open-graph");
  graph.type = "button";
  graph.dataset.slug = stage.slug;
  graph.setAttribute("aria-haspopup", "dialog");
  graph.setAttribute("aria-label", "Open the graph of " + stage.slug);
  graph.addEventListener("click", () => openGraph(stage.slug));
  line.appendChild(graph);
  article.appendChild(line);

  if (open) {
    const detail = el("div", null, "detail");
    addDetails(detail, stage);
    article.appendChild(detail);
  }
  list.appendChild(article);
}

function addDetails(parent, stage) {
  if (stage.remembered) {
    parent.appendChild(el("p", "Not running. This is what the hall last read, at " + stage.remembered + "; none of it is live.", "muted"));
  }
  if (stage.read && stage.read.error) {
    parent.appendChild(el("p", "The last read failed: " + stage.read.error, "error"));
  } else if (stage.read) {
    parent.appendChild(el("p", "Read at " + stage.read.at + " in " + stage.read.took_ms + " ms", "muted"));
  }
  if (stage.global_secrets && stage.global_secrets.length) {
    parent.appendChild(el("p", "sbx applies its global secrets to this stage, whatever its config says: " + stage.global_secrets.join(", ")));
  }
  if (stage.sessions.detail) {
    parent.appendChild(el("p", stage.sessions.detail, "muted"));
  }
  for (const failure of stage.provider_errors || []) {
    parent.appendChild(el("p", failure.provider + ": " + failure.error, "error"));
  }
  for (const activity of stage.activities || []) {
    addActivity(parent, stage, activity);
  }
  for (const earlier of stage.earlier_activities || []) {
    addActivity(parent, stage, earlier.activity, earlier.last_seen_at);
  }
  if (stage.unclaimed_sessions.length) {
    const list = addSection(parent, "Sessions");
    for (const session of stage.unclaimed_sessions) {
      addSession(list, stage, session);
    }
  }
  if (!stage.read && !stage.activities.length && !stage.unclaimed_sessions.length) {
    parent.appendChild(el("p", "Not read: stage reads only running stages it has a task for.", "muted"));
  }
  if (isLive(stage)) {
    parent.appendChild(el("h3", "In your terminal"));
    parent.appendChild(el("p", "The hall shows these commands and never runs them.", "muted"));
    addCommand(parent, "stage shell " + stage.slug, "a login shell in the repository");
    addCommand(parent, "stage ship " + stage.slug, "review its commit, then push it");
  } else if (stage.state === "gone") {
    parent.appendChild(el("p", "Its sandbox and task are gone. The hall keeps this last view for [hall] keep in your config.toml, 30 days by default, then forgets it.", "muted"));
  } else {
    parent.appendChild(el("h3", "In your terminal"));
    parent.appendChild(el("p", "The hall shows this command and never runs it.", "muted"));
    addCommand(parent, "stage down " + stage.slug, "keep its takes, then remove the sandbox and its scratch clone");
  }
}

function isAtBottom(element) {
  return element.scrollHeight - element.scrollTop - element.clientHeight <= followSlack;
}

function sameLines(a, b) {
  if (a.length !== b.length) {
    return false;
  }
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) {
      return false;
    }
  }
  return true;
}

function overlapLength(history, historyEnd, snapshot) {
  const limit = Math.min(historyEnd, snapshot.length);
  for (let len = limit; len >= 1; len--) {
    let match = true;
    let hasNonEmpty = false;
    for (let i = 0; i < len; i++) {
      const line = history[historyEnd - len + i];
      if (line !== snapshot[i]) {
        match = false;
        break;
      }
      if (line !== "") {
        hasNonEmpty = true;
      }
    }
    if (match && hasNonEmpty) {
      return len;
    }
  }
  return 0;
}

function mergeTail(key, snapshot) {
  const current = terminalLogs.get(key);
  if (!snapshot || !snapshot.length) {
    return current || null;
  }
  if (!current) {
    const initial = snapshot.slice(-maxTerminalLines);
    const entry = { base: 0, lines: initial, lastSnapshot: snapshot.slice() };
    terminalLogs.set(key, entry);
    return entry;
  }
  if (sameLines(current.lastSnapshot, snapshot)) {
    return current;
  }
  const history = current.lines;
  let bestTrim = -1;
  let bestOverlap = 0;
  const maxTrim = Math.min(maxTailTrim, Math.max(0, history.length - 1));
  for (let trim = 0; trim <= maxTrim; trim++) {
    const overlap = overlapLength(history, history.length - trim, snapshot);
    const minNeeded = trim === 0 ? 1 : 2;
    if (overlap >= minNeeded) {
      bestTrim = trim;
      bestOverlap = overlap;
      break;
    }
  }
  let nextBase = current.base;
  let nextLines;
  if (bestTrim >= 0) {
    const kept = history.slice(0, history.length - bestTrim);
    const added = snapshot.slice(bestOverlap);
    const combined = kept.concat(added);
    const dropFront = Math.max(0, combined.length - maxTerminalLines);
    nextBase = current.base + dropFront;
    nextLines = dropFront ? combined.slice(dropFront) : combined;
  } else {
    nextBase = current.base + history.length;
    nextLines = snapshot.slice(-maxTerminalLines);
  }
  const entry = { base: nextBase, lines: nextLines, lastSnapshot: snapshot.slice() };
  terminalLogs.set(key, entry);
  return entry;
}

function syncTerminalLogs(view) {
  const active = new Set();
  for (const stage of view.stages || []) {
    for (const session of (stage.sessions && stage.sessions.items) || []) {
      const key = stage.slug + " " + session.source + " " + session.id;
      active.add(key);
      if (session.tail && session.tail.length) {
        mergeTail(key, session.tail);
      }
    }
  }
  for (const key of terminalLogs.keys()) {
    if (!active.has(key)) {
      terminalLogs.delete(key);
      tailScroll.delete(key);
    }
  }
}

function addTail(item, stage, session) {
  if (!session) {
    return;
  }
  const key = stage.slug + " " + session.source + " " + session.id;
  const log = terminalLogs.get(key);
  const tailLines = log && log.lines.length ? log.lines : session.tail;
  if (!tailLines || !tailLines.length) {
    return;
  }
  const tail = el("details", null, "tail");
  tail.open = openTails.has(key);
  tail.appendChild(el("summary", "terminal, last " + tailLines.length + (tailLines.length === 1 ? " line" : " lines")));
  const lines = el("pre", tailLines.join("\n"));
  tail.appendChild(lines);
  const saved = tailScroll.get(key) || { following: true, scrollTop: 0 };
  const restoreScroll = () => {
    if (saved.following) {
      lines.scrollTop = lines.scrollHeight;
    } else {
      lines.scrollTop = saved.scrollTop;
    }
  };
  lines.addEventListener("scroll", () => {
    saved.following = isAtBottom(lines);
    saved.scrollTop = lines.scrollTop;
    tailScroll.set(key, saved);
  });
  tail.addEventListener("toggle", () => {
    if (tail.open === openTails.has(key)) {
      restoreScroll();
      return;
    }
    if (tail.open) {
      openTails.add(key);
      saved.following = true;
      tailScroll.set(key, saved);
      restoreScroll();
    } else {
      openTails.delete(key);
    }
  });
  item.appendChild(tail);
}

function sessionOf(stage, ref) {
  return (stage.sessions.items || []).find((session) => session.source === ref.source && session.id === ref.id);
}

function addAttach(item, stage, ref) {
  if (!ref || ref.source !== "cao" || !isLive(stage)) {
    return;
  }
  const line = el("div", null, "attach");
  addCommand(line, "stage attach " + stage.slug + " " + ref.id, "attach from a terminal; Ctrl-b d detaches, Ctrl-C goes to the agent");
  item.appendChild(line);
}

function addSession(list, stage, session) {
  const item = el("li");
  item.appendChild(el("span", session.name || session.id));
  item.appendChild(el("span", " · " + session.source + " " + session.id, "muted"));
  if (session.agent) {
    item.appendChild(el("span", " · " + session.agent, "muted"));
  }
  item.appendChild(el("span", " · "));
  item.appendChild(el("span", stateText(session.state, session.raw_state), stateClass(session.state)));
  addAttach(item, stage, session);
  addTail(item, stage, session);
  list.appendChild(item);
}

function addActivity(parent, stage, activity, lastSeen) {
  const heading = activity.provider + " · " + activity.title;
  parent.appendChild(el("h3", lastSeen ? "Earlier · " + heading : heading, "activity-title"));
  if (lastSeen) {
    parent.appendChild(el("p", "No longer reported; last seen at " + lastSeen + ". Its states are as they were then.", "muted"));
  }
  const facts = el("p");
  facts.appendChild(el("span", stateText(activity.status, activity.raw_status), stateClass(activity.status)));
  if (activity.round) {
    facts.appendChild(el("span", " · round " + activity.round.current + (activity.round.max ? "/" + activity.round.max : "")));
  }
  const tokens = activity.counters && activity.counters.tokens;
  if (tokens) {
    facts.appendChild(el("span", " · " + (tokens.at_least ? "≥" : "") + shortCount(tokens.value) + " tokens"));
  }
  if (activity.updated_at) {
    facts.appendChild(el("span", " · updated " + activity.updated_at, "muted"));
  }
  parent.appendChild(facts);
  if (activity.reason) {
    parent.appendChild(el("p", activity.reason));
  }
  for (const group of activity.groups || []) {
    const list = addSection(parent, group.name);
    for (const member of group.members) {
      const item = el("li");
      item.appendChild(el("span", null, "dot " + stateClass(member.state)));
      item.appendChild(el("span", " " + member.name));
      if (member.agent) {
        item.appendChild(el("span", " · " + member.agent, "muted"));
      }
      item.appendChild(el("span", " · "));
      item.appendChild(el("span", stateText(member.state, member.raw_state), stateClass(member.state)));
      if (member.session) {
        item.appendChild(el("span", " · " + member.session.source + " " + member.session.id, "muted"));
        addAttach(item, stage, member.session);
        addTail(item, stage, sessionOf(stage, member.session));
      }
      list.appendChild(item);
    }
  }
}

function graphChildren(graph) {
  const children = new Map();
  for (const edge of graph.edges) {
    if (!children.has(edge.from)) {
      children.set(edge.from, []);
    }
    children.get(edge.from).push(edge.to);
  }
  const more = graph.nodes.find((node) => node.kind === "more");
  if (more) {
    if (!children.has("s")) {
      children.set("s", []);
    }
    children.get("s").push(more.id);
  }
  return children;
}

function pickedNode(stage) {
  const members = stage.graph.nodes.filter((node) => node.kind === "member");
  const chosen = members.find((node) => node.id === graphPick[stage.slug]);
  return chosen || members.find((node) => node.state === "waiting") || members.find((node) => node.session) || members[0] || null;
}

function graphNodeElement(stage, node, picked) {
  const member = node.kind === "member";
  const box = el(member ? "button" : "span", null, "node node-" + node.kind);
  if (member) {
    box.type = "button";
    box.dataset.label = node.label;
    box.setAttribute("aria-pressed", picked && picked.id === node.id ? "true" : "false");
    box.addEventListener("click", () => {
      graphPick[stage.slug] = node.id;
      drawDialog();
    });
  }
  if (node.state) {
    box.appendChild(el("span", null, "dot " + stateClass(node.state)));
  }
  box.appendChild(el("span", node.label, "label"));
  if (node.detail) {
    box.appendChild(el("span", node.kind === "activity" ? "now: " + node.detail : node.detail, "muted"));
  }
  if (member && node.state) {
    box.appendChild(el("span", words(node.state), stateClass(node.state)));
  }
  return box;
}

function graphBranch(stage, nodes, children, id, picked) {
  const branch = el("div", null, "branch");
  branch.appendChild(graphNodeElement(stage, nodes.get(id), picked));
  const below = (children.get(id) || []).filter((child) => nodes.has(child));
  if (below.length) {
    branch.appendChild(el("span", null, "link"));
    const list = el("div", null, "children");
    for (const child of below) {
      const item = el("div", null, "child");
      item.appendChild(graphBranch(stage, nodes, children, child, picked));
      list.appendChild(item);
    }
    branch.appendChild(list);
  }
  return branch;
}

function resetGraphState() {
  graphState.slug = "";
  graphState.pickedId = "";
  graphState.sessionKey = "";
  graphState.treeKey = "";
  graphState.headKey = "";
  graphState.commandsKey = "";
  graphState.following = true;
  graphState.unread = 0;
  graphState.renderedBase = 0;
  graphState.renderedLines = [];
  graphState.treeEl = null;
  graphState.agentEl = null;
  graphState.headEl = null;
  graphState.barEl = null;
  graphState.countEl = null;
  graphState.followBtn = null;
  graphState.termSlot = null;
  graphState.preEl = null;
  graphState.commandsEl = null;
}

function lineNode(line, first) {
  return el("span", first ? line : "\n" + line);
}

function renderAllLines(pre, lines) {
  pre.replaceChildren();
  for (let i = 0; i < lines.length; i++) {
    pre.appendChild(lineNode(lines[i], i === 0));
  }
}

function patchTerminalElement(pre, log, follow) {
  const prevBase = graphState.renderedBase;
  const prevLines = graphState.renderedLines;
  const nextBase = log.base;
  const nextLines = log.lines;
  if (prevBase === nextBase && sameLines(prevLines, nextLines)) {
    return { changed: false, added: 0 };
  }
  const prevEnd = prevBase + prevLines.length;
  const nextEnd = nextBase + nextLines.length;
  const added = Math.max(0, nextEnd - prevEnd);
  if (prevLines.length > 0 && nextBase >= prevBase && nextBase <= prevEnd) {
    const dropFront = nextBase - prevBase;
    if (dropFront > 0) {
      const beforeHeight = pre.scrollHeight;
      for (let i = 0; i < dropFront && pre.firstChild; i++) {
        pre.removeChild(pre.firstChild);
      }
      if (pre.firstChild && pre.firstChild.textContent.startsWith("\n")) {
        pre.firstChild.textContent = pre.firstChild.textContent.slice(1);
      }
      if (!follow) {
        const removedHeight = beforeHeight - pre.scrollHeight;
        pre.scrollTop = Math.max(0, pre.scrollTop - removedHeight);
      }
    }
    const remaining = prevLines.slice(dropFront);
    let common = 0;
    const sharedLimit = Math.min(remaining.length, nextLines.length);
    while (common < sharedLimit && remaining[common] === nextLines[common]) {
      common += 1;
    }
    for (let i = remaining.length - 1; i >= common; i--) {
      if (pre.lastChild) {
        pre.removeChild(pre.lastChild);
      }
    }
    for (let i = common; i < nextLines.length; i++) {
      pre.appendChild(lineNode(nextLines[i], i === 0));
    }
  } else {
    renderAllLines(pre, nextLines);
  }
  graphState.renderedBase = nextBase;
  graphState.renderedLines = nextLines.slice();
  return { changed: true, added: added };
}

function updateFollowBar() {
  if (!graphState.barEl || !graphState.followBtn || !graphState.countEl) {
    return;
  }
  const total = graphState.renderedLines.length;
  graphState.countEl.textContent = count(total, "line");
  graphState.followBtn.setAttribute("aria-pressed", graphState.following ? "true" : "false");
  if (graphState.following) {
    graphState.followBtn.textContent = "Following";
    graphState.followBtn.className = "follow-toggle following";
  } else if (graphState.unread > 0) {
    graphState.followBtn.textContent = graphState.unread + " new · Jump to latest";
    graphState.followBtn.className = "follow-toggle has-new";
  } else {
    graphState.followBtn.textContent = "Paused · Jump to latest";
    graphState.followBtn.className = "follow-toggle";
  }
}

function onGraphTerminalScroll() {
  if (!graphState.preEl) {
    return;
  }
  const atBottom = isAtBottom(graphState.preEl);
  if (atBottom !== graphState.following) {
    graphState.following = atBottom;
    if (atBottom) {
      graphState.unread = 0;
    }
    updateFollowBar();
  }
}

function onFollowButtonClick() {
  if (!graphState.preEl) {
    return;
  }
  if (graphState.following) {
    graphState.following = false;
    updateFollowBar();
    return;
  }
  graphState.following = true;
  graphState.unread = 0;
  graphState.preEl.scrollTop = graphState.preEl.scrollHeight;
  updateFollowBar();
}

function ensureAgentScaffold() {
  if (graphState.headEl) {
    return;
  }
  const panel = graphState.agentEl;
  panel.replaceChildren();
  const top = el("div", null, "agent-head");
  const head = el("h3");
  const bar = el("div", null, "terminal-bar");
  bar.hidden = true;
  const lineCount = el("span", "", "terminal-count muted");
  const followBtn = el("button", "Following", "follow-toggle following");
  followBtn.type = "button";
  followBtn.setAttribute("aria-pressed", "true");
  followBtn.addEventListener("click", onFollowButtonClick);
  bar.appendChild(lineCount);
  bar.appendChild(followBtn);
  top.appendChild(head);
  top.appendChild(bar);
  const termSlot = el("div", null, "terminal-slot");
  const commands = el("div", null, "agent-commands");
  panel.appendChild(top);
  panel.appendChild(termSlot);
  panel.appendChild(commands);
  graphState.headEl = head;
  graphState.barEl = bar;
  graphState.countEl = lineCount;
  graphState.followBtn = followBtn;
  graphState.termSlot = termSlot;
  graphState.commandsEl = commands;
  graphState.preEl = null;
  graphState.headKey = "";
  graphState.commandsKey = "";
}

function fillAgentCommands(container, stage, source, id) {
  container.replaceChildren();
  if (!isLive(stage)) {
    container.appendChild(el("p", "This stage is not running, so there is nothing to attach to.", "muted"));
  } else if (source === "cao") {
    addCommand(container, "stage attach " + stage.slug + " " + id, "answer it in its own terminal");
    addCommand(container, "stage attach " + stage.slug + " " + id + " --watch", "watch it without typing");
    container.appendChild(el("p", "Your tmux detach keys (Ctrl-b d by default) leave the agent running; Ctrl-C goes to the agent.", "muted"));
  } else if (source === "job") {
    addCommand(container, "stage job output " + stage.slug + " " + id + " --follow", "follow the job from your terminal");
  } else {
    container.appendChild(el("p", "It has no session the hall can reach.", "muted"));
  }
}

function updateAgentPanel(stage, node) {
  const panel = graphState.agentEl;
  if (!node) {
    if (graphState.headEl || !panel.children.length) {
      panel.replaceChildren(el("p", "No agents read in this stage yet.", "muted"));
      graphState.headEl = null;
      graphState.barEl = null;
      graphState.countEl = null;
      graphState.followBtn = null;
      graphState.termSlot = null;
      graphState.preEl = null;
      graphState.commandsEl = null;
      graphState.headKey = "";
      graphState.commandsKey = "";
      graphState.slug = stage.slug;
      graphState.pickedId = "";
      graphState.sessionKey = "";
      graphState.renderedBase = 0;
      graphState.renderedLines = [];
    }
    return;
  }
  ensureAgentScaffold();
  const [source, id] = (node.session || "").split(" ");
  const sessionKey = node.session ? stage.slug + " " + source + " " + id : "";
  const switched = graphState.slug !== stage.slug || graphState.pickedId !== node.id || graphState.sessionKey !== sessionKey;
  if (switched) {
    graphState.slug = stage.slug;
    graphState.pickedId = node.id;
    graphState.sessionKey = sessionKey;
    graphState.following = true;
    graphState.unread = 0;
    graphState.renderedBase = 0;
    graphState.renderedLines = [];
  }
  const headKey = JSON.stringify([node.label, node.detail || "", node.state || ""]);
  if (graphState.headKey !== headKey) {
    graphState.headEl.replaceChildren();
    graphState.headEl.appendChild(el("span", node.label + (node.detail ? " · " + node.detail : "")));
    if (node.state) {
      graphState.headEl.appendChild(el("span", " " + words(node.state), stateClass(node.state)));
    }
    graphState.headKey = headKey;
  }
  const log = sessionKey ? terminalLogs.get(sessionKey) : null;
  const hasLines = Boolean(log && log.lines.length);
  if (hasLines) {
    if (!graphState.preEl) {
      const pre = el("pre", null, "terminal");
      pre.addEventListener("scroll", onGraphTerminalScroll);
      graphState.termSlot.replaceChildren(pre);
      graphState.preEl = pre;
    }
    graphState.barEl.hidden = false;
    if (switched) {
      renderAllLines(graphState.preEl, log.lines);
      graphState.renderedBase = log.base;
      graphState.renderedLines = log.lines.slice();
      graphState.preEl.scrollTop = graphState.preEl.scrollHeight;
    } else {
      const result = patchTerminalElement(graphState.preEl, log, graphState.following);
      if (result.changed) {
        if (graphState.following) {
          graphState.unread = 0;
          graphState.preEl.scrollTop = graphState.preEl.scrollHeight;
        } else {
          graphState.unread += result.added;
        }
      }
    }
    updateFollowBar();
  } else {
    graphState.barEl.hidden = true;
    if (graphState.preEl || !graphState.termSlot.children.length) {
      graphState.termSlot.replaceChildren(el("p", "No terminal lines read for it.", "muted"));
      graphState.preEl = null;
      graphState.renderedBase = 0;
      graphState.renderedLines = [];
    }
  }
  const commandsKey = JSON.stringify([stage.slug, isLive(stage), source || "", id || ""]);
  if (graphState.commandsKey !== commandsKey) {
    fillAgentCommands(graphState.commandsEl, stage, source, id);
    graphState.commandsKey = commandsKey;
  }
}

function drawDialog() {
  if (!graphSlug || !latest) {
    return;
  }
  const body = document.getElementById("graph-body");
  const stage = latest.stages.find((candidate) => candidate.slug === graphSlug);
  document.getElementById("graph-title").textContent = graphSlug;
  document.getElementById("graph-link").textContent = "#graph=" + graphSlug;
  if (!stage) {
    resetGraphState();
    document.getElementById("graph-facts").textContent = "";
    body.replaceChildren(el("p", "This stage is no longer listed.", "muted"));
    return;
  }
  const repository = stage.repository ? stage.repository + (stage.base_branch ? "@" + stage.base_branch : "") : "";
  const freshness = isLive(stage) ? "live" : stage.remembered ? "last read " + stage.remembered + ", not live" : words(stage.state);
  document.getElementById("graph-facts").textContent = [repository, activityText(stage), freshness].filter(Boolean).join(" · ");
  if (!graphState.treeEl || !graphState.agentEl) {
    graphState.treeEl = el("div", null, "tree");
    graphState.agentEl = el("div", null, "agent");
    body.replaceChildren(graphState.treeEl, graphState.agentEl);
  }
  const nodes = new Map(stage.graph.nodes.map((node) => [node.id, node]));
  const picked = pickedNode(stage);
  const treeKey = JSON.stringify([stage.slug, stage.graph, picked ? picked.id : ""]);
  if (graphState.treeKey !== treeKey) {
    const left = graphState.treeEl.scrollLeft;
    const top = graphState.treeEl.scrollTop;
    graphState.treeEl.replaceChildren();
    if (nodes.has("s")) {
      graphState.treeEl.appendChild(graphBranch(stage, nodes, graphChildren(stage.graph), "s", picked));
    }
    graphState.treeEl.scrollLeft = left;
    graphState.treeEl.scrollTop = top;
    graphState.treeKey = treeKey;
  }
  updateAgentPanel(stage, picked);
}

function openGraph(slug) {
  graphSlug = slug;
  const dialog = document.getElementById("graph-dialog");
  if (!dialog.open) {
    dialog.showModal();
  }
  drawDialog();
  history.replaceState(null, "", "#graph=" + slug);
}

function drawScoreboard(board) {
  const section = document.getElementById("scoreboard");
  section.replaceChildren();
  section.hidden = !board.length;
  if (!board.length) {
    return;
  }
  section.appendChild(el("h2", "Finished runs"));
  for (const row of board) {
    const run = el("button", null, "open-runs");
    run.type = "button";
    run.dataset.repository = row.repository;
    run.setAttribute("aria-haspopup", "dialog");
    run.setAttribute("aria-label", "Open the finished runs of " + row.repository);
    run.addEventListener("click", () => openRuns(row.repository));
    const head = el("span", null, "run-head");
    const name = el("code", row.repository);
    name.setAttribute("title", row.repository);
    head.appendChild(name);
    head.appendChild(el("span", tokenText(row.tokens, row.tokens_at_least), "muted run-tokens"));
    run.appendChild(head);
    const bar = el("span", null, "bar");
    for (const [part, value] of [["ok", row.succeeded], ["failed", row.failed]]) {
      const fill = el("span", null, part);
      fill.style.width = (row.runs ? (100 * value) / row.runs : 0) + "%";
      bar.appendChild(fill);
    }
    run.appendChild(bar);
    run.appendChild(el("span", outcomes(row), "muted"));
    section.appendChild(run);
  }
}

function tokenText(value, atLeast) {
  return (atLeast ? "≥" : "") + shortCount(value) + " tokens";
}

function outcomes(row) {
  return count(row.runs, "run") + " · " + row.succeeded + " succeeded · " + row.failed + " failed · " + row.stopped + " stopped";
}

function duration(seconds) {
  const whole = Math.max(0, Math.floor(seconds));
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor((whole % 3600) / 60);
  if (hours) {
    return hours + "h " + minutes + "m";
  }
  if (minutes) {
    return whole % 60 ? minutes + "m " + (whole % 60) + "s" : minutes + "m";
  }
  return whole + "s";
}

function boardRow(repository) {
  return ((latest && latest.scoreboard) || []).find((row) => row.repository === repository);
}

function runFacts(run) {
  const activity = run.activity;
  const counters = activity.counters || {};
  const facts = ["stage " + run.stage, activity.provider];
  if (activity.round) {
    facts.push("round " + activity.round.current + (activity.round.max ? "/" + activity.round.max : ""));
  }
  if (counters.tokens) {
    facts.push(tokenText(counters.tokens.value, counters.tokens.at_least));
  }
  if (counters.cost) {
    facts.push((counters.cost.at_least ? "≥" : "") + Number(counters.cost.value).toFixed(2) + (counters.cost.currency ? " " + counters.cost.currency : ""));
  }
  if (counters.elapsed_seconds) {
    facts.push((counters.elapsed_seconds.at_least ? "≥" : "") + duration(counters.elapsed_seconds.value));
  }
  return facts.join(" · ");
}

function addFinishedRun(list, run) {
  const activity = run.activity;
  const item = el("li", null, "finished");
  const head = el("div", null, "finished-head");
  head.appendChild(el("span", null, "dot " + stateClass(activity.status)));
  head.appendChild(el("span", activity.title, "run-title"));
  head.appendChild(el("span", stateText(activity.status, activity.raw_status), stateClass(activity.status)));
  item.appendChild(head);
  item.appendChild(el("p", runFacts(run)));
  if (activity.reason) {
    item.appendChild(el("p", activity.reason, "reason"));
  }
  if (activity.steps && activity.steps.length) {
    const mark = (state) => (state === "done" ? "✓" : state === "active" ? "●" : "○");
    item.appendChild(el("p", activity.steps.map((step) => step.name + " " + mark(step.state)).join("  "), "muted"));
  }
  const times = [];
  if (activity.started_at) {
    times.push("started " + activity.started_at);
  }
  if (activity.updated_at) {
    times.push("updated " + activity.updated_at);
  }
  times.push("last seen " + run.last_seen_at);
  item.appendChild(el("p", times.join(" · "), "muted"));
  list.appendChild(item);
}

function drawRunsDialog() {
  if (!runsRepository || !latest) {
    return;
  }
  const body = document.getElementById("runs-body");
  document.getElementById("runs-title").textContent = runsRepository;
  document.getElementById("runs-link").textContent = "#runs=" + encodeURIComponent(runsRepository);
  body.replaceChildren();
  const row = boardRow(runsRepository);
  if (!row) {
    document.getElementById("runs-facts").textContent = "";
    body.appendChild(el("p", "The hall keeps no finished runs for this repository now.", "muted"));
    return;
  }
  document.getElementById("runs-facts").textContent = outcomes(row) + " · " + tokenText(row.tokens, row.tokens_at_least);
  const list = el("ol", null, "finished-list");
  for (const run of row.finished || []) {
    addFinishedRun(list, run);
  }
  body.appendChild(list);
}

function openRuns(repository) {
  runsRepository = repository;
  drawRunsDialog();
  const dialog = document.getElementById("runs-dialog");
  if (!dialog.open) {
    dialog.showModal();
  }
  history.replaceState(null, "", "#runs=" + encodeURIComponent(repository));
}

function restingSummary(resting) {
  const states = {};
  for (const stage of resting) {
    states[stage.state] = (states[stage.state] || 0) + 1;
  }
  const rank = (state) => (restingOrder.includes(state) ? restingOrder.indexOf(state) : restingOrder.length);
  const parts = Object.keys(states)
    .sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
    .map((state) => states[state] + " " + words(state));
  return [resting.length + " not running"].concat(parts).join(" · ");
}

function showStatus(view) {
  const status = document.getElementById("status");
  const problems = [view.error, view.global_secrets_error].filter(Boolean);
  status.textContent = ["Read " + view.read_at].concat(problems).join(" · ");
  status.className = problems.length ? "error" : "";
}

function addFirstRun(rows) {
  const first = el("section", null, "first-run");
  first.appendChild(el("h2", "No stages yet"));
  first.appendChild(el("p", "A stage is a sandbox where a coding agent works on one repository, with deny-all egress and its credentials held on the host. Start one from a terminal and it appears here by itself.", "muted"));
  const steps = el("ol");
  for (const [title, command] of [["Once per machine", "stage setup"], ["Start a stage", "stage up <repo> <slug>"], ["Run your agent or loop as a job", "stage exec --detach <slug> -- <command>"]]) {
    const step = el("li");
    step.appendChild(el("span", title));
    step.appendChild(el("code", command));
    steps.appendChild(step);
  }
  first.appendChild(steps);
  rows.appendChild(first);
}

function render(view) {
  if (!view) {
    return;
  }
  latest = view;
  syncTerminalLogs(view);
  showStatus(view);
  drawTiles(view);
  drawScoreboard(view.scoreboard || []);
  document.getElementById("where").textContent = "read-only · " + location.host + " · " + count(view.stages.length, "stage");
  if (pendingGraph) {
    if (view.stages.some((stage) => stage.slug === pendingGraph)) {
      openGraph(pendingGraph);
    }
    pendingGraph = "";
  }
  if (pendingRuns) {
    if (boardRow(pendingRuns)) {
      openRuns(pendingRuns);
    }
    pendingRuns = "";
  }
  drawDialog();
  drawRunsDialog();
  const rows = document.getElementById("rows");
  rows.replaceChildren();
  if (!view.stages.length) {
    addFirstRun(rows);
    return;
  }
  const resting = [];
  for (const stage of view.stages) {
    if (isLive(stage) || stage.attention.length) {
      addStage(rows, stage);
    } else {
      resting.push(stage);
    }
  }
  if (linkedOpen.size) {
    showResting = showResting || resting.some((stage) => linkedOpen.has(stage.slug));
    linkedOpen.clear();
  }
  if (resting.length) {
    const fold = el("div", null, "resting");
    fold.appendChild(el("span", restingSummary(resting)));
    const button = el("button", showResting ? "Hide" : "Show", "fold-toggle");
    button.type = "button";
    button.setAttribute("aria-expanded", showResting ? "true" : "false");
    button.addEventListener("click", () => {
      showResting = !showResting;
      render(latest);
    });
    fold.appendChild(button);
    rows.appendChild(fold);
    if (showResting) {
      for (const stage of resting) {
        addStage(rows, stage);
      }
    }
  }
}

async function poll() {
  try {
    const response = await fetch("api/hall", { cache: "no-store" });
    if (!response.ok) {
      throw new Error(response.status + " " + response.statusText);
    }
    const view = await response.json();
    const stages = JSON.stringify([view.stages, view.scoreboard]);
    if (stages === drawnStages) {
      latest = view;
      showStatus(view);
    } else {
      drawnStages = stages;
      render(view);
    }
  } catch (error) {
    const status = document.getElementById("status");
    status.textContent = "The hall stopped answering: " + error.message;
    status.className = "error";
  }
  setTimeout(poll, pollEvery);
}

function readStart() {
  const start = new URLSearchParams(location.hash.slice(1));
  pendingGraph = start.get("graph") || "";
  pendingRuns = start.get("runs") || "";
  for (const slug of (start.get("open") || "").split(",")) {
    if (slug) {
      expanded.add(slug);
      linkedOpen.add(slug);
    }
  }
}

function currentTheme() {
  return getComputedStyle(document.documentElement).getPropertyValue("--mode").trim() === "light" ? "light" : "dark";
}

function showThemeSwitch() {
  const next = currentTheme() === "dark" ? "light" : "dark";
  const button = document.getElementById("mode");
  button.textContent = next === "light" ? "Light" : "Dark";
  button.setAttribute("aria-label", "Switch to " + next + " mode");
}

function readStoredTheme() {
  const stored = remembered(themeKey);
  if (stored === "dark" || stored === "light") {
    document.documentElement.setAttribute("data-theme", stored);
  }
}

function showGuide(visible) {
  const toggle = document.getElementById("guide-toggle");
  document.getElementById("guide").hidden = !visible;
  toggle.textContent = visible ? "Hide guide" : "Guide";
  toggle.setAttribute("aria-expanded", visible ? "true" : "false");
}

document.getElementById("mode").addEventListener("click", () => {
  const next = currentTheme() === "dark" ? "light" : "dark";
  document.documentElement.setAttribute("data-theme", next);
  showThemeSwitch();
  remember(themeKey, next);
});

document.getElementById("guide-toggle").addEventListener("click", () => {
  const visible = document.getElementById("guide").hidden;
  showGuide(visible);
  remember(guideKey, visible ? "shown" : "hidden");
});

readStoredTheme();
showThemeSwitch();
showGuide(remembered(guideKey) !== "hidden");
document.getElementById("graph-close").addEventListener("click", () => {
  document.getElementById("graph-dialog").close();
});

document.getElementById("graph-dialog").addEventListener("close", () => {
  graphSlug = "";
  resetGraphState();
  history.replaceState(null, "", location.pathname + location.search);
});

document.getElementById("runs-close").addEventListener("click", () => {
  document.getElementById("runs-dialog").close();
});

document.getElementById("runs-dialog").addEventListener("close", () => {
  runsRepository = "";
  history.replaceState(null, "", location.pathname + location.search);
});

readStart();

poll();
