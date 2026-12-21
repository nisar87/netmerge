/* ---------- outages: when each line was down, and for how long ---------- */
let OUT = null, outFilterLine = '';
// "1 h 16 min", "4 min", "20 s"
function fmtDown(sec){
  sec = Math.max(0, Math.round(sec));
  if (sec < 60) return sec + ' s';
  const m = Math.round(sec / 60);
  if (m < 60) return m + ' min';
  const h = Math.floor(m / 60), r = m % 60;
  if (h < 48) return r ? `${h} h ${r} min` : `${h} h`;
  const d = Math.floor(h / 24), rh = h % 24;
  return rh ? `${d} d ${rh} h` : `${d} d`;
}
function fmtWhen(t){
  const d = new Date(t*1000), today = new Date().toDateString(), yest = new Date(Date.now()-864e5).toDateString();
  const time = d.toLocaleTimeString([], {hour:'2-digit', minute:'2-digit'});
  return d.toDateString() === today ? `Today ${time}` : d.toDateString() === yest ? `Yesterday ${time}` : `${d.toLocaleDateString(undefined, {day:'numeric', month:'short'})}, ${time}`;
}
function fmtUp(p){ return p >= 99.95 ? '100%' : p.toFixed(p >= 99 ? 2 : 1) + '%'; }
NM.fmtDown = fmtDown; NM.fmtWhen = fmtWhen; NM.fmtUp = fmtUp;
NM.showOutages = line => { outFilterLine = line || ''; go('activity/outages'); };

async function loadOutages(){
  try { OUT = await api('outages'); } catch(e){ if(page==='outages') NM.report('outages', e, loadOutages); return; }
  NM.report('outages'); paintOutages();
}
function paintOutages(){
  const box = $('#outBox'); if (!box || !OUT) return;
  const now = OUT.now || Math.floor(Date.now()/1000), sum = OUT.summary || [];
  // the filter lists every line with a record, the whole internet last
  const sel = $('#outLine'), want = outFilterLine;
  const opts = '<option value="">Every line</option>' + sum.map(s => `<option value="${esc(s.line)}">${s.line === '*' ? 'Whole internet' : esc(s.label)}</option>`).join('');
  if (sel.dataset.opts !== opts) { sel.innerHTML = opts; sel.dataset.opts = opts; }
  sel.value = sum.some(s => s.line === want) ? want : '';
  const cards = sum.filter(s => !want || s.line === want).map(s => {
    const all = s.line === '*', open = (OUT.outages||[]).find(o => o.line === s.line && !o.end);
    return `<div class="out-card${all ? ' all' : ''}${open ? ' down' : ''}" data-line="${esc(s.line)}">
      <div class="out-card-h"><b>${all ? 'Whole internet' : esc(s.label)}</b><span class="out-up num" title="Share of the last 7 days the line was up">${fmtUp(s.up7)} up</span></div>
      <div class="out-card-sub">${open ? `<span class="out-now">Down now, for ${fmtDown(now - open.start)}</span>` : s.count ? `${s.count} outage${s.count>1?'s':''} in 30 days` : 'No outages in 30 days'}</div>
      <dl class="out-dl"><div><dt>24 hours</dt><dd class="num">${s.d1 ? fmtDown(s.d1) : '—'}</dd></div><div><dt>7 days</dt><dd class="num">${s.d7 ? fmtDown(s.d7) : '—'}</dd></div><div><dt>30 days</dt><dd class="num">${s.d30 ? fmtDown(s.d30) : '—'}</dd></div></dl>
    </div>`; }).join('');
  setHTML($('#outSum'), cards || '<div class="card hint2">No line has been down in the last 30 days.</div>');
  const rows = (OUT.outages||[]).filter(o => !want || o.line === want);
  if (!rows.length) { setHTML(box, `<div class="hint2" style="padding:18px">${want ? 'This line has not been down in the last 30 days.' : 'No outages in the last 30 days. When a line loses its internet or is unplugged, it shows up here with how long it lasted.'}</div>`); return; }
  const what = o => {
    if (o.line === '*') return 'No line worked: you were offline';
    const k = o.kinds || [];
    return k.includes('internet') && k.includes('unplugged') ? 'No internet, and the adapter dropped' : k.includes('unplugged') ? 'Unplugged, or the adapter dropped' : 'No internet (still connected to the PC)';
  };
  setHTML(box, `<table class="tbl out-tbl"><thead><tr><th>Line</th><th>Down from</th><th>Back at</th><th class="r">How long</th><th>What happened</th></tr></thead><tbody>${rows.map(o => {
    const end = o.end || now, open = !o.end;
    return `<tr class="${open ? 'out-open' : ''}${o.line === '*' ? ' out-all' : ''}"><td><b>${o.line === '*' ? 'Whole internet' : esc(o.label)}</b></td><td>${fmtWhen(o.start)}</td>
      <td>${open ? '<span class="out-now">Still down</span>' : o.endUnknown ? `<span title="NetMerge was closed while the line was down, so when it came back is not known">${fmtWhen(o.end)} or later</span>` : fmtWhen(o.end)}</td>
      <td class="r num">${o.endUnknown ? 'at least ' : ''}${fmtDown(end - o.start)}</td><td>${what(o)}</td></tr>`; }).join('')}</tbody></table>`);
}
$('#outLine').onchange = e => { outFilterLine = e.target.value; paintOutages(); };
$('#outRefresh').onclick = loadOutages;
NM.schedule('outages', () => loadOutages(), 10000, () => page === 'outages' && !document.hidden);
