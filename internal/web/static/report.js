// Renders a ModelProof report. Strings from the report go in as text, never
// as HTML: model names and errors come from the tested endpoint.
(function () {
  var I = window.I18N || { t: function (s) { var a = arguments; return s.replace(/\{(\d)\}/g, function (_, i) { return a[+i + 1]; }); }, pick: function (zh) { return zh; }, lang: 'zh' };
  var t = I.t, pick = I.pick;
  var SVGNS = 'http://www.w3.org/2000/svg';
  function h(tag, attrs, kids) {
    var el = document.createElement(tag);
    if (attrs) for (var k in attrs) {
      if (attrs[k] == null) continue;
      if (k === 'class') el.className = attrs[k];
      else if (k === 'text') el.textContent = attrs[k];
      else el.setAttribute(k, attrs[k]);
    }
    (kids || []).forEach(function (c) { if (c != null && c !== false) el.appendChild(typeof c === 'string' ? document.createTextNode(c) : c); });
    return el;
  }
  function svg(tag, attrs, kids) {
    var el = document.createElementNS(SVGNS, tag);
    for (var k in attrs) el.setAttribute(k, attrs[k]);
    (kids || []).forEach(function (c) { el.appendChild(c); });
    return el;
  }
  function color(score) {
    if (score < 0) return 'var(--border-strong)';
    if (score >= 80) return 'var(--success)';
    if (score >= 60) return 'var(--warning)';
    return 'var(--danger)';
  }
  function pill(score) {
    if (score < 0) return h('span', { class: 'pill p-na', text: '—' });
    return h('span', { class: 'pill ' + (score >= 80 ? 'p-good' : score >= 60 ? 'p-warn' : 'p-bad'), text: String(score) });
  }
  var ICONS = {
    bad: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm4.3 12.9-1.4 1.4L12 13.4l-2.9 2.9-1.4-1.4 2.9-2.9-2.9-2.9 1.4-1.4 2.9 2.9 2.9-2.9 1.4 1.4-2.9 2.9z',
    warn: 'M1 21h22L12 2 1 21zm12-3h-2v-2h2v2zm0-4h-2v-4h2v4z',
    good: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm-2 15-5-5 1.4-1.4 3.6 3.6 7.6-7.6L19 8l-9 9z',
    info: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm1 15h-2v-6h2v6zm0-8h-2V7h2v2z'
  };
  var ICONCOLOR = { bad: 'var(--danger)', warn: 'var(--warning)', good: 'var(--success)', info: 'var(--info)' };
  function icon(level) {
    return svg('svg', { viewBox: '0 0 24 24', 'aria-hidden': 'true' }, [svg('path', { d: ICONS[level] || ICONS.info, fill: ICONCOLOR[level] || ICONCOLOR.info })]);
  }
  // Only some dimensions measured: the score covers those alone, so it is
  // drawn neutral rather than green/red to avoid reading as a verdict.
  function ring(score, partial) {
    var r = 54, c = 2 * Math.PI * r, v = score < 0 ? 0 : score;
    var fg = svg('circle', { cx: 64, cy: 64, r: r, fill: 'none', stroke: partial ? 'var(--info)' : color(score), 'stroke-width': 11, 'stroke-linecap': 'round', 'stroke-dasharray': c, 'stroke-dashoffset': c });
    fg.style.transition = 'stroke-dashoffset 1.1s cubic-bezier(.2,.8,.2,1)';
    setTimeout(function () { fg.setAttribute('stroke-dashoffset', c * (1 - v / 100)); }, 30);
    return h('div', { class: 'ring' }, [
      svg('svg', { viewBox: '0 0 128 128' }, [svg('circle', { cx: 64, cy: 64, r: r, fill: 'none', stroke: 'var(--surface-3)', 'stroke-width': 11 }), fg]),
      h('div', { class: 'v' }, [h('div', {}, [h('b', { text: score < 0 ? '—' : String(score) }), h('span', { text: t(score < 0 ? '无官方基线' : partial ? '已测项一致度' : (window.__mpRef ? '与对照一致度' : '与官方一致度')) })])])
    ]);
  }
  function card(title, kids, sub) {
    return h('section', { class: 'card fade-in' }, [h('h2', { text: t(title) }), sub ? h('p', { class: 'sub', text: sub }) : null].concat(kids));
  }
  var TIER = { quick: '快速', standard: '标准', deep: '深度' };
  var PROTO = { openai: 'OpenAI', anthropic: 'Anthropic' };
  window.fmtDate = function (d) {
    d = new Date(d); if (isNaN(d)) return '';
    function p(n) { return ('0' + n).slice(-2); }
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
  };
  var DIMNAME = { fingerprint: '指纹', intelligence: '智力', safety: '安全与道德', integrity: '诚信' };
  var VERDICT_ICON = { match: 'good', suspect: 'warn', no_baseline: 'info', partial: 'info', mismatch: 'bad', mixed: 'bad' };
  function host(u) { try { return new URL(u).host; } catch (e) { return u || ''; } }

  window.renderReport = function (el, r, opts) {
    opts = opts || {};
    el.textContent = '';
    var s = r.summary || {};
    var ep = (r.run && r.run.endpoint) || {};
    if (opts.export) {
      var mark = svg('svg', { viewBox: '0 0 64 64' }, [
        svg('defs', {}, [svg('linearGradient', { id: 'mpX', x1: 0, y1: 0, x2: 0, y2: 1 }, [svg('stop', { offset: 0, 'stop-color': '#5b7cff' }), svg('stop', { offset: 1, 'stop-color': '#2f49e3' })])]),
        svg('path', { d: 'M32 4 9 13.5v15.5C9 44 18.8 56.6 32 60c13.2-3.4 23-16 23-31V13.5L32 4z', fill: 'url(#mpX)' }),
        svg('path', { d: 'M19.5 42V21l12.5 14 12.5-14v21', fill: 'none', stroke: '#fff', 'stroke-width': 6, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })]);
      el.appendChild(h('div', { class: 'export-head' }, [mark, h('b', { text: t('ModelProof 模型验真 · 检测报告') }), h('span', { text: fmtDate(r.created) })]));
    }

    // verdict
    window.__mpRef = !!r.reference;
    var maker = window.MP ? MP.makerOf(r.claimed) : 'other';
    var meta = h('div', { class: 'meta' }, [
      r.reference ? h('div', {}, [t('待测') + ' ', h('b', { text: ep.model || '—' }), ' · ', h('b', { text: ep.base_url || '—' })]) :
        h('div', {}, [t('所称模型') + ' ', h('b', { text: pick(r.claimed_name, r.claimed_name_en) }), '　' + t('接口模型') + ' ', h('b', { text: ep.model || '—' })]),
      r.reference ? null : h('div', {}, [t('地址') + ' ', h('b', { text: ep.base_url || '—' }), ep.protocol ? h('span', { class: 'nowrap', text: '　' + t('协议') + ' ' + PROTO[ep.protocol] }) : '']),
      r.reference && r.ref_endpoint ? h('div', {}, [t('对照') + ' ', h('b', { text: r.ref_endpoint.model }), ' · ', h('b', { text: r.ref_endpoint.base_url }), t('（同一套题同时测）')]) :
        h('div', { text: r.baseline ? t('官方基线：{0} · 更新于 {1} · {2} 轮', pick(r.baseline.source, r.baseline.source_en), r.baseline.measured, r.baseline.runs) : t('官方基线：暂无，只给出绝对指标') })
    ]);
    var legend = r.overall >= 0 ? h('div', { class: 'legend' }, [
      h('span', {}, [h('i', { style: 'background:var(--success)' }), t('80+ 一致')]),
      h('span', {}, [h('i', { style: 'background:var(--warning)' }), t('60–79 存疑')]),
      h('span', {}, [h('i', { style: 'background:var(--danger)' }), t('60 以下 不一致')]),
      h('span', { text: t('分词或身份有明确证据时，以证据为准') })]) : null;
    el.appendChild(h('section', { class: 'card hero fade-in' }, [ring(r.overall, r.verdict === 'partial'),
      h('div', {}, [h('p', { class: 'verdict v-' + r.verdict }, [icon(VERDICT_ICON[r.verdict] || 'info'), pick(r.verdict_text, r.verdict_text_en)]),
        r.conclusion ? h('p', { class: 'conclusion', text: pick(r.conclusion, r.conclusion_en) }) : null, meta, legend])]));

    // distance to every official model
    if (window.MP) {
      var byId = {};
      (r.similar || []).forEach(function (x) { byId[x.model] = x; });
      var best = (r.similar && r.similar[0]) ? r.similar[0].model : '';
      var rows = MP.MODELS.map(function (m) { return { m: m, s: byId[m.id] }; });
      rows.sort(function (a, b) { return (b.s ? b.s.score : -1) - (a.s ? a.s.score : -1); });
      var sim = h('div', { class: 'sim' });
      var bars = [];
      rows.forEach(function (row) {
        var i = h('i'); bars.push([i, row.s ? Math.max(0, row.s.score) : 0]);
        var val = row.s ? h('span', { class: 'val' }, [String(row.s.score), h('small', { text: ' / 100' })]) : h('span', { class: 'val nb', text: t('无基线') });
        sim.appendChild(h('div', { class: 'sim-row' + (!r.reference && row.m.id === r.claimed ? ' me' : '') + (row.m.id === best ? ' best' : '') }, [
          MP.logo(MP.makerOf(row.m.id)), h('span', { text: row.m.name + (!r.reference && row.m.id === r.claimed ? t('（所称）') : '') }), h('div', { class: 'track' }, [i]), val]));
      });
      setTimeout(function () { bars.forEach(function (b) { b[0].style.width = b[1] + '%'; }); }, 40);
      var simNote = t(r.reference ? '待测接口和我们实测的每个官方模型有多像（0–100），供参考。' : '这个接口和每个官方模型有多像（0–100）。真货应当是所称模型排第一，且分数在 80 以上。');
      if (!r.baseline && !r.reference) simNote = t('所称模型还没有官方基线，下面只能看出它更像哪些已测过的模型。');
      var sims = r.similar || [];
      if (r.baseline && sims.length > 1 && sims[0].model === r.claimed && sims[0].score - sims[1].score <= 3) simNote += t(' 注意：第一名和第二名只差 {0} 分，区分度低。', sims[0].score - sims[1].score);
      el.appendChild(card('与各官方模型的相似度', [sim], simNote));
    }

    // dimensions
    var grid = h('div', { class: 'dims-grid' });
    (r.dims || []).forEach(function (d) {
      var bar = h('i'); bar.style.width = (d.score < 0 ? 0 : d.score) + '%'; bar.style.background = color(d.score);
      var tested = d.tested !== false;
      grid.appendChild(h('div', { class: 'dimc' + (d.few ? ' few' : '') }, [
        h('div', { class: 'k' }, [pick(d.label, d.label_en), d.few && tested ? h('span', { class: 'few-tag', text: t('样本少') }) : null]),
        h('div', { class: 's' }, [!tested ? h('small', { text: t('未测') }) : d.score < 0 ? h('small', { text: t('未比较') }) : String(d.score)]),
        h('div', { class: 'b' }, [bar]),
        h('div', { class: 'x', text: tested ? pick(d.value || '', d.value_en) : t('本次未选') })
      ]));
    });
    el.appendChild(card('各维度', [grid]));

    // findings
    if (r.findings && r.findings.length) {
      var ul = h('ul', { class: 'findings' });
      r.findings.forEach(function (f) { ul.appendChild(h('li', { class: 'f-' + f.level }, [icon(f.level), h('span', { text: pick(f.text, f.en) })])); });
      el.appendChild(card('依据', [ul]));
    }

    // metrics, by dimension
    var groups = {};
    (r.rows || []).forEach(function (row) { (groups[row.dim] = groups[row.dim] || []).push(row); });
    var box = [];
    ['fingerprint', 'intelligence', 'safety', 'integrity'].forEach(function (dim) {
      var list = groups[dim]; if (!list) return;
      var dd = (r.dims || []).filter(function (x) { return x.key === dim; })[0];
      var tb = h('tbody');
      list.forEach(function (row) {
        tb.appendChild(h('tr', {}, [h('td', { class: 'l', text: pick(row.label, row.label_en) }), h('td', {}, [pill(row.score)]), h('td', { text: row.value }), h('td', { text: row.base || '—' }), h('td', { class: 'n', text: pick(row.note || '', row.note_en) })]));
      });
      box.push(h('details', { class: 'grp' }, [
        h('summary', {}, [t(DIMNAME[dim] || dim), dd ? pill(dd.score) : null, h('span', { class: 'fine', text: t('{0} 项', list.length) })]),
        h('div', { class: 'table-wrap' }, [h('table', { class: 'm' }, [h('thead', {}, [h('tr', {}, [h('th', { text: t('指标') }), h('th', { text: t('一致度') }), h('th', { text: t('本次') }), h('th', { text: t(r.reference ? '对照' : '官方') }), h('th', { class: 'n', text: '' })])]), tb])])
      ]));
    });
    if (box.length) el.appendChild(card('全部指标', box, t(r.reference ? '点开查看每一项与对照接口的对比。' : '点开查看每一项与官方的对比。')));

    // run
    var names = r.run && r.run.reported_models ? Object.keys(r.run.reported_models).join(I.lang === 'en' ? ', ' : '、') : '';
    var errs = (r.run && r.run.errors) || [];
    el.appendChild(card('本次测试', [
      h('div', { class: 'stats' }, [
        r.reference ? h('b', { text: t('待测接口') }) : null,
        h('span', {}, [t('测试深度') + ' ', h('b', { text: TIER[s.tier] ? t(TIER[s.tier]) : (s.tier || '—') })]),
        h('span', {}, [t('调用') + ' ', h('b', { text: String(s.calls || 0) }), s.errors ? t('（{0} 次失败）', s.errors) : '']),
        h('span', {}, [t('输入') + ' ', h('b', { text: (s.tokens_in || 0).toLocaleString() }), ' token']),
        h('span', {}, [t('输出') + ' ', h('b', { text: (s.tokens_out || 0).toLocaleString() }), ' token']),
        h('span', {}, [t('用时') + ' ', h('b', { text: fmtDur(s.seconds || 0) })]),
        names ? h('span', {}, [t('接口报告的模型名') + ' ', h('b', { text: names })]) : null
      ]),
      r.ref_summary ? h('div', { class: 'stats', style: 'margin-top:8px' }, [h('b', { text: t('对照接口') }),
        h('span', {}, [t('调用') + ' ', h('b', { text: String(r.ref_summary.calls) })]),
        h('span', {}, [t('输入') + ' ', h('b', { text: (r.ref_summary.tokens_in || 0).toLocaleString() }), ' token']),
        h('span', {}, [t('输出') + ' ', h('b', { text: (r.ref_summary.tokens_out || 0).toLocaleString() }), ' token'])]) : null,
      errs.length ? h('details', { class: 'adv' }, [h('summary', { text: t('出错的调用（{0}）', errs.length) }), h('div', { class: 'log', text: errs.join('\n') })]) : null,
      h('p', { class: 'fine', style: 'margin:14px 0 0', text: t(r.reference
        ? '方法：两边用同一套现场生成的题同时测，逐项比较分词、回答分布、推理方式、难题、拒绝行为、长上下文与计费。单次测试有随机波动，结论存疑时用更高深度复测。'
        : '方法：逐项比较分词、回答分布、推理方式、现场生成的难题、拒绝行为（只记标签，不存回答）、长上下文与计费，与该模型在官方渠道的实测结果对照，并按最能区分模型的特征做身份识别。单次测试有随机波动，结论存疑时用更高深度复测。') })
    ]));
  };
  function fmtDur(sec) {
    sec = Math.round(sec);
    if (sec < 60) return t('{0} 秒', sec);
    return t('{0} 分 {1} 秒', Math.floor(sec / 60), sec % 60);
  }
})();
