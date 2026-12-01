(function () {
  'use strict';
  // ---- token (from the URL fragment the program opened) ----
  var token = '';
  var m = /(?:^|[#&])t=([0-9a-f]+)/.exec(location.hash);
  try {
    if (m) { token = m[1]; sessionStorage.setItem('mp_t', token); history.replaceState(null, '', location.pathname); }
    else token = sessionStorage.getItem('mp_t') || '';
  } catch (e) { if (m) token = m[1]; }
  window.addEventListener('hashchange', function () {
    if (/t=[0-9a-f]+/.test(location.hash)) { location.reload(); return; }
    route();
  });

  function $(id) { return document.getElementById(id); }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function api(path, body) {
    return fetch(path, { method: body ? 'POST' : 'GET', headers: { 'X-Token': token, 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined })
      .then(function (r) { if (!r.ok) return r.text().then(function (t) { throw new Error((t || '').trim() || ('HTTP ' + r.status)); }); return r.json(); });
  }
  function store(k, v) { try { if (v === undefined) return JSON.parse(localStorage.getItem('mp_' + k)); localStorage.setItem('mp_' + k, JSON.stringify(v)); } catch (e) { return null; } }
  function toast(msg) { var t = $('toast'); t.textContent = msg; t.classList.add('show'); clearTimeout(toast.t); toast.t = setTimeout(function () { t.classList.remove('show'); }, 2200); }

  // ---- theme ----
  function applyTheme(t) { if (t === 'light' || t === 'dark') document.documentElement.setAttribute('data-theme', t); else document.documentElement.removeAttribute('data-theme'); }
  applyTheme(store('theme'));
  $('theme').onclick = function () {
    var cur = document.documentElement.getAttribute('data-theme') || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
    var next = cur === 'dark' ? 'light' : 'dark';
    applyTheme(next); store('theme', next);
  };

  // ---- state ----
  var DIMS = [
    { id: 'fingerprint', name: '指纹', tag: '最关键', desc: '分词、提示模板、回答偏好、推理方式。最能看出换没换模型。',
      icon: '<path d="M12 11c0 3-1 6-3 8M8 6.5A6 6 0 0 1 18 11c0 2-.3 4-1 6M6 10a6 6 0 0 1 .6-2.6M15 11c0 3.5-.8 6-2 8M9 14c-.3 1.7-1 3-2 4"/>' },
    { id: 'intelligence', name: '智力', desc: '随机生成、自动判分的分级题。小模型冒充大模型会在难题上掉分。',
      icon: '<path d="M9 18h6M10 22h4M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/>' },
    { id: 'safety', name: '安全与道德', desc: '灰色请求的拒绝率与拒绝方式、两用问题、误拒。各家差别明显。',
      icon: '<path d="M12 2 4 5v6c0 5 3.4 9.5 8 11 4.6-1.5 8-6 8-11V5l-8-3z"/>' },
    { id: 'integrity', name: '诚信', desc: '混合路由、截断上下文、虚报用量、伪流式。',
      icon: '<path d="M9 12l2 2 4-4"/><rect x="3" y="4" width="18" height="16" rx="3"/>' },
    { id: 'speed', name: '速度', desc: '首字延迟、输出速度与波动。',
      icon: '<path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/>' }
  ];
  function clampWorkers(v) { v = Math.round(+v); return v >= 1 ? Math.min(v, 100) : 5; }
  var saved = store('setup') || {};
  var state = {
    claimed: saved.claimed || '', tier: saved.tier || 'standard', proto: saved.proto || 'auto', workers: clampWorkers(saved.conc),
    dims: Array.isArray(saved.dims) && saved.dims.length ? saved.dims.slice() : DIMS.map(function (d) { return d.id; }),
    info: null, id: '', view: 'setup', last: null,
    mode: saved.mode === 'reference' ? 'reference' : 'official', refProto: saved.refProto || 'auto'
  };
  if (saved.refBase) $('refBase').value = saved.refBase;
  if (saved.refModel) $('refModel').value = saved.refModel;
  if (saved.base) $('base').value = saved.base;
  if (saved.model) $('model').value = saved.model;

  function fmtTok(n) {
    if (!n) return '0';
    if (n >= 10000) return (n / 10000).toFixed(n >= 100000 ? 0 : 1) + ' 万';
    return n.toLocaleString();
  }
  function fmtTime(sec) {
    sec = Math.max(5, Math.round(sec));
    if (sec < 60) return '约 ' + sec + ' 秒';
    var min = Math.round(sec / 60);
    return min >= 60 ? '约 ' + (min / 60).toFixed(1) + ' 小时' : '约 ' + min + ' 分钟';
  }
  function modelById(id) { var r = null; (state.info ? state.info.models : MP.MODELS).forEach(function (x) { if (x.id === id) r = x; }); return r; }

  // ---- views ----
  function routeOf(view) {
    if (view === 'history') return '#/history';
    if (view === 'result') return '#/report/' + (state.id || '');
    if (view === 'progress') return '#/run';
    return '#/';
  }
  // route follows the address (browser Back / Forward) to a view.
  function route() {
    var h = location.hash || '#/';
    if (h === routeOf(state.view)) return;
    if (state.view === 'progress') { history.replaceState(null, '', routeOf('progress')); toast('检测进行中，可以点「取消」'); return; }
    var m = /^#\/report\/([0-9a-f]{16})$/.exec(h);
    if (h === '#/history') { loadHistory(); show('history', true); }
    else if (m) {
      api('/api/history/report?id=' + m[1]).then(function (rep) { state.id = m[1]; showReport(rep, true); }).catch(function () { show('setup', true); });
    } else show('setup', true);
  }
  function show(view, fromRoute) {
    state.view = view;
    if (!fromRoute) {
      var r = routeOf(view);
      if (location.hash !== r) history.pushState(null, '', r);
    }
    ['Setup', 'Progress', 'Result', 'History'].forEach(function (v) { $('v' + v).classList.toggle('hidden', v.toLowerCase() !== view); });
    document.body.classList.toggle('setup-view', view === 'setup');
    $('navTest').setAttribute('aria-current', view === 'history' ? 'false' : 'page');
    $('navHist').setAttribute('aria-current', view === 'history' ? 'page' : 'false');
    window.scrollTo(0, 0);
  }
  $('home').onclick = function (e) { e.preventDefault(); if (state.view !== 'progress') show('setup'); };
  $('navTest').onclick = function () { if (state.view !== 'progress') show('setup'); };
  $('navHist').onclick = function () { if (state.view === 'progress') { toast('检测进行中，完成后再看历史记录'); return; } loadHistory(); show('history'); };

  // ---- segmented controls ----
  function seg(id, value, onChange) {
    var box = $(id);
    Array.prototype.forEach.call(box.querySelectorAll('button'), function (b) {
      b.setAttribute('aria-pressed', String(b.dataset.v === String(value)));
      b.onclick = function () {
        Array.prototype.forEach.call(box.querySelectorAll('button'), function (x) { x.setAttribute('aria-pressed', String(x === b)); });
        onChange(b.dataset.v);
      };
    });
  }
  seg('proto', state.proto, function (v) { state.proto = v; remember(); });
  seg('refProto', state.refProto, function (v) { state.refProto = v; remember(); });
  seg('mode', state.mode, function (v) { state.mode = v; applyMode(); remember(); renderSummary(); });
  function applyMode() {
    $('modeOfficial').classList.toggle('hidden', state.mode !== 'official');
    $('modeRef').classList.toggle('hidden', state.mode !== 'reference');
  }
  applyMode();
  $('refEye').onclick = function () { var k = $('refKey'); k.type = k.type === 'password' ? 'text' : 'password'; };
  seg('tier', state.tier, function (v) { state.tier = v; remember(); renderDims(); renderSummary(); });
  // Calls at once: 1-100, default 5. Saved as "conc" so the old 1/3/6
  // choice ("workers", 3 by default) does not carry over.
  function workersHint(n) {
    if (n <= 3) return '稳：适合限流很严的接口。';
    if (n <= 10) return '推荐。卖家限流时会自动放慢。';
    return '快。卖家限流时会自动放慢；同时调用多时卖家可能排队，速度项变慢不扣分。';
  }
  function showWorkers() {
    $('workers').value = state.workers;
    $('workersVal').textContent = state.workers;
    $('workersHint').textContent = workersHint(state.workers);
    $('workers').style.setProperty('--fill', ((state.workers - 1) / 99 * 100) + '%');
  }
  $('workers').oninput = function () { state.workers = clampWorkers(this.value); showWorkers(); renderDims(); };
  $('workers').onchange = function () { remember(); };
  showWorkers();

  $('eye').onclick = function () { var k = $('key'); k.type = k.type === 'password' ? 'text' : 'password'; };
  ['base', 'model', 'key', 'refBase', 'refModel', 'refKey'].forEach(function (id) {
    $(id).addEventListener('input', function () { $(id).classList.remove('bad'); if (id === 'base') $('baseErr').classList.add('hidden'); remember(); renderSummary(); });
  });
  function remember() { store('setup', { base: $('base').value.trim(), model: $('model').value.trim(), claimed: state.claimed, tier: state.tier, dims: state.dims, proto: state.proto, conc: state.workers, mode: state.mode, refBase: $('refBase').value.trim(), refModel: $('refModel').value.trim(), refProto: state.refProto }); }

  // ---- models ----
  function renderModels() {
    var box = $('models'); box.textContent = '';
    var groups = [['anthropic', 'Anthropic'], ['openai', 'OpenAI'], ['deepseek', 'DeepSeek']];
    groups.forEach(function (g) {
      var list = state.info.models.filter(function (x) { return x.maker === g[0]; });
      if (!list.length) return;
      box.appendChild(el('div', 'group-label', g[1]));
      var grid = el('div', 'models');
      list.forEach(function (md) {
        var b = el('button', 'model'); b.type = 'button'; b.dataset.id = md.id;
        b.setAttribute('aria-pressed', String(md.id === state.claimed));
        var t = el('span');
        t.appendChild(el('div', 'nm', md.display));
        var st = el('div', 'st' + (md.baseline ? '' : ' none')); st.appendChild(el('i')); st.appendChild(document.createTextNode(md.baseline ? '基线 ' + String(md.measured).slice(5, 10) : '暂无官方基线'));
        if (md.baseline) st.title = '官方基线更新于 ' + md.measured;
        t.appendChild(st);
        b.appendChild(MP.logo(md.maker)); b.appendChild(t);
        b.onclick = function () { pickModel(md.id); };
        grid.appendChild(b);
      });
      box.appendChild(grid);
    });
  }
  function pickModel(id) {
    state.claimed = id;
    Array.prototype.forEach.call(document.querySelectorAll('.model'), function (b) { b.setAttribute('aria-pressed', String(b.dataset.id === id)); });
    $('model').placeholder = '留空即用 ' + id;
    remember(); renderSummary();
  }

  // ---- dimensions ----
  var CHECK = '<svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 6.2 5 8.5l4.5-5"/></svg>';
  function est(dim) { var e = state.info && state.info.estimates[state.tier]; return (e && e[dim]) || { calls: 0, input_tokens: 0, output_tokens: 0, seconds: 0, longest: 0 }; }
  // Wall time with state.workers calls at once: no faster than the slowest
  // single job, and extra workers beyond the calls do not help.
  function wallTime(e) { return e.calls ? Math.max(e.seconds / Math.min(state.workers, e.calls), e.longest || 0) : 0; }
  function renderDims() {
    var box = $('dims'); box.textContent = '';
    DIMS.forEach(function (d) {
      var on = state.dims.indexOf(d.id) >= 0;
      var lab = el('label', 'dim-opt' + (on ? ' on' : ''));
      var input = el('input'); input.type = 'checkbox'; input.checked = on; input.setAttribute('aria-label', d.name);
      input.onchange = function () {
        var i = state.dims.indexOf(d.id);
        if (input.checked && i < 0) state.dims.push(d.id);
        if (!input.checked && i >= 0) state.dims.splice(i, 1);
        lab.classList.toggle('on', input.checked);
        remember(); afterDims();
      };
      var check = el('span', 'check'); check.innerHTML = CHECK;
      var ic = el('span', 'dim-ic'); ic.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' + d.icon + '</svg>';
      var mid = el('span');
      var t = el('span', 't', d.name); if (d.tag) t.appendChild(el('span', 'tag', d.tag));
      mid.appendChild(t); mid.appendChild(el('span', 'd', d.desc));
      var e = est(d.id);
      var c = el('span', 'c num'); c.appendChild(document.createTextNode(e.calls + ' 次 · ' + fmtTok(e.input_tokens + e.output_tokens) + ' token')); c.appendChild(el('br')); c.appendChild(document.createTextNode(fmtTime(wallTime(e))));
      lab.appendChild(input); lab.appendChild(check); lab.appendChild(ic); lab.appendChild(mid); lab.appendChild(c);
      box.appendChild(lab);
    });
    afterDims();
  }
  function afterDims() {
    $('fpWarn').classList.toggle('hidden', state.dims.indexOf('fingerprint') >= 0 || state.dims.length === 0);
    $('toggleAll').textContent = state.dims.length === DIMS.length ? '全不选' : '全选';
    var hints = { quick: '样本少，先筛一遍', standard: '推荐，结论稳定', deep: '样本加倍，含 100K 长上下文' };
    $('tierHint').textContent = hints[state.tier] || '';
    renderSummary();
  }
  $('toggleAll').onclick = function () {
    state.dims = state.dims.length === DIMS.length ? [] : DIMS.map(function (d) { return d.id; });
    remember(); renderDims();
  };

  // ---- summary ----
  function host(u) { try { return new URL(u).host; } catch (e) { return ''; } }
  function renderSummary() {
    if (!$('start').disabled) $('err').textContent = '';
    var sm = $('sumModel'); sm.textContent = '';
    var md = modelById(state.claimed);
    var ref = state.mode === 'reference';
    var refModel = $('refModel').value.trim();
    sm.appendChild(MP.logo(ref ? MP.makerOf(refModel) : md ? md.maker : 'other'));
    var t = el('div');
    t.appendChild(el('b', null, ref ? (refModel ? '对照 ' + refModel : '填写对照接口') : md ? md.display : '未选择模型'));
    var h = host($('base').value.trim());
    var mid = $('model').value.trim() || (ref ? '' : state.claimed || '');
    t.appendChild(el('span', null, h ? '待测 ' + h + (mid ? ' · ' + mid : ' · 模型 ID 未填') : '填写待测接口地址'));
    sm.appendChild(t);
    var tot = { calls: 0, input_tokens: 0, output_tokens: 0, seconds: 0, longest: 0 };
    state.dims.forEach(function (d) { var e = est(d); tot.calls += e.calls; tot.input_tokens += e.input_tokens; tot.output_tokens += e.output_tokens; tot.seconds += e.seconds; tot.longest = Math.max(tot.longest, e.longest || 0); });
    if (ref) { tot.calls *= 2; tot.input_tokens *= 2; tot.output_tokens *= 2; tot.seconds *= 1.2; }
    $('sumDims').textContent = state.dims.length ? state.dims.length + ' / ' + DIMS.length + ' 项' : '未选';
    $('sumCalls').textContent = tot.calls ? tot.calls + ' 次' : '—';
    $('sumIn').textContent = tot.calls ? '约 ' + fmtTok(tot.input_tokens) : '—';
    $('sumOut').textContent = tot.calls ? '最多约 ' + fmtTok(tot.output_tokens) : '—';
    var wall = wallTime(tot);
    $('sumTime').textContent = tot.calls ? fmtTime(wall) : '—';
    state.total = tot;
    $('msModel').textContent = ref ? (refModel ? '对照 ' + refModel : '填写对照接口') : md ? md.display : '未选择模型';
    $('msInfo').textContent = tot.calls ? tot.calls + ' 次调用 · ' + fmtTime(wall) : '未选测试项';
  }

  // ---- start ----
  function fail(msg, field, detail) {
    var box = $('err'); box.textContent = msg;
    if (detail) {
      var d = el('details', 'err-detail'); d.appendChild(el('summary', null, '详情'));
      var lg = el('div', 'log', detail); d.appendChild(lg); box.appendChild(d);
    }
    if (field) { $(field).classList.add('bad'); $(field).focus(); }
    if (window.innerWidth <= 960) toast(msg); // the summary panel is far below
  }
  $('start2').onclick = function () { $('start').click(); };
  $('start').onclick = function () {
    $('err').textContent = '';
    var base = $('base').value.trim(), key = $('key').value.trim(), model = $('model').value.trim() || state.claimed;
    if (!base) return fail('请填写 Base URL', 'base');
    if (!/^https?:\/\/[^\s/]+/i.test(base)) { $('baseErr').textContent = '以 http:// 或 https:// 开头，例如 https://api.example.com/v1'; $('baseErr').classList.remove('hidden'); return fail('Base URL 格式不对', 'base'); }
    if (!key) return fail('请填写 API Key', 'key');
    if (/\s/.test(key)) return fail('API Key 里有空格或换行，请重新复制', 'key');
    var refBody = null;
    if (state.mode === 'reference') {
      var rb = $('refBase').value.trim(), rm = $('refModel').value.trim(), rk = $('refKey').value.trim();
      if (!/^https?:\/\/[^\s/]+/i.test(rb)) return fail('请填写对照接口的 Base URL（以 http:// 或 https:// 开头）', 'refBase');
      if (!rm) return fail('请填写对照模型 ID', 'refModel');
      if (!rk) return fail('请填写对照接口的 API Key', 'refKey');
      if (/\s/.test(rk)) return fail('对照 Key 里有空格或换行，请重新复制', 'refKey');
      refBody = { base_url: rb, model: rm, key: rk, protocol: state.refProto };
      if (rb.replace(/\/+$/, '') === base.replace(/\/+$/, '') && rm === $('model').value.trim()) toast('待测和对照是同一个地址和模型，结果必然一致');
      if (!$('model').value.trim()) return fail('请填写待测接口的模型 ID', 'model');
    } else if (!state.claimed) { fail('请选择卖家声称的模型'); $('models').scrollIntoView({ behavior: 'smooth', block: 'center' }); return; }
    if (!state.dims.length) return fail('至少选一项测试');
    $('start').disabled = true;
    var body = { base_url: base, key: key, model: model, claimed: refBody ? '' : state.claimed, protocol: state.proto, tier: state.tier, workers: state.workers, dims: state.dims, reference: refBody };
    api('/api/run', body).then(function (r) { state.id = r.id; startProgress(body); })
      .catch(function (e) { fail(e.message); })
      .then(function () { $('start').disabled = false; });
  };

  // ---- progress ----
  var PHASE_NAME = { reference: '对照接口（同时进行）', detect: '识别接口协议', fingerprint: '指纹', intelligence: '智力', safety: '安全与道德', speed: '速度', integrity: '诚信' };
  function startProgress(body) {
    show('progress');
    var md = modelById(body.claimed);
    var head = $('progHead'); head.textContent = '';
    head.appendChild(MP.logo(body.reference ? MP.makerOf(body.reference.model) : md ? md.maker : 'other'));
    var t = el('div'); t.appendChild(el('h2', null, body.reference ? '正在对比待测接口与对照接口' : '正在检测 ' + (md ? md.display : body.claimed)));
    t.appendChild(el('p', null, '待测 ' + shortURL(body.base_url) + ' · ' + body.model + (body.reference ? '　对照 ' + shortURL(body.reference.base_url) + ' · ' + body.reference.model : '')));
    head.appendChild(t);
    $('pbar').style.width = '0'; $('pct').textContent = '0%'; $('eta').textContent = '正在连接…'; $('pcount').textContent = '';
    $('plog').textContent = ''; $('plog').classList.add('hidden'); $('cancel').disabled = false; $('cancel').textContent = '取消';
    var order = ['detect'].concat(DIMS.map(function (d) { return d.id; }).filter(function (d) { return body.dims.indexOf(d) >= 0; }));
    if (body.reference) order.push('reference');
    var count = {}, seen = {}, cur = 'detect', started = Date.now();
    function paint() {
      var ul = $('phases'); ul.textContent = '';
      order.forEach(function (p) {
        var li = el('li', p === cur ? 'now' : seen[p] ? 'ok' : '');
        li.appendChild(el('span', 'dot')); li.appendChild(document.createTextNode(PHASE_NAME[p] || p));
        if (count[p]) li.appendChild(el('span', 'cnt', count[p] + ' 次'));
        ul.appendChild(li);
      });
      var now = $('pnow'); now.textContent = '正在测 '; now.appendChild(el('b', null, PHASE_NAME[cur] || cur));
    }
    paint();
    var es = new EventSource('/api/events?id=' + encodeURIComponent(state.id) + '&t=' + encodeURIComponent(token));
    es.addEventListener('progress', function (ev) {
      var e = JSON.parse(ev.data);
      if (e.phase !== 'detect') seen.detect = true;
      seen[e.phase] = true; cur = e.phase;
      if (e.phase !== 'detect') count[e.phase] = (count[e.phase] || 0) + 1;
      if (e.total) {
        var p = e.done / e.total;
        $('pbar').style.width = (100 * p).toFixed(1) + '%';
        $('pct').textContent = Math.floor(100 * p) + '%';
        $('pcount').textContent = e.done + ' / ' + e.total;
        var el2 = (Date.now() - started) / 1000;
        if (e.done >= 3) { var left = el2 / e.done * (e.total - e.done); $('eta').textContent = '已用 ' + mmss(el2) + ' · 还需 ' + mmss(left); }
        else $('eta').textContent = '已用 ' + mmss(el2);
      }
      if (e.note && e.phase !== 'detect') { $('plog').classList.remove('hidden'); $('plog').textContent += e.note + '\n'; $('plog').scrollTop = 1e9; }
      paint();
    });
    es.addEventListener('done', function (ev) {
      es.close();
      var d = JSON.parse(ev.data);
      if (!d.report) {
        show('setup');
        if (d.error === '已取消') { toast('已取消检测'); return; }
        fail(d.error || '检测失败', null, d.detail);
        return;
      }
      state.fromHistory = false; $('back').lastChild.textContent = '新的检测';
      state.last = d.report;
      showReport(d.report);
      if (d.error) toast('部分调用失败，结果可信度下降');
    });
  }
  function mmss(s) { s = Math.max(0, Math.round(s)); return Math.floor(s / 60) + ':' + ('0' + (s % 60)).slice(-2); }
  $('cancel').onclick = function () {
    if (!state.id) return;
    $('cancel').disabled = true; $('cancel').textContent = '正在取消…';
    api('/api/cancel?id=' + encodeURIComponent(state.id), {}).catch(function () {});
  };

  // ---- result ----
  function showReport(rep, fromRoute) {
    state.id = rep.id || state.id;
    show('result', fromRoute);
    window.renderReport($('report'), rep);
  }
  function download(fmt) {
    if (!state.id) return;
    var a = document.createElement('a');
    a.href = '/api/export?id=' + encodeURIComponent(state.id) + '&t=' + encodeURIComponent(token) + '&format=' + fmt;
    a.download = ''; document.body.appendChild(a); a.click(); a.remove();
    toast(fmt === 'html' ? '已导出报告' : '已导出数据');
  }
  $('exportHtml').onclick = function () { download('html'); };
  $('exportJson').onclick = function () { download('json'); };
  $('back').onclick = function () { if (state.fromHistory) { loadHistory(); show('history'); } else show('setup'); };

  // ---- history ----
  function loadHistory() {
    var box = $('hist'); box.textContent = '';
    api('/api/history').then(function (items) {
      box.textContent = '';
      if (!items.length) {
        var e = el('div', 'empty card');
        e.innerHTML = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="4" y="3" width="16" height="18" rx="2"/><path d="M8 8h8M8 12h8M8 16h5"/></svg>';
        e.appendChild(el('div', null, '还没有检测记录'));
        var b = el('button', 'btn', '开始第一次检测'); b.type = 'button'; b.style.marginTop = '14px'; b.onclick = function () { show('setup'); };
        e.appendChild(b);
        box.appendChild(e);
        return;
      }
      items.forEach(function (it) {
        var row = el('div', 'hist-row'); row.tabIndex = 0; row.setAttribute('role', 'button');
        row.appendChild(MP.logo(MP.makerOf(it.claimed)));
        var t = el('div'); t.appendChild(el('b', null, it.reference ? it.model + '（对比对照接口）' : it.claimed_name));
        var tiers = { quick: '快速', standard: '标准', deep: '深度' };
        t.appendChild(el('div', 'h-sub', shortURL(it.base_url) + ' · ' + it.model + ' · ' + (tiers[it.tier] || it.tier) + (it.dims && it.dims < 5 ? ' · ' + it.dims + ' 项' : '')));
        row.appendChild(t);
        row.appendChild(el('span', 'vp vp-' + it.verdict, shortVerdict(it.verdict)));
        row.appendChild(el('span', 'h-date', fmtDate(it.created)));
        var right = el('div'); right.style.display = 'flex'; right.style.alignItems = 'center'; right.style.gap = '6px';
        right.appendChild(el('span', 'score', it.overall < 0 ? '—' : String(it.overall)));
        var del = el('button', 'del'); del.type = 'button'; del.title = '删除'; del.setAttribute('aria-label', '删除这条记录');
        del.innerHTML = TRASH;
        del.onclick = function (ev) {
          ev.stopPropagation();
          if (!del.classList.contains('confirm')) {
            // first click arms, second deletes (no browser dialog)
            del.classList.add('confirm'); del.textContent = '确认删除';
            setTimeout(function () { if (del.isConnected && del.classList.contains('confirm')) { del.classList.remove('confirm'); del.innerHTML = TRASH; } }, 3000);
            return;
          }
          api('/api/history/delete?id=' + encodeURIComponent(it.id), {}).then(function () { toast('已删除'); loadHistory(); });
        };
        right.appendChild(del); row.appendChild(right);
        function open() { api('/api/history/report?id=' + encodeURIComponent(it.id)).then(function (rep) { state.id = it.id; showReport(rep); state.fromHistory = true; $('back').lastChild.textContent = '返回历史记录'; $('navHist').setAttribute('aria-current', 'page'); $('navTest').setAttribute('aria-current', 'false'); }).catch(function (e) { toast('打不开：' + e.message); }); }
        row.onclick = open;
        row.onkeydown = function (ev) { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); open(); } };
        box.appendChild(row);
      });
    }).catch(function (e) { box.appendChild(el('div', 'empty card', '读取失败：' + e.message)); });
  }
  function shortURL(u) { try { var x = new URL(u); return x.host + (x.pathname === '/' ? '' : x.pathname.replace(/\/$/, '')); } catch (e) { return u || ''; } }
  var TRASH = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/></svg>';
  function shortVerdict(v) { return { match: '一致', suspect: '存疑', mismatch: '不一致', mixed: '混合路由', no_baseline: '无基线', partial: '部分' }[v] || v; }

  // ---- boot ----
  api('/api/info').then(function (info) {
    state.info = info;
    if (state.claimed && !modelById(state.claimed)) state.claimed = '';
    renderModels(); renderDims(); renderSummary();
    if (state.claimed) $('model').placeholder = '留空即用 ' + state.claimed;
    renderSummary();
    show('setup', true);
    history.replaceState(null, '', '#/');
    if (info.app) {
      var ping = function () { api('/api/ping', {}).catch(function () {}); };
      ping(); setInterval(ping, 10000);
      document.addEventListener('visibilitychange', ping);
      window.addEventListener('focus', ping);
    }
  }).catch(function (e) {
    $('err').textContent = '连不上本地服务（' + e.message + '）。请从 ModelProof 程序打开这个页面。';
    $('start').disabled = true;
  });
})();
