function logo(subtitle) {
  const wrap = make('div','brand drag');
  const title = make('div','','麻薯剪贴板');
  if (subtitle) title.append(make('small','',subtitle));
  wrap.append(document.querySelector('.icon').cloneNode(),title);
  return wrap;
}
function privacy() {
  const p = make('div');
  p.append(make('p','','只有在你授权后，麻薯剪贴板才会记录新复制的内容。历史、搜索索引、来源程序、时间和次数保存在本机的 SQLite 数据库中。文件只保存路径。'),
    make('p','','应用不上传历史。Windows 系统剪贴板、云盘文件夹和其他软件的同步由各自设置控制。请把数据库放在仅你能访问、未开启同步的目录中。'),
    make('p','','自动检查更新默认开启。完成首次设置后，麻薯剪贴板每天向 GitHub 查询公开版本信息，在本机比较版本。GitHub 会收到你的 IP 地址。检查时不会发送剪贴板内容、当前版本、设备型号、设备标识或设置。可在“通用”中关闭自动检查或手动检查。点击“查看更新”后才会打开发布页。'),
    make('p','','没有保密标记的密码也可能被记录。复制前可暂停记录，或在设置中忽略指定程序和内容。按住 Shift 点击“全部清除”可删除当前库的所有记录，不会清空系统剪贴板。'));
  promptBox('隐私说明',p,'知道了');
}
function about() {
  const p = make('div');
  p.append(logo('MochiClip · Windows 本地版 · {{VERSION}}'),
    make('p','',cfg.shortcut + ' 打开历史，输入关键词搜索，按回车复制。\nAlt+P 置顶，Ctrl+空格预览，F2 编辑，Alt+Delete 删除。\n按住 Ctrl 或 Shift 多选，回车后依次按 Ctrl+V 粘贴。'),
    make('p','note','基于 Alex Rodionov 和社区贡献者的 Maccy 开发，采用 MIT 许可。许可和第三方声明随发行包提供。'));
  promptBox('关于',p,'完成');
}

function welcome() {
  screen = 'welcome';
  layout();
  const box = make('div');
  box.id = 'welcome';
  const card = make('div','card');
  const record = make('label','option');
  const text = make('div');
  const top = make('div','bar');
  const consent = make('input');
  consent.type = 'checkbox';
  consent.id = 'consent';
  top.append(make('b','','记录剪贴板历史'),make('span','spacer'),consent);
  text.append(top,make('p','','运行时保存新复制的文本、图片、文件引用，以及来源应用和复制时间。麻薯剪贴板会在本机建立可搜索的明文索引。'));
  const tile = make('span','tile');
  tile.append(icon('files'));
  record.append(tile,text);
  const drive = make('div','option');
  const driveTile = make('span','tile');
  driveTile.append(icon('drive'));
  const folder = make('div');
  const heading = make('div','bar');
  const path = make('div','path',cfg.directory);
  let directory = cfg.directory;
  heading.append(make('b','','仅保存在本机'),make('span','spacer'),button('更改路径',() => {
    const form = make('div'), field = make('input');
    field.type = 'text';
    field.value = directory;
    form.append(field,button('浏览文件夹',async () => {
      const path = await call('chooseFolder');
      if (path) field.value = path;
    },'linkButton'),make('p','note','请输入完整的本地目录路径，保存时将自动创建目录。'));
    promptBox('本地存储目录',form,'确定',() => {
      if (!/^[a-z]:[\\/]/i.test(field.value.trim())) throw new Error('请填写本地绝对路径');
      path.textContent = directory = field.value.trim();
    });
    field.focus();
  },'linkButton'));
  folder.append(heading,path,make('p','','历史记录和搜索索引都保存在这个文件夹中。'));
  drive.append(driveTile,folder);
  const updates = make('label','option');
  const updateTile = make('span','tile');
  updateTile.append(icon('update'));
  const detail = make('div');
  const updateHeading = make('div','bar');
  const autoCheck = make('input');
  autoCheck.type = 'checkbox';
  autoCheck.checked = cfg.autoCheckUpdates;
  autoCheck.setAttribute('aria-label','自动检查更新');
  updateHeading.append(make('b','','自动检查更新'),make('span','spacer'),autoCheck);
  detail.append(updateHeading,make('p','','每天仅向 GitHub 查询版本信息，不会自动下载或安装。'));
  updates.append(updateTile,detail);
  card.append(record,drive,updates);
  const bottom = make('div','bar');
  const next = button('继续',async () => {
    next.disabled = true;
    try {
      await call('apply',{settings:{...cfg,setup:true,consent:consent.checked,directory,autoCheckUpdates:autoCheck.checked}});
      showHistory(true);
    } finally { next.disabled = false; }
  },'primary');
  bottom.append(button('隐私政策　离线阅读',privacy,'linkButton'),make('span','spacer'),next);
  box.append(logo('MochiClip · 选择要保存的内容和存储位置'),card,
    make('p','note','没有保密标记的密码和敏感文字也可能被保存。复制前可暂停记录，或在设置中忽略指定应用。你可以随时在“隐私”中更改授权。'),bottom);
  $('screen').replaceChildren(box);
}

