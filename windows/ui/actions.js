let previewDelay, previewVersion = 0;
function togglePreview() {
  preview = !preview;
  layout();
  updatePreview();
  query.focus();
}
function updatePreview() {
  const v = ++previewVersion;
  clearTimeout(previewDelay);
  const pane = $('preview');
  pane.replaceChildren();
  if (!preview || screen) return;
  const item = items[cursor];
  const bar = make('div', 'bar');
  bar.append(make('b','',selected.size > 1 ? '已选 ' + selected.size + ' 条' : '预览'));
  if (item) {
    if (selected.size === 1) {
      bar.append(square('pin', item.pin ? '取消置顶' : '置顶', () => togglePin()),
        square('edit', '编辑', editItem));
    }
    bar.append(square('trash','删除', removeItems));
  }
  bar.append(square('close', '关闭预览', togglePreview));
  pane.append(bar);
  if (!item) return;
  const body = make('div','body');
  pane.append(body);
  if (selected.size > 1) {
    body.append(make('b','','粘贴顺序'));
    const index = new Map(items.map(x => [x.id,x]));
    let n = 0;
    for (const id of selected) {
      const x = index.get(id);
      body.append(make('p','', ++n + '. ' + (x.title || x.snippet || '图片')));
    }
    pane.append(make('p','note','按回车后，在目标应用中依次按 Ctrl+V 粘贴。'));
    return;
  }
  const meta = make('dl');
  const fmt = n => dateLabel(new Date(n)) + ' ' + clock(new Date(n));
  for (const [key,val] of [['来源应用',item.source.split(/[\\/]/).pop() || '未知'],['首次复制',fmt(item.first)],['上次复制',fmt(item.last)],['复制次数',item.count]]) {
    const dd = make('dd','',val);
    if (key === '来源应用') dd.title = item.source;
    meta.append(make('dt','',key),dd);
  }
  pane.append(meta);
  previewDelay = setTimeout(async () => {
    const c = await call('detail', {id:item.id});
    if (v !== previewVersion || !c) return;
    if (c.image) {
      const img = make('img');
      img.src = c.image;
      img.alt = '剪贴板图片';
      body.append(img);
    }
    if (c.ocr) {
      body.append(button('复制识别文字', () => copy({extracted:true,paste:false}), 'linkButton'), make('pre','',c.ocr));
    }
    if (c.text) body.append(make('pre','',c.text));
    if (!c.text && !c.image && c.rich) body.append(make('p','sub','富文本没有纯文本预览，可直接复制。'));
  }, 85);
}
function closeMenu() { $('context').hidden = true; }
rows.oncontextmenu = e => {
  e.preventDefault();
  const i = rowIndex(e);
  if (!items[i]) return;
  if (!selected.has(items[i].id)) choose(i);
  const menu = $('context');
  menu.replaceChildren();
  const action = (name, key, fn, cls) => {
    const b = button(name, () => {closeMenu(); fn();}, cls);
    b.append(make('small','',key));
    menu.append(b);
  };
  action(selected.size > 1 ? '按顺序复制' : '复制', cfg.autoPaste ? 'Alt Enter' : 'Enter', () => copy({paste:false,plain:false}));
  action('粘贴', cfg.autoPaste ? 'Enter' : 'Alt Enter', () => copy({paste:true,plain:false}));
  action('粘贴为纯文本','Alt Shift Enter', () => copy({paste:true,plain:true}));
  action(preview ? '关闭预览' : '预览','Ctrl 空格',togglePreview);
  if (selected.size === 1) {
    const x = items[i];
    action(x.pin ? '取消置顶' : '置顶','Alt P', () => togglePin());
    if (x.pin) {
      action('更改快捷键','', () => changePin(x));
      const pins = items.filter(row => row.pin);
      if (!query.value && pins[0] !== x) action('上移置顶项','', () => movePin(x, -1));
      if (!query.value && pins.at(-1) !== x) action('下移置顶项','', () => movePin(x, 1));
    }
    action('编辑','F2', editItem);
  }
  action('删除','Alt Delete', removeItems,'remove');
  menu.hidden = false;
  menu.style.left = Math.max(5,Math.min(innerWidth - menu.offsetWidth - 5,e.clientX)) + 'px';
  menu.style.top = Math.max(5,Math.min(innerHeight - menu.offsetHeight - 5,e.clientY)) + 'px';
};
function promptBox(title, body, okName, fn, danger = false) {
  if (modal.open) modal.close();
  const cancel = button('取消', () => modal.close(), 'secondary');
  const bar = make('div','bar');
  const ok = button(okName, async () => {
    ok.disabled = true;
    try {
      if (fn) await fn();
      modal.close();
    } catch (e) {
      error.textContent = e.message;
      ok.disabled = false;
    }
  }, danger ? 'danger' : 'primary');
  const error = make('p','note');
  error.style.color = 'var(--danger)';
  if (fn) bar.append(cancel);
  bar.append(ok);
  modal.replaceChildren(make('h3','',title), body, error, bar);
  modal.showModal();
  layout();
  if (danger) cancel.focus();
  return ok;
}
modal.onclose = () => {
  if (!visible) return;
  layout();
  if (!screen) query.focus();
};
function confirmClear(all) {
  const title = all ? '全部清除' : '清除历史';
  promptBox(title, make('p','', all ? '清除当前本地库中的全部记录，包括所有置顶项？此操作无法撤销。' :
    '清除当前本地库中所有日期的普通记录？置顶项将保留。此操作无法撤销。'), title, async () => {
    await call('clear',{all});
    resetHistory();
    await refresh(true);
  },true);
}
async function removeItems() {
  const ids = [...selected];
  if (!ids.length) return;
  const remove = async () => {
    await call('delete',{ids});
    for (const id of ids) thumbs.delete(id);
    await refresh();
  };
  if (ids.length > 1) promptBox('删除记录', make('p','','确认删除选中的 ' + ids.length + ' 条记录？'),'删除',remove,true);
  else await remove();
}
const pinKeys = 'bdefghijklmnoprstu'.split('');
async function freeKeys() {
  const keys = new Set(await call('pins'));
  return pinKeys.filter(k => !keys.has(k));
}
async function togglePin() {
  const item = items[cursor];
  if (!item || selected.size !== 1) return;
  const key = item.pin ? '' : (await freeKeys())[0];
  if (key === undefined) return notify('可用的置顶快捷键已用完');
  await call('pin', {id:item.id,key});
  await refresh();
  reveal();
}
async function changePin(item) {
  const select = make('select');
  for (const k of [item.pin,...await freeKeys()]) select.add(new Option('Ctrl + ' + k.toUpperCase(), k));
  promptBox('更改置顶快捷键',select,'完成',async () => {
    await call('pin',{id:item.id,key:select.value});
    await refresh();
  });
}
async function movePin(item, direction) {
  const ids = items.filter(x => x.pin).map(x => x.id);
  const i = ids.indexOf(item.id), j = i+direction;
  [ids[i],ids[j]] = [ids[j],ids[i]];
  await call('reorder',{ids});
  await refresh();
  reveal();
}
async function editItem() {
  const x = items[cursor];
  if (!x || selected.size !== 1) return;
  const data = await call('detail', {id:x.id});
  if (!data) return;
  const body = make('div');
  const alias = make('input');
  alias.type = 'text'; alias.maxLength = 160; alias.placeholder = '标题（可选）'; alias.value = x.title;
  body.append(alias);
  const editor = make('textarea');
  editor.value = data.text;
  if (x.kind === 'text') {
    body.append(editor);
    if (data.rich) body.append(make('p','note','修改正文将移除原有的富文本格式。'));
  }
  const original = editor.value;
  const ok = promptBox('编辑记录',body,'完成',async () => {
    const text = editor.value === original ? data.text : editor.value;
    if (x.kind === 'text' && !text.trim() && (!data.rich || editor.value !== original)) throw new Error('正文不能为空');
    await call('edit', {id:x.id,title:alias.value,text});
    await refresh();
  });
  editor.onkeydown = e => {if (e.ctrlKey && e.key==='Enter') ok.click();};
  alias.onkeydown = e => {if (!e.isComposing && e.key==='Enter') ok.click();};
  alias.focus();
}
function shiftLabel(all) {
  $('clear').parentElement.classList.toggle('shift', all);
  $('clear').querySelector('span').textContent = all ? '全部清除' : '清除';
  $('clear').querySelector('kbd').textContent = all ? '⇧ Ctrl Alt ⌫' : 'Ctrl Alt ⌫';
}
document.addEventListener('keyup', e => { if (e.key === 'Shift') shiftLabel(false); });
window.addEventListener('blur', () => shiftLabel(false));
document.addEventListener('keydown', e => {
  if (!visible || e.isComposing || e.keyCode === 229 || modal.open) return;
  if (!$('context').hidden) {
    closeMenu();
    if (e.key === 'Escape') return;
  }
  if (screen) {
    if (e.key === 'Escape') screen === 'welcome' ? post('quit') : showHistory(false);
    return;
  }
  const k = e.key.toLowerCase(), ctrl = e.ctrlKey, alt = e.altKey, shift = e.shiftKey;
  if (k === 'shift') { shiftLabel(true); return; }
  let action;
  if (k==='escape') action = query.value ? clearSearch : () => post('hide');
  else if (ctrl && k==='q') action = () => post('quit');
  else if (ctrl && k==='w') action = () => post('hide');
  else if (ctrl && k===',') action = () => preferences('general');
  else if (ctrl && k===' ') action = togglePreview;
  else if (ctrl && alt && k==='backspace') action = () => confirmClear(shift);
  else if (ctrl && (k==='pagedown'||k==='arrowdown')) action = nextPage;
  else if (alt && k==='p') action = togglePin;
  else if (alt && (k==='delete'||k==='backspace')) action = removeItems;
  else if (k==='f2') action = editItem;
  else if (k==='enter' && !e.target.closest('button')) {
    action = () => copy({paste:alt && shift ? true : alt !== cfg.autoPaste, plain:shift || cfg.plain});
  } else if (k==='arrowdown'||k==='arrowup'||k==='pageup'||k==='pagedown') {
    const dir = (k==='arrowup'||k==='pageup') ? -1 : 1;
    const jump = k.startsWith('page') ? Math.max(1, Math.floor(scrollBox.clientHeight/40)-1) : 1;
    const i = Math.max(0,Math.min(items.length-1,cursor+dir*jump));
    action = () => choose(i, shift?'range':'one',true);
  } else if (ctrl && !alt && k.length===1) {
    const i = items.findIndex(x => x.key.toLowerCase()===k);
    if (i>=0) action = () => { choose(i); copy({plain:shift || cfg.plain}); };
  }
  if (action) {
    e.preventDefault();
    if (!e.repeat || k.startsWith('arrow') || k.startsWith('page')) action();
  } else if (!ctrl && !alt && k.length===1 && document.activeElement!==query) query.focus();
});
