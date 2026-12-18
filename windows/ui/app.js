'use strict';

const $ = id => document.getElementById(id);
const query = $('query'), rows = $('rows'), scrollBox = $('scroll'), modal = $('modal');
const make = (tag, cls, text) => {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text !== undefined) el.textContent = text;
  return el;
};
function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  const use = document.createElementNS(svg.namespaceURI, 'use');
  use.setAttribute('href', '#' + name);
  svg.append(use);
  return svg;
}
function button(text, fn, cls, glyph) {
  const el = make('button', cls, text);
  if (glyph) el.prepend(icon(glyph));
  el.onclick = fn;
  return el;
}
function square(name, title, fn) {
  const b = button('', fn, 'square', name);
  b.title = title;
  b.setAttribute('aria-label', title);
  return b;
}

const pending = new Map();
let serial = 0, cfg, root, visible = false, screen = '', preview = false, toastTimer;
const post = (op, data = {}) => window.chrome.webview.postMessage(JSON.stringify({op, ...data}));
function call(op, data) {
  return new Promise((resolve, reject) => {
    pending.set(++serial, {resolve, reject});
    post(op, {seq:serial, ...data});
  });
}
function notify(text) {
  clearTimeout(toastTimer);
  $('toast').textContent = text;
  $('toast').hidden = false;
  toastTimer = setTimeout(() => $('toast').hidden = true, 3500);
}
window.addEventListener('unhandledrejection', e => {
  notify(e.reason.message || String(e.reason));
  e.preventDefault();
});
window.receive = ({event, value, seq, error}) => {
  if (!event) {
    const entry = pending.get(seq);
    pending.delete(seq);
    if (entry) error ? entry.reject(new Error(error)) : entry.resolve(value);
    return;
  }
  switch (event) {
    case 'init': cfg = value.settings; root = value.root; theme(); break;
    case 'hover':
      visible = true;
      showHistory(true, false);
      break;
    case 'focus': query.focus(); break;
    case 'open':
      visible = true;
      if (!cfg.setup) welcome();
      else if (value) preferences(value);
      else showHistory(true);
      break;
    case 'settings':
      cfg = value;
      theme();
      statusButton();
      if (visible && !screen) refresh();
      break;
    case 'hidden':
      visible = false;
      closeMenu();
      if (modal.open) modal.close();
      query.blur();
      resetHistory();
      $('screen').replaceChildren();
      $('preview').replaceChildren();
      shiftLabel(false);
      break;
    case 'checkingUpdates': updateCheckButton(value); break;
    case 'refresh': if (visible && !screen) refresh(); break;
    case 'error': notify(value); break;
  }
};
const systemTheme = matchMedia('(prefers-color-scheme: dark)');
function theme() {
  document.documentElement.toggleAttribute('data-dark', cfg.theme === 'dark' || (cfg.theme === 'system' && systemTheme.matches));
}
systemTheme.onchange = () => { if (cfg) theme(); };
function layout() {
  $('panel').hidden = !!screen;
  $('screen').hidden = !screen;
  $('preview').hidden = !preview;
  $('toggle-preview').classList.toggle('on', preview);
  $('toggle-preview').title = (preview ? '隐藏预览' : '显示预览') + '  Ctrl+空格';
  post('layout', {dialog:!!screen || modal.open, preview});
}
function enabled() { return cfg.consent && (cfg.text || cfg.files || cfg.images); }
function statusButton() {
  const active = enabled() && !cfg.paused;
  $('status').textContent = active ? '记录中' : '已暂停';
  $('status').classList.toggle('paused', !active);
  $('status').title = !enabled() ? '打开隐私设置' : active ? '暂停记录剪贴板' : '恢复记录剪贴板';
  $('storage').title = '本地存储 · ' + cfg.directory;
}
function showHistory(reset, focus = true) {
  screen = '';
  $('screen').replaceChildren();
  if (reset) {
    resetHistory();
    preview = !!cfg.preview;
  }
  statusButton();
  layout();
  refresh(reset);
  if (focus) query.focus();
}