let checkingUpdates = false;
function updateCheckButton(busy) {
  checkingUpdates = busy;
  const check = $('check-updates');
  if (check) {
    check.disabled = busy;
    check.textContent = busy ? '正在检查…' : '立即检查';
  }
}

function preferences(initial) {
  screen = 'settings';
  layout();
  const draft = {...cfg};
  const page = make('div');
  page.id = 'page';
  const nav = make('nav');
  const bar = make('div','titlebar drag');
  const cancel = () => showHistory(false);
  bar.append(square('back','返回', cancel),make('span','','设置'),make('span','spacer'),square('close','关闭',cancel));
  let card;
  function group(title) {
    card = make('section','card');
    page.append(make('h3','',title),card);
  }
  function note(text) { page.append(make('p','note',text)); }
  function line(title, control) {
    const row = make('label','row');
    row.append(make('span','',title), control);
    card.append(row);
  }
  function toggle(key, title) {
    const c = make('input'); c.type='checkbox'; c.checked=draft[key];
    c.onchange = () => {
      draft[key] = c.checked;
      if (key === 'consent' && c.checked) draft.paused=false;
    };
    line(title,c);
    return c;
  }
  function floatingIconControls() {
    group('桌面与托盘');
    card.classList.add('floating-controls');
    const show = toggle('showFloatingIcon','显示悬浮图标');
    const preview = make('div','floating-preview');
    const img = $('floating-icon').content.firstElementChild.cloneNode();
    preview.append(img);
    function range(name, key, title, min, max, unit) {
      const row = make('div','row floating-range floating-' + name);
      const label = make('label','',title);
      const slider = make('input');
      const value = make('output');
      slider.id = label.htmlFor = 'floating-icon-' + name;
      slider.type = 'range';
      slider.min = min;
      slider.max = max;
      slider.step = 1;
      slider.value = draft[key];
      value.setAttribute('for',slider.id);
      row.append(label,slider,value);
      card.append(row);
      function update() {
        draft[key] = slider.valueAsNumber;
        value.value = slider.value + unit;
        slider.setAttribute('aria-valuetext',value.value);
        img.width = img.height = draft.floatingIconSize;
        img.style.opacity = (100 - draft.floatingIconTransparency) / 100;
      }
      slider.oninput = update;
      update();
      return slider;
    }
    const size = range('size','floatingIconSize','图标大小',24,96,' px');
    const transparency = range('transparency','floatingIconTransparency','图标透明度',0,90,'%');
    card.append(preview);
    function visibility() {
      size.disabled = transparency.disabled = !show.checked;
      preview.classList.toggle('disabled',!show.checked);
    }
    show.addEventListener('change',visibility);
    visibility();
    note('透明度越高，图标越淡。隐藏后仍可悬停托盘图标查看历史。');
  }
  function select(key, title, values) {
    const c = make('select');
    for (const [k,v] of Object.entries(values)) c.add(new Option(v,k));
    c.value = draft[key];
    c.onchange = () => draft[key] = c.value;
    line(title,c);
  }
  function field(key, type, placeholder) {
    const c = make(type==='multiline'?'textarea':'input');
    if (type==='multiline') c.rows = 4;
    else c.type = type;
    if (type==='number') { c.min = 1; c.max = 5000; }
    c.placeholder = placeholder || '';
    c.setAttribute('aria-label',placeholder || key);
    c.value = draft[key];
    c.oninput = () => draft[key] = type==='number' ? c.valueAsNumber : c.value;
    return c;
  }
  function tab(name) {
    page.replaceChildren();
    page.dataset.tab = name;
    for (const b of nav.children) b.classList.toggle('on',b.dataset.tab===name);
    if (name==='general') {
      group('启动和更新');
      toggle('launchAtLogin','开机启动');
      const row = make('div','row');
      const label = make('label','spacer','自动检查更新');
      const check = button('立即检查',() => {
        updateCheckButton(true);
        post('checkUpdates');
      },'linkButton');
      check.id = 'check-updates';
      const autoCheck = make('input');
      autoCheck.id = label.htmlFor = 'auto-check-updates';
      autoCheck.type = 'checkbox';
      autoCheck.checked = draft.autoCheckUpdates;
      autoCheck.onchange = () => draft.autoCheckUpdates = autoCheck.checked;
      row.append(label,make('small','sub','v{{VERSION}}'),check,autoCheck);
      card.append(row);
      updateCheckButton(checkingUpdates);
      note('登录后在托盘运行，保留暂停状态。每天仅向 GitHub 查询版本信息。');
      group('键盘和粘贴');
      const keys = ['Ctrl+Shift+C','Ctrl+Alt+V','Ctrl+Shift+V','Alt+V'];
      select('shortcut','打开历史',Object.fromEntries(keys.map(x => [x,x])));
      toggle('autoPaste','选择记录后自动粘贴');
      toggle('plain','默认移除格式');
      note('按 Alt 切换复制与粘贴，按 Shift 移除格式。自动粘贴会返回原窗口。');
      group('搜索和排序');
      select('mode','搜索模式',{exact:'精确子串',fuzzy:'模糊',regexp:'正则表达式',mixed:'混合'});
      select('sort','每日记录排序',{last:'上次复制时间',first:'首次复制时间',count:'复制次数'});
      note('混合模式依次尝试精确子串、正则表达式和模糊搜索。');
    } else if (name==='appearance') {
      floatingIconControls();
      group('历史窗口');
      select('theme','外观',{system:'跟随系统',light:'浅色',dark:'深色'});
      toggle('compact','紧凑窗口');
      toggle('center','在屏幕中央打开');
      toggle('preview','打开时显示预览');
      toggle('pinsBottom','将置顶项放在底部');
      note('右键单击置顶项可更改快捷键和顺序。按 Ctrl+空格可随时切换预览。');
    } else if (name==='storage') {
      group('本地存储');
      const input = field('directory','text','本地目录');
      const row = make('div','row');
      row.append(input,button('浏览…',async () => {
        const dir = await call('chooseFolder');
        if (dir) input.value = draft.directory = dir;
      },'linkButton'));
      card.append(row);
      const links = make('div','bar');
      links.append(button('打开当前目录',() => call('openFolder'),'linkButton'), make('span','spacer'),
        button('恢复默认路径',() => { input.value=root; draft.directory=root; },'linkButton'));
      card.append(links);
      note('历史和索引保存在 Storage.sqlite 中。切换目录会打开独立的历史库，原目录的数据会保留。设置文件位于 ' + root + '。');
      group('保留记录');
      line('每日普通记录上限',field('daily','number','1–5000'));
      toggle('clearOnQuit','退出时清除普通记录');
      note('每天可保留 1 到 5,000 条普通记录，置顶项单独保留。调低上限会清除所有日期中超出上限的旧记录。');
    } else if (name==='privacy') {
      group('隐私');
      toggle('consent','记录剪贴板历史');
      toggle('text','文字');
      toggle('rich','保留 HTML 和 RTF 格式');
      toggle('images','图片');
      toggle('ocr','使用 Windows 在本机识别图片文字');
      toggle('files','文件引用');
      note('图片识别取决于系统 OCR 和本机语言包。停用记录不会删除已有历史。');
      page.append(button('离线阅读隐私政策',privacy,'linkButton'));
    } else {
      group('来源应用');
      toggle('onlyListed','仅记录列表中的应用');
      const apps = make('div','row');
      apps.append(field('apps','multiline','每行一个程序名或完整路径，例如 example.exe'));
      card.append(apps);
      note('默认忽略列表中的应用。启用“仅记录”后只允许列表中的来源。');
      group('忽略匹配的文字');
      const patterns = make('div','row');
      patterns.append(field('patterns','multiline','每行一个正则表达式，例如 ^验证码'));
      card.append(patterns);
      note('匹配任一规则时跳过本次复制。');
    }
    page.scrollTop = 0;
  }
  for (const [key,text] of Object.entries({general:'通用',appearance:'外观',storage:'存储',privacy:'隐私',ignore:'忽略'})) {
    const b = button(text,()=>tab(key));
    b.dataset.tab = key;
    nav.append(b);
  }
  const bottom = make('div','actions');
  const save = async () => {
    apply.disabled = true;
    try {
      await call('apply',{settings:draft});
      showHistory(true);
    } finally {apply.disabled=false;}
  };
  const apply = button('保存',() => {
    if (!Number.isInteger(draft.daily) || draft.daily<1 || draft.daily>5000) return notify('每日上限须为 1 到 5000 的整数');
    const warnings = [];
    if (draft.directory !== cfg.directory) warnings.push('切换后使用新目录下的历史库，现有的记录留在原目录。新目录中的历史也将按每日上限整理。');
    if (draft.daily < cfg.daily) warnings.push('所有日期将只保留最近的 ' + draft.daily + ' 条普通记录。被清除的内容无法恢复。');
    if (warnings.length) promptBox('确认更改存储设置',make('p','',warnings.join('\n')),'确认保存',save,true);
    else save();
  },'primary');
  bottom.append(button('取消',cancel,'secondary'), apply);
  $('screen').replaceChildren(bar,nav,page,bottom);
  tab(initial);
}

post('ready');
