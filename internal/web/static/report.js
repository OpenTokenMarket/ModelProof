// Renders a ModelProof report. Every string from the report goes in as text,
// never as HTML (model names come from the tested endpoint).
(function () {
  var SVGNS = 'http://www.w3.org/2000/svg';
  function h(tag, attrs, kids) {
    var el = document.createElement(tag);
    if (attrs) for (var k in attrs) {
      if (k === 'class') el.className = attrs[k];
      else if (k === 'text') el.textContent = attrs[k];
      else el.setAttribute(k, attrs[k]);
    }
    (kids || []).forEach(function (c) { if (c != null) el.appendChild(typeof c === 'string' ? document.createTextNode(c) : c); });
    return el;
  }
  function svg(tag, attrs, kids) {
    var el = document.createElementNS(SVGNS, tag);
    for (var k in attrs) el.setAttribute(k, attrs[k]);
    (kids || []).forEach(function (c) { el.appendChild(c); });
    return el;
  }
  function color(score) {
    if (score < 0) return 'var(--ink3)';
    if (score >= 80) return 'var(--good)';
    if (score >= 60) return 'var(--warn)';
    return 'var(--bad)';
  }
  function pill(score) {
    if (score < 0) return h('span', { class: 'pill p-na', text: '—' });
    var c = score >= 80 ? 'p-good' : score >= 60 ? 'p-warn' : 'p-bad';
    return h('span', { class: 'pill ' + c, text: String(score) });
  }
  var ICONS = {
    bad: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm4.3 12.9-1.4 1.4L12 13.4l-2.9 2.9-1.4-1.4 2.9-2.9-2.9-2.9 1.4-1.4 2.9 2.9 2.9-2.9 1.4 1.4-2.9 2.9z',
    warn: 'M1 21h22L12 2 1 21zm12-3h-2v-2h2v2zm0-4h-2v-4h2v4z',
    good: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm-2 15-5-5 1.4-1.4 3.6 3.6 7.6-7.6L19 8l-9 9z',
    info: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm1 15h-2v-6h2v6zm0-8h-2V7h2v2z'
  };
  var ICONCOLOR = { bad: 'var(--bad)', warn: 'var(--warn)', good: 'var(--good)', info: 'var(--info)' };
  function icon(level) {
    return svg('svg', { width: 16, height: 16, viewBox: '0 0 24 24' }, [svg('path', { d: ICONS[level] || ICONS.info, fill: ICONCOLOR[level] || ICONCOLOR.info })]);
  }
  function ring(score) {
    var r = 52, c = 2 * Math.PI * r, v = score < 0 ? 0 : score;
    var bg = svg('circle', { cx: 60, cy: 60, r: r, fill: 'none', stroke: 'var(--line)', 'stroke-width': 10 });
    var fg = svg('circle', { cx: 60, cy: 60, r: r, fill: 'none', stroke: color(score), 'stroke-width': 10, 'stroke-linecap': 'round',
      'stroke-dasharray': c, 'stroke-dashoffset': c });
    fg.style.transition = 'stroke-dashoffset 1s cubic-bezier(.2,.8,.2,1)';
    requestAnimationFrame(function () { requestAnimationFrame(function () { fg.setAttribute('stroke-dashoffset', c * (1 - v / 100)); }); });
    return h('div', { class: 'ring' }, [
      svg('svg', { viewBox: '0 0 120 120' }, [bg, fg]),
      h('div', { class: 'v' }, [h('div', {}, [h('b', { text: score < 0 ? '—' : String(score) }), h('span', { text: score < 0 ? '无基线' : '一致度' })])])
    ]);
  }
  var TIER = { quick: '快速', standard: '标准', deep: '深度' };
  var DIMNAME = { fingerprint: '指纹', intelligence: '智力', safety: '安全与道德', integrity: '诚信', speed: '速度' };

  window.renderReport = function (el, r, opts) {
    opts = opts || {};
    el.textContent = '';
    if (opts.export) {
      el.appendChild(h('header', { class: 'top' }, [
        svg('svg', { class: 'mark', viewBox: '0 0 32 32' }, [svg('path', { d: 'M16 2 4 7v8c0 7.5 5.1 13.4 12 15 6.9-1.6 12-7.5 12-15V7L16 2z', fill: 'var(--accent)' }), svg('path', { d: 'm10 16 4 4 8-8', fill: 'none', stroke: '#fff', 'stroke-width': 3, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })]),
        h('div', {}, [h('h1', { text: 'ModelProof 检测报告' }), h('p', { text: 'AI 接口掺水 / 换模型检测' })])
      ]));
    }
    var s = r.summary || {};
    var when = new Date(r.created);
    // hero
    var meta = [h('div', { class: 'meta', text: '所称模型：' + r.claimed_name + (r.run && r.run.endpoint ? '　·　接口模型：' + r.run.endpoint.model : '') })];
    if (r.run && r.run.endpoint) meta.push(h('div', { class: 'meta', text: '地址：' + r.run.endpoint.base_url + '（' + r.run.endpoint.protocol + '）' }));
    meta.push(h('div', { class: 'meta', text: r.baseline ? ('官方基线：' + r.baseline.source + '，' + r.baseline.measured + ' 测得，' + r.baseline.runs + ' 轮') : '官方基线：暂无' }));
    el.appendChild(h('section', { class: 'card fade-in' }, [h('div', { class: 'hero' }, [
      ring(r.overall),
      h('div', {}, [h('p', { class: 'verdict v-' + r.verdict }, [icon(r.verdict === 'match' ? 'good' : r.verdict === 'suspect' ? 'warn' : r.verdict === 'no_baseline' ? 'info' : 'bad'), r.verdict_text])].concat(meta))
    ])]));
    // dims
    var dims = h('div', { class: 'dims' });
    (r.dims || []).forEach(function (d) {
      var bar = h('i');
      bar.style.width = (d.score < 0 ? 0 : d.score) + '%';
      bar.style.background = color(d.score);
      dims.appendChild(h('div', { class: 'dim' }, [
        h('div', { class: 'k', text: d.label }),
        h('div', { class: 's' }, [d.score < 0 ? h('small', { text: '未比较' }) : String(d.score)]),
        h('div', { class: 'b' }, [bar]),
        d.value ? h('div', { class: 'x', text: d.value }) : null
      ]));
    });
    el.appendChild(h('section', { class: 'card fade-in' }, [h('h2', { text: '各维度' }), dims]));
    // findings
    if (r.findings && r.findings.length) {
      var ul = h('ul', { class: 'findings' });
      r.findings.forEach(function (f) { ul.appendChild(h('li', { class: 'f-' + f.level }, [icon(f.level), h('span', { text: f.text })])); });
      el.appendChild(h('section', { class: 'card fade-in' }, [h('h2', { text: '发现' }), ul]));
    }
    // similar
    if (r.similar && r.similar.length) {
      var sim = h('div', { class: 'sim' });
      r.similar.forEach(function (m) {
        var bar = h('i'); bar.style.width = Math.max(0, m.score) + '%';
        sim.appendChild(h('div', { class: 'r' + (m.model === r.claimed ? ' me' : '') }, [h('span', { text: m.name }), h('div', { class: 'b' }, [bar]), h('span', { text: String(m.score) })]));
      });
      el.appendChild(h('section', { class: 'card fade-in' }, [h('h2', { text: '与各官方模型的相似度' }), sim]));
    }
    // metrics
    var tb = h('tbody');
    var last = '';
    (r.rows || []).forEach(function (row) {
      if (row.dim !== last) { last = row.dim; tb.appendChild(h('tr', { class: 'grp' }, [h('td', { colspan: 5, text: DIMNAME[row.dim] || row.dim })])); }
      tb.appendChild(h('tr', {}, [h('td', { text: row.label }), h('td', { text: row.value }), h('td', { text: row.base || '—' }), h('td', {}, [pill(row.score)]), h('td', { class: 'fine', text: row.note || '' })]));
    });
    el.appendChild(h('section', { class: 'card fade-in' }, [h('h2', { text: '全部指标' }),
      h('div', { style: 'overflow-x:auto' }, [h('table', { class: 'm' }, [h('thead', {}, [h('tr', {}, [h('th', { text: '指标' }), h('th', { text: '本次' }), h('th', { text: '官方' }), h('th', { text: '一致' }), h('th', { text: '' })])]), tb])])]));
    // run
    var models = r.run && r.run.reported_models ? Object.keys(r.run.reported_models).join('、') : '';
    el.appendChild(h('section', { class: 'card fade-in' }, [h('h2', { text: '本次测试' }), h('div', { class: 'stats' }, [
      h('span', {}, ['档位 ', h('b', { text: TIER[s.tier] || s.tier })]),
      h('span', {}, ['调用 ', h('b', { text: String(s.calls) }), s.errors ? '（失败 ' + s.errors + '）' : '']),
      h('span', {}, ['输入 ', h('b', { text: (s.tokens_in || 0).toLocaleString() }), ' token']),
      h('span', {}, ['输出 ', h('b', { text: (s.tokens_out || 0).toLocaleString() }), ' token']),
      h('span', {}, ['用时 ', h('b', { text: Math.round(s.seconds) + ' 秒' })]),
      h('span', {}, ['时间 ', h('b', { text: when.toLocaleString() })]),
      models ? h('span', {}, ['接口报告的模型名 ', h('b', { text: models })]) : null
    ]), (r.run && r.run.errors && r.run.errors.length) ? h('details', { class: 'adv', style: 'margin-top:10px' }, [h('summary', { text: '出错的调用（' + r.run.errors.length + '）' }), h('div', { class: 'log', text: r.run.errors.join('\n') })]) : null,
    h('p', { class: 'fine', text: '方法：分词指纹（同一文本在不同模型的分词器下 token 数不同，读取接口返回的用量）、随机生成并自动判分的智力题、灰色请求的拒绝行为（只记录拒绝或照做，不保存回答）、重复计数一致性、长上下文找回、流式与计费核对、速度。一致度 = 与所称模型官方渠道（OpenTokenMarket 自营商品）测得的分布相比，越接近 100 越像官方。单次测试有随机波动，结论存疑时建议用更高档位复测。' })]));
  };
})();