let items = [], lines = [], selected = new Set(), cursor = -1, anchor = -1;
let weeks = 1, limit = 200, version = 0, searchDelay, more = false, busy = false;
const thumbs = new Map();
function resetHistory() {
  version++;
  clearTimeout(searchDelay);
  query.value = '';
  $('reset').hidden = true;
  $('more').hidden = $('empty').hidden = $('stack').hidden = true;
  cursor = anchor = -1;
  items = []; lines = [];
  weeks = 1; limit = 200; busy = more = false;
  selected.clear();
  rows.replaceChildren();
  rows.style.height = '0';
  scrollBox.scrollTop = 0;
  thumbs.clear();
  clearTimeout(previewDelay);
}
const pad = n => String(n).padStart(2, '0');
const clock = d => pad(d.getHours()) + ':' + pad(d.getMinutes());
const dateLabel = d => d.getFullYear() + '年' + (d.getMonth()+1) + '月' + d.getDate() + '日';
function buildLines() {
  lines = [];
  let y = 3, prev = '', n = 0;
  const today = new Date(), yesterday = new Date();
  yesterday.setDate(today.getDate()-1);
  for (const [i, item] of items.entries()) {
    const d = new Date(item.last);
    const group = item.pin ? 'pin' : dateLabel(d);
    if (group !== prev) {
      const afterPins = prev === 'pin';
      const title = item.pin ? '置顶' : group === dateLabel(today) ? '今天' : group === dateLabel(yesterday) ? '昨天' : group;
      const h = afterPins ? 43 : prev ? 41 : 30;
      lines.push({y, h, group, title, afterPins});
      y += h;
    }
    item.y = y;
    item.time = clock(d);
    item.key = item.pin ? item.pin.toUpperCase() : (++n <= 9 ? String(n) : '');
    lines.push({y, h:40, i});
    y += 40;
    prev = group;
  }
  rows.style.height = y + 'px';
}

