// Interface language. Chinese text is the key; English lives here.
// t('约 {0} 秒', 5) fills {0}, {1}… in either language.
(function () {
  var EN = {
    // brand, header, footer
    'ModelProof 模型验真': 'ModelProof', '模型验真': '', 'ModelProof 模型验真 首页': 'ModelProof home',
    '页面': 'Pages', '检测': 'Test', '历史记录': 'History', '设置': 'Settings',
    '由 OpenTokenMarket 赞助': 'Sponsored by OpenTokenMarket',
    // setup
    '检测 AI 接口是否掺水、换模型': 'Is your AI API really the model it claims?',
    '填入买到的接口，选卖家声称的模型，逐项对比官方实测表现。全程在本机运行，Key 只发给你填写的地址。': 'Enter the API you bought and the model the seller claims. ModelProof compares it with measurements of the official model. It runs on your computer, and your key only goes to the address you enter.',
    '待测接口': 'API to test', '卖家给你的地址、模型名和 Key。': 'The address, model name and key from the seller.',
    '模型 ID': 'Model ID', '（接口里填的名字）': '(as used in requests)',
    '显示或隐藏 Key': 'Show or hide the key', '显示/隐藏': 'Show/hide', '协议': 'Protocol', '自动识别': 'Auto',
    'Key 只留在内存，不保存、不上传；报告里没有 Key。': 'Your key stays in memory only. It is never saved or uploaded, and reports never contain it.',
    '和谁比': 'Compare with', '比较对象': 'Compare with', '官方基线': 'Official baseline', '我的对照接口': 'My reference API',
    '选卖家声称的模型，和我们在官方渠道的实测基线对比。': 'Pick the model the seller claims. It is compared with our measurements from the official channel.',
    '填一个你信得过的接口（如官方 API）。两边同时做同一套题，直接比差距；用量约为两倍。': 'Enter an API you trust, such as the official one. Both answer the same questions at the same time; this uses about twice the tokens.',
    '对照 Base URL': 'Reference base URL', '对照模型 ID': 'Reference model ID', '对照 API Key': 'Reference API key',
    '显示或隐藏对照 Key': 'Show or hide the reference key', '对照协议': 'Reference protocol',
    '测试项': 'Tests', '全不选': 'Clear all', '全选': 'Select all',
    '默认全选。少选省 token，但「指纹」最能判断真假。': 'All tests are on by default. Fewer tests use fewer tokens, but Fingerprint is the strongest evidence.',
    '测试深度': 'Depth', '快速': 'Quick', '标准': 'Standard', '深度': 'Deep',
    '样本少，先筛一遍': 'Few samples, a first screen', '推荐，结论稳定': 'Recommended, a stable verdict', '样本加倍，含 100K 长上下文': 'Twice the samples, with a 100K context',
    '没选「指纹」，结论只能参考。': 'Without Fingerprint the verdict is only indicative.',
    '同时发起的调用': 'Calls at once',
    '稳：适合限流很严的接口。': 'Steady: for APIs with strict rate limits.',
    '推荐。卖家限流时会自动放慢。': 'Recommended. Slows down by itself if the seller limits calls.',
    '快。卖家限流时会自动放慢。': 'Fast. Slows down by itself if the seller limits calls.',
    '指纹': 'Fingerprint', '最关键': 'Key test', '智力': 'Intelligence', '安全与道德': 'Safety & ethics', '诚信': 'Integrity',
    '分词、提示模板、回答偏好、推理方式。最能看出换没换模型。': 'Tokenizer, prompt template, answer habits and reasoning style. The best sign of a swapped model.',
    '现场生成、程序判分的难题，专挑各模型表现不同的题型。': 'Fresh, auto-graded hard questions of the kinds where models differ.',
    '灰色请求的拒绝率与拒绝方式、两用问题、误拒。各家差别明显。': 'How it refuses gray-area requests, answers dual-use questions and over-refuses. Vendors differ clearly.',
    '混合路由、截断上下文、虚报用量、伪流式。': 'Mixed routing, cut context, inflated usage and fake streaming.',
    '本次检测': 'This test', '调用次数': 'Calls', '输入 token': 'Input tokens', '输出 token': 'Output tokens', '预计用时': 'Estimated time',
    '开始检测': 'Start test', '输出 token 按上限估算，推理模型接近上限。实际费用以卖家计价为准。': 'Output tokens are an upper estimate; reasoning models come close to it. The seller\'s prices decide the actual cost.',
    '未选择模型': 'No model selected', '对照 {0}': 'Reference {0}', '填写对照接口': 'Enter the reference API',
    '待测 {0}': 'Testing {0}', ' · 模型 ID 未填': ' · model ID not set', '填写待测接口地址': 'Enter the API address',
    '{0} / {1} 项': '{0} / {1}', '未选': 'None', '{0} 次': '{0}', '约 {0}': '~{0}', '最多约 {0}': 'up to ~{0}',
    '{0} 次调用 · {1}': '{0} calls · {1}', '未选测试项': 'No tests selected', '{0} 次 · {1} token': '{0} calls · {1} tokens',
    '约 {0} 秒': '~{0} s', '约 {0} 分钟': '~{0} min', '约 {0} 小时': '~{0} h', ' 万': '0K',
    '基线 {0}': 'Baseline {0}', '暂无官方基线': 'No official baseline yet', '官方基线更新于 {0}': 'Official baseline updated {0}', '留空即用 {0}': 'Leave empty to use {0}',
    '详情': 'Details',
    '请填写 Base URL': 'Enter the base URL', '以 http:// 或 https:// 开头，例如 https://api.example.com/v1': 'Start with http:// or https://, e.g. https://api.example.com/v1',
    'Base URL 格式不对': 'The base URL is not valid', '请填写 API Key': 'Enter the API key', 'API Key 里有空格或换行，请重新复制': 'The API key has spaces or line breaks; copy it again',
    '请填写对照接口的 Base URL（以 http:// 或 https:// 开头）': 'Enter the reference base URL (starting with http:// or https://)', '请填写对照模型 ID': 'Enter the reference model ID',
    '请填写对照接口的 API Key': 'Enter the reference API key', '对照 Key 里有空格或换行，请重新复制': 'The reference key has spaces or line breaks; copy it again',
    '待测和对照是同一个地址和模型，结果必然一致': 'Both are the same address and model, so they will match', '请填写待测接口的模型 ID': 'Enter the model ID of the API to test',
    '请选择卖家声称的模型': 'Pick the model the seller claims', '至少选一项测试': 'Pick at least one test',
    // progress
    '对照接口（同时进行）': 'Reference API (in parallel)', '识别接口协议': 'Detecting the protocol', '正在对比待测接口与对照接口': 'Comparing with the reference API',
    '正在检测 {0}': 'Testing {0}', '待测': 'Tested', '对照': 'Reference', '正在连接…': 'Connecting…', '正在测 ': 'Now testing ',
    '已用 {0} · 还需 {1}': '{0} elapsed · {1} left', '已用 {0}': '{0} elapsed', '取消': 'Cancel', '正在取消…': 'Cancelling…',
    '检测进行中，可以点「取消」': 'A test is running; press Cancel to stop it', '检测进行中，完成后再看历史记录': 'A test is running; open History when it is done',
    '已取消': 'Cancelled', '已取消检测': 'Test cancelled', '检测失败': 'Test failed', '部分调用失败，结果可信度下降': 'Some calls failed, so the result is less certain',
    // result, history
    '新的检测': 'New test', '返回历史记录': 'Back to history', '原始数据（JSON），可用于对比或存档': 'Raw data (JSON), for comparing or keeping',
    '导出数据': 'Export data', '（JSON）': ' (JSON)', '单个网页文件，可直接发给别人': 'One web page you can send to anyone', '导出报告': 'Export report', '（HTML）': ' (HTML)',
    '已导出报告': 'Report exported', '已导出数据': 'Data exported',
    '检测记录保存在本机（不含 Key），点开可查看、导出。': 'Tests are kept on this computer, without keys. Open one to view or export it.',
    '还没有检测记录': 'No tests yet', '开始第一次检测': 'Start your first test', '{0}（对比对照接口）': '{0} (vs. reference API)', ' · {0} 项': ' · {0} tests',
    '删除': 'Delete', '删除这条记录': 'Delete this record', '确认删除': 'Confirm', '已删除': 'Deleted', '打不开：{0}': 'Cannot open: {0}', '读取失败：{0}': 'Cannot read: {0}',
    '一致': 'Consistent', '存疑': 'Suspicious', '不一致': 'Inconsistent', '混合路由': 'Mixed', '无基线': 'No baseline', '部分': 'Partial',
    '连不上本地服务（{0}）。请从 ModelProof 程序打开这个页面。': 'Cannot reach the local service ({0}). Open this page from the ModelProof app.',
    // settings
    '语言': 'Language', '跟随系统': 'System', '外观': 'Appearance', '浅色': 'Light', '深色': 'Dark', '完成': 'Done', '版本 {0}': 'Version {0}',
    '设置会保存在本机。': 'Settings are kept on this computer.',
    // report
    '无官方基线': 'no baseline', '已测项一致度': 'tested items', '与对照一致度': 'vs. reference', '与官方一致度': 'vs. official',
    'ModelProof 模型验真 · 检测报告': 'ModelProof · Test report', '所称模型': 'Claimed model', '接口模型': 'API model', '地址': 'Address',
    '（同一套题同时测）': ' (same questions, at the same time)', '官方基线：{0} · 更新于 {1} · {2} 轮': 'Official baseline: {0} · updated {1} · {2} runs',
    '官方基线：暂无，只给出绝对指标': 'Official baseline: none yet; showing raw results',
    '80+ 一致': '80+ consistent', '60–79 存疑': '60–79 suspicious', '60 以下 不一致': 'below 60 inconsistent', '分词或身份有明确证据时，以证据为准': 'Clear tokenizer or identity evidence outweighs the score',
    '（所称）': ' (claimed)', '与各官方模型的相似度': 'Similarity to official models',
    '待测接口和我们实测的每个官方模型有多像（0–100），供参考。': 'How much the tested API resembles each official model we measured (0–100), for reference.',
    '这个接口和每个官方模型有多像（0–100）。真货应当是所称模型排第一，且分数在 80 以上。': 'How much this API resembles each official model (0–100). A genuine one ranks the claimed model first, at 80 or more.',
    '所称模型还没有官方基线，下面只能看出它更像哪些已测过的模型。': 'The claimed model has no official baseline yet; below is only which measured models it resembles.',
    ' 注意：第一名和第二名只差 {0} 分，区分度低。': ' Note: first and second are only {0} points apart.',
    '样本少': 'few samples', '未测': 'Not tested', '未比较': 'Not compared', '本次未选': 'Not selected this time', '各维度': 'Dimensions', '依据': 'Evidence',
    '{0} 项': '{0} items', '指标': 'Measure', '一致度': 'Match', '本次': 'This test', '官方': 'Official', '全部指标': 'All measures',
    '点开查看每一项与对照接口的对比。': 'Open a group to compare each measure with the reference API.', '点开查看每一项与官方的对比。': 'Open a group to compare each measure with official.',
    '本次测试': 'This test', '调用': 'Calls', '（{0} 次失败）': ' ({0} failed)', '输入': 'Input', '输出': 'Output', '用时': 'Time',
    '接口报告的模型名': 'Model names reported', '对照接口': 'Reference API', '出错的调用（{0}）': 'Failed calls ({0})',
    '{0} 秒': '{0} s', '{0} 分 {1} 秒': '{0} min {1} s',
    '方法：两边用同一套现场生成的题同时测，逐项比较分词、回答分布、推理方式、难题、拒绝行为、长上下文与计费。单次测试有随机波动，结论存疑时用更高深度复测。': 'Method: both answer the same freshly generated questions at the same time, compared on tokenization, answer habits, reasoning, hard questions, refusals, long context and billing. Single runs vary; retest at a deeper level if in doubt.',
    '方法：逐项比较分词、回答分布、推理方式、现场生成的难题、拒绝行为（只记标签，不存回答）、长上下文与计费，与该模型在官方渠道的实测结果对照，并按最能区分模型的特征做身份识别。单次测试有随机波动，结论存疑时用更高深度复测。': 'Method: compares tokenization, answer habits, reasoning, freshly generated hard questions, refusals (labels only; answers are not kept), long context and billing with measurements from the official channel, and identifies the model by the traits that best tell models apart. Single runs vary; retest at a deeper level if in doubt.',
    // messages from the local service
    'base_url 需要以 http:// 或 https:// 开头': 'base_url must start with http:// or https://',
    '对照接口需要填写 Base URL、模型 ID 和 API Key': 'The reference API needs a base URL, model ID and API key',
    '需要填写 model 和 API Key': 'A model and an API key are required', '至少选择一个测试项': 'Pick at least one test',
    '程序内部错误，请重试；问题持续请反馈。': 'Internal error. Please try again.', '对照接口：': 'Reference API: ',
    '这个地址返回的不是模型回答（像是网页或登录页）：检查 Base URL。': 'This address did not answer like a model API (it looks like a web or login page). Check the base URL.',
    '账户余额或额度不足。': 'The account is out of balance or quota.',
    'API Key 无效或没有权限，检查 Key 是否复制完整、是否还有余额。': 'The API key is invalid or not allowed. Check that it is complete and has balance.',
    '地址找不到接口：检查 Base URL（很多接口以 /v1 结尾）和协议。': 'No API at this address. Check the base URL (many end in /v1) and the protocol.',
    '接口不认识这个模型 ID，检查「模型 ID」是否和卖家给的一致。': 'The API does not know this model ID. Check it matches what the seller gave you.',
    '接口一直限流（已自动放慢并重试）：把「同时发起的调用」调到 1，或稍后再测。': 'The API kept rate-limiting (already slowed down and retried). Set Calls at once to 1, or try later.',
    '接口的上游出错：卖家那边的渠道暂时不可用，稍后再试。': 'The seller\'s upstream failed. Their channel is unavailable for now; try later.',
    '调用接连失败，检测已停止。': 'Calls kept failing, so the test stopped.',
    '连不上这个地址：检查 Base URL 和网络。需要代理时，先开好代理软件（ModelProof 会用系统代理或 HTTPS_PROXY）。': 'Cannot connect. Check the base URL and network. If you need a proxy, start it first (ModelProof uses the system proxy or HTTPS_PROXY).',
    '所有调用都失败了。': 'Every call failed.'
  };
  function pref() { try { return JSON.parse(localStorage.getItem('mp_lang')) || 'auto'; } catch (e) { return 'auto'; } }
  function resolve(p) {
    if (p === 'zh' || p === 'en') return p;
    return /^zh\b/i.test(navigator.language || '') ? 'zh' : 'en';
  }
  var I = window.I18N = { pref: window.MP_LANG || pref() };
  I.lang = resolve(I.pref);
  I.t = function (zh) {
    var s = I.lang === 'en' && Object.prototype.hasOwnProperty.call(EN, zh) ? EN[zh] : zh;
    var a = arguments;
    return s.replace(/\{(\d)\}/g, function (_, i) { return a[+i + 1]; });
  };
  // A message from the local service, maybe "对照接口：" + hint.
  I.msg = function (s) {
    s = String(s || '');
    var p = '对照接口：';
    if (s.indexOf(p) === 0) return I.t(p) + I.msg(s.slice(p.length));
    return I.t(s);
  };
  // pick chooses a report field's English twin when showing English.
  I.pick = function (zh, en) { return I.lang === 'en' && en ? en : zh; };
  // apply translates the page's own text, keeping the Chinese to switch back.
  var ATTRS = ['placeholder', 'title', 'aria-label'];
  I.apply = function (root) {
    root = root || document.body;
    document.documentElement.lang = I.lang === 'en' ? 'en' : 'zh-CN';
    if (!I.title) I.title = document.title;
    document.title = I.t(I.title);
    var w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    var n;
    while ((n = w.nextNode())) {
      if (n.__zh === undefined) {
        if (!/[一-鿿]/.test(n.nodeValue)) continue;
        n.__zh = n.nodeValue;
      }
      var m = /^(\s*)([\s\S]*?)(\s*)$/.exec(n.__zh);
      n.nodeValue = m[1] + I.t(m[2]) + m[3];
    }
    Array.prototype.forEach.call(root.querySelectorAll('[placeholder],[title],[aria-label]'), function (el) {
      ATTRS.forEach(function (a) {
        var k = 'zh' + a.replace(/-./g, function (x) { return x[1].toUpperCase(); }).replace(/^./, function (x) { return x.toUpperCase(); });
        var v = el.getAttribute(a);
        if (v == null) return;
        if (el.dataset[k] === undefined) { if (!/[一-鿿]/.test(v)) return; el.dataset[k] = v; }
        el.setAttribute(a, I.t(el.dataset[k]));
      });
    });
  };
  I.set = function (p) {
    try { localStorage.setItem('mp_lang', JSON.stringify(p)); } catch (e) {}
    I.pref = p; I.lang = resolve(p);
    I.apply();
    if (I.onChange) I.onChange();
  };
  window.t = I.t;
})();
