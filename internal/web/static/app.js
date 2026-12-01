(function () {
  var token = '';
  var m = /(?:^|[#&])t=([0-9a-f]+)/.exec(location.hash);
  try {
    if (m) { token = m[1]; sessionStorage.setItem('mp_t', token); history.replaceState(null, '', location.pathname); }
    else token = sessionStorage.getItem('mp_t') || '';
  } catch (e) { if (m) token = m[1]; }
  window.addEventListener('hashchange', function () { if (/t=[0-9a-f]+/.test(location.hash)) location.reload(); });
  function $(id) { return document.getElementById(id); }
  function api(path, body) {
    return fetch(path, { method: body ? 'POST' : 'GET', headers: { 'X-Token': token, 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined })
      .then(function (r) { if (!r.ok) return r.text().then(function (t) { throw new Error(t.trim() || ('HTTP ' + r.status)); }); return r.json(); });
  }
  var state = { claimed: '', tier: 'quick', id: '' };
  var LOGO = { anthropic: 'A', openai: 'O', deepseek: 'D' };
  var TIERS = [
    { id: 'quick', name: '快速', bars: 1, desc: '分词指纹、每类 2 道智力题、安全抽样、速度。先筛一遍。推理模型输出约 2 倍。', time: '约 1–3 分钟' },
    { id: 'standard', name: '标准', bars: 2, desc: '每类 8 道智力题、全部安全题、重复计数、16K 长上下文。', time: '约 5–10 分钟' },
    { id: 'deep', name: '深度', bars: 3, desc: '每类 16 道智力题、安全题各 2 次、100K 长上下文。', time: '约 15–30 分钟' }
  ];
  function fmt(n) { return n >= 10000 ? (n / 10000).toFixed(n >= 100000 ? 0 : 1) + ' 万' : String(n); }

  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }

  api('/api/info').then(function (info) {
    var box = $('models');
    info.models.forEach(function (md) {
      var b = el('button', 'model'); b.type = 'button'; b.dataset.id = md.id;
      var lg = el('span', 'logo lg-' + (LOGO[md.maker] ? md.maker : 'other'), LOGO[md.maker] || '?');
      var t = el('span'); t.appendChild(el('div', 'nm', md.display)); t.appendChild(el('div', 'sub', md.baseline ? ('官方基线 ' + md.measured) : '暂无官方基线'));
      b.appendChild(lg); b.appendChild(t);
      b.onclick = function () { pickModel(md.id); };
      box.appendChild(b);
    });
    var tb = $('tiers');
    TIERS.forEach(function (t) {
      var e = info.estimates[t.id] || {};
      var b = el('button', 'tier'); b.type = 'button'; b.dataset.id = t.id;
      var head = el('div', 't'); var bars = el('span', 'bars');
      for (var i = 0; i < 3; i++) { var bi = el('i'); bi.style.height = (6 + i * 4) + 'px'; if (i >= t.bars) bi.style.opacity = '.25'; bars.appendChild(bi); }
      head.appendChild(bars); head.appendChild(document.createTextNode(t.name));
      b.appendChild(head); b.appendChild(el('div', 'd', t.desc));
      b.appendChild(el('div', 'c', e.calls + ' 次调用 · 输入约 ' + fmt(e.input_tokens) + ' · 输出约 ' + fmt(e.output_tokens) + ' token · ' + t.time));
      b.onclick = function () { pickTier(t.id); };
      tb.appendChild(b);
    });
    pickTier('quick');
  }).catch(function (e) { $('err').textContent = '无法连接本地服务：' + e.message + '（请从程序打印的地址打开）'; });

  function pickModel(id) {
    state.claimed = id;
    document.querySelectorAll('.model').forEach(function (b) { b.classList.toggle('on', b.dataset.id === id); });
    if (!$('model').value) $('model').placeholder = id;
  }
  function pickTier(id) {
    state.tier = id;
    document.querySelectorAll('.tier').forEach(function (b) { b.classList.toggle('on', b.dataset.id === id); });
  }
  $('eye').onclick = function () { var k = $('key'); k.type = k.type === 'password' ? 'text' : 'password'; };

  var PHASES = [['detect', '识别协议'], ['fingerprint', '指纹'], ['intelligence', '智力'], ['safety', '安全'], ['speed', '速度'], ['integrity', '诚信']];
  function showPhases(now, seen) {
    var p = $('phases'); p.textContent = '';
    PHASES.forEach(function (ph) {
      var cls = 'phase' + (ph[0] === now ? ' now' : seen[ph[0]] ? ' ok' : '');
      p.appendChild(el('span', cls, ph[1]));
    });
  }

  $('start').onclick = function () {
    $('err').textContent = '';
    var body = { base_url: $('base').value.trim(), key: $('key').value.trim(), model: $('model').value.trim() || state.claimed,
      claimed: state.claimed, protocol: $('proto').value, tier: state.tier, workers: +$('workers').value };
    if (!body.base_url) { $('err').textContent = '请填写 Base URL'; return; }
    if (!body.key) { $('err').textContent = '请填写 API Key'; return; }
    if (!state.claimed) { $('err').textContent = '请选择卖家声称的模型'; return; }
    if (!body.model) { $('err').textContent = '请填写模型 ID'; return; }
    $('start').disabled = true;
    api('/api/run', body).then(function (r) {
      state.id = r.id;
      $('setup').classList.add('hidden'); $('progress').classList.remove('hidden'); $('result').classList.add('hidden');
      $('ptitle').textContent = '检测中…'; $('pbar').style.width = '0'; $('plog').textContent = ''; $('pcount').textContent = '';
      var seen = {}; showPhases('detect', seen);
      var es = new EventSource('/api/events?id=' + r.id + '&t=' + token);
      es.addEventListener('progress', function (ev) {
        var e = JSON.parse(ev.data);
        seen[e.phase] = true;
        if (e.total) { $('pbar').style.width = (100 * e.done / e.total) + '%'; $('pcount').textContent = e.done + ' / ' + e.total; }
        showPhases(e.phase, seen);
        if (e.note) { var line = el('div', null, e.note); $('plog').appendChild(line); $('plog').scrollTop = 1e9; }
      });
      es.addEventListener('done', function (ev) {
        es.close();
        var d = JSON.parse(ev.data);
        $('start').disabled = false;
        if (!d.report) {
          $('progress').classList.add('hidden'); $('setup').classList.remove('hidden');
          $('err').textContent = d.error || '检测失败';
          return;
        }
        $('progress').classList.add('hidden'); $('result').classList.remove('hidden');
        window.renderReport($('report'), d.report);
        window.scrollTo({ top: 0, behavior: 'smooth' });
      });
      es.onerror = function () { /* the browser retries; done closes it */ };
    }).catch(function (e) { $('start').disabled = false; $('err').textContent = e.message; });
  };
  $('cancel').onclick = function () { if (state.id) api('/api/cancel?id=' + state.id, {}); $('ptitle').textContent = '正在取消…'; };
  function download(fmt) { location.href = '/api/export?id=' + state.id + '&t=' + token + '&format=' + fmt; }
  $('exportHtml').onclick = function () { download('html'); };
  $('exportJson').onclick = function () { download('json'); };
  $('again').onclick = function () { $('result').classList.add('hidden'); $('setup').classList.remove('hidden'); };
})();