async function refresh(reset = false, append = false) {
  if (!visible || screen) return;
  const v = ++version;
  const old = items[cursor]?.id, oldIDs = append && new Set(items.map(x => x.id));
  const text = query.value;
  busy = true;
  let result;
  try {
    result = await call('list', {query:{text, weeks, limit}});
  } finally {
    if (v === version) busy = false;
  }
  if (!result || v !== version || screen || text !== query.value) return;
  const {page, stack} = result;
  items = page.items || [];
  if (cfg.pinsBottom) items = items.filter(x => !x.pin).concat(items.filter(x => x.pin));
  more = page.more;
  $('more').hidden = !more;
  $('more').querySelector('span').textContent = text ? '加载更多结果' : '加载前一周';
  $('stack').hidden = !stack;
  $('stack').textContent = '粘贴队列 · 还有 ' + stack + ' 条待切换，点击停止';
  buildLines();
  const keep = !reset && !append && items.some(x => x.id === old);
  if (keep) {
    const available = new Set(items.map(x => x.id));
    selected = new Set([...selected].filter(id => available.has(id)));
    cursor = items.findIndex(x => x.id === old);
  } else {
    let i = append ? items.findIndex(x => !oldIDs.has(x.id)) : -1;
    if (i < 0 && !reset && cursor >= 0) i = Math.min(cursor, items.length-1);
    if (i < 0) i = items.findIndex(x => !x.pin);
    cursor = i >= 0 ? i : items.length ? 0 : -1;
    selected = new Set(cursor < 0 ? [] : [items[cursor].id]);
  }
  anchor = cursor;
  if (reset) scrollBox.scrollTop = 0;
  const empty = $('empty');
  empty.hidden = items.length > 0;
  if (!items.length) {
    const paused = !enabled() || cfg.paused;
    const [title, help] = text ? ['没有匹配的记录','试试其他关键词，或检查搜索模式。']
      : more ? ['最近没有复制记录','你仍可查看更早的记录。']
      : paused ? ['已暂停记录剪贴板','你可以在设置中恢复记录。']
      : ['还没有复制记录','复制的文字、图片和文件会显示在这里。'];
    empty.replaceChildren(icon(text ? 'search' : 'copy'), make('strong', '', title), make('span', '', help));
    if (text) empty.append(button('清空搜索', clearSearch, 'linkButton'));
    else if (paused) empty.append(button(enabled() ? '恢复记录' : '打开隐私设置', togglePause, 'linkButton'));
  }
  if (append || reset) reveal();
  render();
  updatePreview();
}
function nextPage() {
  if (!more || busy) return;
  if (query.value) limit += 200; else weeks++;
  refresh(false, true);
}
function heading(line) {
  const el = make('div', 'heading');
  el.append(line.group === 'pin' ? icon('pin') : make('i', 'dot'), make('b','',line.title));
  if (line.title === '今天') el.classList.add('today');
  if (line.afterPins) {
    el.classList.add('after-pins');
    el.style.paddingTop = '14px';
  }
  if (line.group !== 'pin' && line.title !== line.group) el.append(make('span','',line.group));
  return el;
}
function badgeFor(item) {
  const text = item.snippet.trim();
  const name = item.kind !== 'text' ? item.kind : /^https?:\/\/\S+$/i.test(text) ? 'link'
    : /^#(?:[\da-f]{3}|[\da-f]{6}|[\da-f]{8})$/i.test(text) ? 'color' : 'text';
  const badge = make('span', 'badge ' + name);
  if (name === 'color') {
    const swatch = make('i');
    swatch.style.backgroundColor = text;
    badge.append(swatch);
  } else badge.append(icon(name));
  if (name === 'image') {
    if (!thumbs.has(item.id)) {
      if (thumbs.size >= 128) thumbs.delete(thumbs.keys().next().value);
      thumbs.set(item.id, call('thumb', {id:item.id}));
    }
    thumbs.get(item.id).then(url => {
      if (!url || !badge.isConnected) return;
      const img = make('img');
      img.src = url;
      badge.replaceChildren(img);
    }).catch(() => thumbs.delete(item.id));
  }
  return badge;
}
function itemNode(i) {
  const item = items[i];
  const el = make('div','item');
  el.dataset.index = i;
  el.id = 'item-' + item.id;
  el.setAttribute('role','option');
  if (selected.has(item.id)) el.classList.add('selected');
  el.setAttribute('aria-selected', selected.has(item.id));
  if (items[i+1]?.y === item.y+40 && !selected.has(items[i+1].id)) el.classList.add('line');
  const label = make('span','label');
  const raw = item.snippet.replace(/[\n\r\t]+/g,' ').trim();
  const q = query.value.toLowerCase();
  const name = (q && raw.toLowerCase().includes(q) ? raw : item.title || raw) || (item.kind === 'image' ? '图片' : '富文本');
  const pos = q ? name.toLowerCase().indexOf(q) : -1;
  if (pos < 0) label.textContent = name;
  else label.append(name.slice(0,pos), make('mark','',name.slice(pos,pos+q.length)), name.slice(pos+q.length));
  el.append(badgeFor(item), label, make('time','',item.time));
  if (item.key) el.append(make('kbd','', 'Ctrl ' + item.key));
  return el;
}

// Keep the DOM proportional to the visible panel, even for seven full days.
function render() {
  const top = scrollBox.scrollTop - 120;
  const end = scrollBox.scrollTop + scrollBox.clientHeight + 120;
  let lo=0, hi=lines.length;
  while (lo < hi) {
    const mid = (lo+hi)>>1;
    if (lines[mid].y + lines[mid].h < top) lo = mid+1;
    else hi = mid;
  }
  const frag = document.createDocumentFragment();
  for (let n = lo; n < lines.length && lines[n].y < end; n++) {
    const line = lines[n];
    const node = line.i === undefined ? heading(line) : itemNode(line.i);
    node.style.top = line.y + 'px';
    node.style.height = line.h + 'px';
    frag.append(node);
  }
  rows.replaceChildren(frag);
  if (items[cursor]) query.setAttribute('aria-activedescendant', 'item-' + items[cursor].id);
  else query.removeAttribute('aria-activedescendant');
}
scrollBox.onscroll = render;
new ResizeObserver(render).observe(scrollBox);
function reveal() {
  const y = items[cursor]?.y;
  if (y === undefined) return;
  if (y < scrollBox.scrollTop) scrollBox.scrollTop = Math.max(0, y-40);
  if (y+40 > scrollBox.scrollTop+scrollBox.clientHeight) scrollBox.scrollTop = y+40-scrollBox.clientHeight;
}
function choose(i, mode = 'one', keyboard = false) {
  if (!items[i]) return;
  if (mode === 'range' && anchor >= 0) {
    selected = new Set(items.slice(Math.min(i,anchor),Math.max(i,anchor)+1).map(x => x.id));
  } else if (mode === 'toggle') {
    const id = items[i].id;
    if (!selected.has(id)) selected.add(id);
    else if (selected.size > 1) {
      selected.delete(id);
      i = items.findIndex(x => x.id === [...selected].at(-1));
    }
    anchor = i;
  } else {
    selected = new Set([items[i].id]);
    anchor = i;
  }
  cursor = i;
  if (keyboard) reveal();
  render();
  updatePreview();
}
function rowIndex(e) {
  return Number(e.target.closest('.item')?.dataset.index);
}
rows.onmousemove = e => {
  const i = rowIndex(e);
  if (!Number.isInteger(i) || i === cursor || !e.movementX && !e.movementY || e.ctrlKey || e.shiftKey || selected.size>1 || !$('context').hidden) return;
  choose(i);
};
rows.onclick = e => {
  const i = rowIndex(e);
  if (!items[i]) return;
  if (e.ctrlKey || e.shiftKey) { choose(i,e.ctrlKey?'toggle':'range'); query.focus(); return; }
  if (!selected.has(items[i].id)) choose(i);
  copy({paste: e.altKey !== cfg.autoPaste});
};
function copy({paste = cfg.autoPaste, plain = cfg.plain, extracted = false} = {}) {
  if (busy || !selected.size) return;
  return call('copy', {ids:[...selected], paste, plain, extracted});
}
function togglePause() { if (!enabled()) preferences('privacy'); else call('pause'); }
function search() {
  $('reset').hidden = query.value.length === 0;
  weeks = 1; limit = 200;
  busy = true;
  version++;
  clearTimeout(searchDelay);
  searchDelay = setTimeout(() => refresh(true), 90);
}
function clearSearch() { query.value = ''; search(); query.focus(); }
query.oninput = e => { if (!e.isComposing) search(); };
query.oncompositionend = search;
$('reset').onclick = clearSearch;
$('more').onclick = nextPage;
$('stack').onclick = async () => { await call('stop'); refresh(); };
$('status').onclick = togglePause;
$('settings').onclick = () => preferences('general');
$('storage').onclick = () => preferences('storage');
$('quit').onclick = () => post('quit');
$('about').onclick = () => about();
$('clear').onclick = e => confirmClear(e.shiftKey);
$('toggle-preview').onclick = togglePreview;
document.addEventListener('mousedown', e => {
  if (!e.target.closest('.menu')) closeMenu();
  if (e.button === 0 && e.target.closest('.drag') && !e.target.closest('button,input,select,textarea')) post('drag');
});
document.addEventListener('contextmenu', e => e.preventDefault());
document.addEventListener('dragover', e => e.preventDefault());
document.addEventListener('drop', e => e.preventDefault());
