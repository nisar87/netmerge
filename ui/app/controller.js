const $ = s => document.querySelector(s), $$ = s => [...document.querySelectorAll(s)];
const ICONS = {ethernet:NM.icon('cable'),wifi:NM.icon('wifi'),mobile:NM.icon('smartphone')};
const PAGES = {
  overview:['Overview','How your connections are doing right now'],
  connections:['Connections','Choose how your connections work together'],
  dns:['DNS','Which servers look up website names'],
  history:['History','What happened and when'],
  presets:['Presets','One click for gaming, work, travel and more'],
  apps:['Apps','Decide which connection each app uses'],
  test:['Speed test','Measure what your connections can really do'],
  usage:['Usage','Data used by each connection, day by day'],
  share:['Share','Let your phone use the merged internet'],
  rules:['Protection','Keep VPNs, servers and logins working'],
  block:['Blocking','Stop ads, trackers and unsafe sites for every app'],
  settings:['Settings','Startup, appearance and maintenance'],
  outages:['Outages','When each line was down, and for how long'],
  log:['Logs','What NetMerge has been doing']
};
let S = null, local = null, saveTimer = null, busyPower = false, page = 'overview', logWhich = 'app', pollFails = 0, hover = -1, chartGeo = null;

/* ---------- helpers ---------- */
const mbps = b => typeof b === 'number' && Number.isFinite(b) ? b*8/1e6 : NaN;
const fmt = v => typeof v !== 'number' || !Number.isFinite(v) ? '—' : v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2);
const fmtM = b => fmt(mbps(b));
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const bytes = b => b >= 1e9 ? (b/1e9).toFixed(2)+' GB' : b >= 1e6 ? (b/1e6).toFixed(1)+' MB' : (b/1e3).toFixed(0)+' KB';
const dur = s => { if (!s) return '—'; const h=Math.floor(s/3600), m=Math.floor(s%3600/60); return h ? `${h}h ${m}m` : m ? `${m}m ${s%60}s` : `${s}s`; };
const css = v => getComputedStyle(document.documentElement).getPropertyValue(v).trim();
const pal = () => [1,2,3,4,5].map(i => css('--l'+i));
// speed colour: grey when idle, amber when lightly used, through yellow, to green near the top of the scale
const speedColor = p => { p = Math.max(0, Math.min(1, p || 0)); return p < .02 ? 'var(--muted)' : `color-mix(in oklch, var(--gauge-low) ${Math.round((1-p)*100)}%, var(--gauge-high))`; };
const speedTier = p => p < .02 ? 'Idle' : p < .35 ? 'Light use' : p < .7 ? 'Busy' : 'Near top speed';
const linkColors=new Map();
const colorOf=name=>{if(!linkColors.has(name))linkColors.set(name,linkColors.size%5);return pal()[linkColors.get(name)];};
const labelOf = name => (local?.links||[]).find(l => l.name === name)?.label || name;
const setHTML = (el,html,{force=false}={}) => {
  if (!el || el.dataset.h === html) return;
  // Live refreshes must not replace an editor or close a disclosure the user opened.
  const focus = document.activeElement;
  if(!force&&el.contains(focus)&&/^(INPUT|TEXTAREA|SELECT)$/.test(focus.tagName))return;
  const key=el.contains(focus) ? focus.id || focus.dataset.focusKey : null;
  const open=[...el.querySelectorAll('details[open]')].map(x=>x.id).filter(Boolean);
  el.dataset.h=html; el.innerHTML=html;
  open.forEach(id=>el.querySelector('#'+CSS.escape(id))?.setAttribute('open',''));
  if(key)el.querySelector('#'+CSS.escape(key))?.focus({preventScroll:true});
};

let toastT;
function toast(msg, bad){ const t=$('#toast'); t.textContent=msg; t.className='toast show'+(bad?' bad':''); clearTimeout(toastT); toastT=setTimeout(()=>t.className='toast',2800); }

let settingsBase=null,settingsEditSnapshot=null,settingsIntent=[],settingsPending=0,settingsRevision=0,settingsUnsaved=false,stateEpoch=0;
function recordSettingsIntent(draft){
  const changes=NM.captureChanges(settingsEditSnapshot||settingsBase||S?.settings||draft,draft);
  if(changes.length)settingsIntent.push({revision:++settingsRevision,changes});
  settingsEditSnapshot=structuredClone(draft);settingsUnsaved=settingsIntent.length>0;
}
async function api(path, body){
  if(path!=='settings'||body===undefined){
    if(body===undefined)return NM.request(path);
    stateEpoch++;try{return await NM.request(path,{body});}finally{stateEpoch++;}
  }
  recordSettingsIntent(body);
  const edits=settingsIntent.slice(),revision=edits.at(-1)?.revision||0;
  settingsPending++;stateEpoch++;
  try {
    const next=await NM.saveSettingsChanges(edits.flatMap(edit=>edit.changes));
    settingsIntent=settingsIntent.filter(edit=>edit.revision>revision);
    settingsBase=structuredClone(next);
    local=NM.applyChanges(next,settingsIntent.flatMap(edit=>edit.changes));
    settingsEditSnapshot=structuredClone(local);settingsUnsaved=settingsIntent.length>0;
    const status=$('#saveStatus');status.hidden=true;
    return next;
  } catch(error) {
    settingsUnsaved=true;
    const status=$('#saveStatus');status.hidden=false;status.className='note bad';
    status.innerHTML='<span>Your changes could not be saved. They are still here.</span><button class="btn" id="retrySettings">Retry save</button>';
    $('#retrySettings').onclick=()=>saveSoon();
    throw error;
  } finally {settingsPending--;stateEpoch++;}
}
// delay: how long to wait for more changes before saving (typing, − and +); a single choice saves at once
function saveSoon(msg, delay = 350){
  recordSettingsIntent(local);
  clearTimeout(saveTimer);
  saveTimer=setTimeout(async()=>{
    saveTimer=null;
    try{await api('settings',local);toast(msg || 'Saved');}
    catch(error){toast(error.message,true);}
  },delay);
}

/* ---------- theme ---------- */
function applyTheme(preference){
  if(!['auto','light','dark'].includes(preference))preference='auto';
  document.documentElement.dataset.preference=preference;
  document.documentElement.dataset.theme=preference==='auto' ? (matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light') : preference;
  try{localStorage.setItem('nm-theme',preference);}catch{}
  $$('#theme button,.theme-preview').forEach(b=>{b.classList.toggle('sel',b.dataset.v===preference);b.setAttribute('aria-pressed',b.dataset.v===preference);});
  if(S)render();
}
$$('#theme button').forEach(b=>b.onclick=()=>applyTheme(b.dataset.v));
/* ---------- animations: Normal / Reduced / Off (Normal follows Windows' "Animation effects") ---------- */
function applyMotion(pref){
  if(!['normal','reduced','off'].includes(pref))pref='normal';
  const root=document.documentElement;
  root.dataset.motionPref=pref;
  root.dataset.motion=pref==='normal'&&matchMedia('(prefers-reduced-motion: reduce)').matches?'reduced':pref;
  try{localStorage.setItem('nm-motion',pref);}catch{}
  $$('#motion button').forEach(b=>{b.classList.toggle('sel',b.dataset.v===pref);b.setAttribute('aria-pressed',b.dataset.v===pref);});
  if(window.QF){if(root.dataset.motion==='off')QF.clear();else QF.kick();}
}
matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change',()=>applyMotion(document.documentElement.dataset.motionPref));
$('#quickTheme').onclick=()=>applyTheme(document.documentElement.dataset.theme==='dark'?'light':'dark');
matchMedia('(prefers-color-scheme: dark)').addEventListener('change',()=>{if(document.documentElement.dataset.preference==='auto')applyTheme('auto');});

/* ---------- power ---------- */
async function togglePower(){
  if (!S || busyPower) return;
  const want = !S.snap.running;
  $('#power').disabled=true;
  busyPower = true; $('#power').classList.add('busy'); $('#powerText').textContent = want ? 'Starting…' : 'Stopping…';
  try { await api('power', {on:want}); toast(want ? 'Merging is on' : 'Merging is off'); }
  catch(e){ toast(e.message, true); }
  busyPower = false; $('#power').disabled=false; $('#power').classList.remove('busy'); poll(true);
}
$('#power').onclick = togglePower;


/* ---------- render ---------- */
function activeLinks(){ return NM.contributingLinks(S.snap); }

function render(){
  observeSpeedTest();
  updateHeld(S.snap);
  const sn = S.snap, run = sn.running, act = activeLinks();
  const P = pal();

  // header + sidebar status
  $('#sidebarVersion').textContent=S.snap.app ? 'v'+S.snap.app : '';
  // no line reaches the internet: the dot and the words say so, whatever the switch says
  const offline = NM.isOffline(sn, run);
  $('#sideDot').classList.toggle('on', run && !offline); $('#sideDot').classList.toggle('bad', offline);
  const p = $('#power'); p.disabled=busyPower || pollFails>=3; p.classList.toggle('is-on', run); p.setAttribute('aria-checked', run);
  if (!busyPower) $('#powerText').textContent = run ? 'Merging on' : 'Merging off';
  $('#sfTitle').textContent = !run ? 'Merging is off' : offline ? 'No internet' : `${act.length} connection${act.length===1?'':'s'} contributing`;
  $('#sfText').textContent = !run ? 'Turn it on to combine your internet.' : offline ? 'None of your connections works right now.' : `${fmtM(sn.totalDown)} Mbps right now`;

  // alerts
  const al = [];

  if (S.conflict) al.push(`<div class="note bad"><span style="flex:1">${esc(S.conflict)}</span><button class="btn" id="fixConf">Close it for me</button></div>`);
  if (sn.error && !run && sn.error !== S.conflict) al.push(`<div class="note bad">${esc(sn.error)}</div>`);
  setHTML($('#alerts'), al.join(''));
  renderBlockBadge();
  if (page === 'block') renderBlock();

  { const n = S.legacyDownloads || 0; $('#pwOld').hidden = !n; $('#pwSave').hidden = !n; }
  if (page === 'overview') { renderOverview(sn,run,act,P); renderLinks(sn,act,P); loadHistory(); }
  if (page === 'connections') renderConnectionMode();
  renderWizard();
  if (page === 'usage' && typeof U !== 'undefined' && U && !$('#usSum').dataset.h) renderUsage(); // first paint without waiting for the next usage read
  if (page === 'apps') renderApps();
  if (page === 'test') renderTest();
  if (page === 'rules') renderRules();
  if (page === 'settings') renderSettings();
}

// every line that is switched on is present but none reaches the internet (or all wait for a sign-in page)
NM.isOffline = (sn, run) => { const ls = run ? (sn.links||[]).filter(l => l.enabled && l.present) : []; return ls.length > 0 && ls.every(l => l.healthy === false || l.portal); };
function statusLine(sn, run){
  if (!run) return ['', 'Merging is off', 'Turn it on to combine your connections.'];
  const ls = sn.links.filter(l => l.enabled && l.present);
  if (NM.isOffline(sn, run)) return ['bad', "You're offline", `${ls.length > 1 ? 'None of your connections reaches' : ls[0].label + ' does not reach'} the internet. Check your router or modem, or your provider may be down. NetMerge keeps checking and uses a connection again as soon as it works. Activity › Outages shows how long it has been.`];
  const portal = ls.filter(l => l.portal);
  const bad = ls.filter(l => l.healthy === false && !l.portal), out = ls.filter(l => l.quotaOut), gone = sn.links.filter(l => l.enabled && !l.present);
  const names = a => a.map(l => l.label).join(' and ');
  // most important first; the others are named underneath, so one problem never hides another
  const issues = [];
  if (bad.length) issues.push(['bad', `${names(bad)} ${bad.length>1?'have':'has'} no internet`, 'It is left out until it works again, so nothing slows down.']);
  if (portal.length) issues.push(['warn', `${names(portal)} ${portal.length>1?'need':'needs'} you to sign in`, `${portal.length>1?'They reach':'It reaches'} a sign-in page (hotel, café or office Wi-Fi) instead of the internet. Sign in from a browser on that network, for example on your phone, and ${portal.length>1?'they join':'it joins'} by itself.`]);
  if ((sn.sameIsp||[]).length > 1) issues.push(['warn', `${sn.sameIsp.join(' and ')} look like the same provider`, 'They show the same public address, so they leave through the same provider or router and merging cannot add speed. Two different providers are needed.']);
  if (out.length) issues.push(['warn', `${names(out)} used up its allowance`, 'It is left out of the merge until the allowance renews.']);
  if (gone.length) issues.push(['warn', `${names(gone)} ${gone.length>1?'are':'is'} disconnected`, `Using ${ls.length} connection${ls.length===1?'':'s'} for now. Plug it back in and it joins automatically.`]);
  if (issues.length) {
    const [tone, title, text] = issues[0], more = issues.slice(1).map(i => i[1]);
    return [tone, title, more.length ? `${text} Also: ${more.join('; ')}.` : text];
  }
  const active=NM.contributingLinks(sn);
  if (ls.some(l=>l.healthy==null)) return ['warn','Checking connection health','Waiting for a confirmed health reading.'];
  if (active.length < 2) return ['warn',active.length ? 'One connection is contributing' : 'No connections are contributing','Check the connection cards below for status and roles, and Usage for allowances.'];
  const n = (S.share && S.share.devices) || 0;
  return ['good', `${active.length} connections working together`, local.mode === 'stable' ? 'Each website stays on one line; lines are used by the shares you set.' : local.classicBalance ? 'Newly opened websites and downloads take turns over your lines, by the shares you set.' : 'Each newly opened website or download goes to the line with the most spare speed.'];
}
const MODE_ART = {
  // three small pictures: lines merging, each site kept on a line, one line only
  fast:`<svg viewBox="0 0 160 72" aria-hidden="true"><path d="M8 14C60 14 70 36 116 36M8 36H116M8 58C60 58 70 36 116 36" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l1)" class="ma-a"/><path d="M8 36H116" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l2)"/><path d="M8 58C60 58 70 36 116 36" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l3)"/><circle cx="134" cy="36" r="16" class="ma-hub"/><path d="M128 36h12m-5-5 5 5-5 5" class="ma-arrow"/></svg>`,
  stable:`<svg viewBox="0 0 160 72" aria-hidden="true"><path d="M8 14H120M8 36H120M8 58H120" fill="none" stroke-width="5" stroke-linecap="round" class="ma-a"/><path d="M8 14H120" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l1)"/><path d="M8 36H120" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l2)"/><path d="M8 58H120" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l3)"/><g class="ma-site"><rect x="126" y="6" width="26" height="16" rx="4"/><rect x="126" y="28" width="26" height="16" rx="4"/><rect x="126" y="50" width="26" height="16" rx="4"/></g></svg>`,
  link:`<svg viewBox="0 0 160 72" aria-hidden="true"><path d="M8 14H70M8 58H70" fill="none" stroke-width="5" stroke-linecap="round" stroke-dasharray="2 9" class="ma-off"/><path d="M8 36H118" fill="none" stroke-width="5" stroke-linecap="round" style="stroke:var(--l1)"/><circle cx="134" cy="36" r="16" class="ma-hub"/><path d="M128 36h12m-5-5 5 5-5 5" class="ma-arrow"/></svg>`
};
function renderConnectionMode(){
  const sn=S.snap;
  $('#connHint').textContent = sn.links.length ? 'NetMerge looks for new connections by itself every few seconds.' : 'No connections yet.';
  const ms = $('#mode');
  if (document.activeElement !== ms) {
    const opts = [['fast','Combine all · fastest'], ['stable','Combine all · steady sites']].concat(local.links.map(l => ['link:'+l.name, 'Only '+l.label + (S.snap.links.find(x=>x.name===l.name)?.present === false ? ' (not connected)' : '')]));
    setHTML(ms, opts.map(([v,t]) => `<option value="${esc(v)}"${v===local.mode?' selected':''}>${esc(t)}</option>`).join(''));
  }
  $('#modeDesc').textContent = local.mode.startsWith('link:')
    ? `Everything uses ${labelOf(local.mode.slice(5))} only. The other connections wait as a backup and take over if it stops working. Apps with their own rule keep that rule.`
    : local.mode === 'stable'
    ? 'Each website stays on one line, with lines used by the shares you set on each connection card. Fewer sign-in problems, slightly lower top speed.'
    : (local.classicBalance ? 'Uses all your lines at once, taking turns by the shares you set (Classic balancing). Best for downloads and speed tests.' : 'Uses all your lines at once, sharing the work by spare speed. Best for downloads and speed tests.');
  // the same choice as the list above, as pictures
  const m = local.mode, single = m.startsWith('link:');
  const opt = (v, title, text, art, extra='') => `<div class="mode-opt${(v==='link'?single:m===v)?' sel':''}">${v==='link' ? '' : `<button class="mode-hit" data-mode="${v}" data-focus-key="mode-${v}" aria-pressed="${m===v}"><span class="sr-only">${esc(title)}</span></button>`}<div class="mode-art">${art}</div><div class="mode-copy"><b>${esc(title)}${(v==='link'?single:m===v)?'<span class="mode-on">'+NM.icon('check')+'In use</span>':''}</b><span>${esc(text)}</span></div>${extra}</div>`;
  const lines = local.links.map(l => `<button class="btn sm${m==='link:'+l.name?' pri':''}" data-mode="link:${esc(l.name)}" data-focus-key="mode-link-${esc(l.name)}" aria-pressed="${m==='link:'+l.name}">${esc(l.label)}</button>`).join('');
  setHTML($('#modePick'), opt('fast','Combine all · fastest','Every line works at once. Best for downloads, updates and speed tests.',MODE_ART.fast)
    + opt('stable','Combine all · steady sites','Each website keeps one line, so sign-ins and banks stay happy.',MODE_ART.stable)
    + opt('link','One line only','The others wait as a backup. Pick the line:',MODE_ART.link, `<div class="mode-lines">${lines || '<span class="hint2">No connections yet.</span>'}</div>`));
  $$('#modePick [data-mode]').forEach(b => b.onclick = () => { if (local.mode === b.dataset.mode) return; ms.value = b.dataset.mode; ms.onchange({target: ms}); });
  // counts only: the connections themselves are on Overview
  const present = sn.links.filter(l => l.present), merged = NM.contributingLinks(sn);
  const waiting = present.filter(l => l.enabled && !merged.includes(l)), off = sn.links.filter(l => !l.enabled), gone = sn.links.filter(l => l.enabled && !l.present);
  const tile = (icon, n, label, tone) => `<div class="cx-tile ${tone}"><span class="cx-ic">${NM.icon(icon)}</span><b class="num">${n}</b><span>${label}</span></div>`;
  // reliability: how much of the last week each line was up, and its last outage; a click shows its outages
  const relLines = sn.links.filter(l => l.enabled && (l.present || (l.outage && (l.outage.downSince || l.outage.lastEnd))));
  const relRow = l => { const o = l.outage || {}, up = Number.isFinite(o.up7) ? o.up7 : 100;
    const txt = o.downSince ? `<span class="out-now">Down now, for ${NM.fmtDown(Date.now()/1000 - o.downSince)}</span>` : o.lastEnd ? `Last outage: ${NM.fmtWhen(o.lastStart)}, ${NM.fmtDown(o.lastEnd - o.lastStart)}` : 'No outages recorded';
    return `<button class="rel-row" data-rel="${esc(l.name)}" title="Show ${esc(l.label)}'s outages"><b>${esc(l.label)}</b><i class="rel-up${up < 99 ? ' low' : ''} num">${NM.fmtUp ? NM.fmtUp(up) : up.toFixed(1)+'%'} up</i><span>${txt}</span>${NM.icon('chevron-right')}</button>`; };
  const rel = relLines.length && NM.fmtDown ? `<div class="rel-list" aria-label="Reliability, last 7 days"><div class="hint2" style="padding:0 12px 4px">Reliability, last 7 days</div>${relLines.map(relRow).join('')}</div>` : '';
  setHTML($('#connFound'), `<div class="cx-tiles">${tile('network', present.length, 'found', 'info')}${tile('circle-check', merged.length, 'in the merge', 'good')}${tile('clock', waiting.length, 'waiting or standing by', 'mute')}${tile('unplug', gone.length + off.length, 'off or unplugged', gone.length ? 'warn' : 'mute')}</div>${rel}`);
  $$('#connFound [data-rel]').forEach(b => b.onclick = () => NM.showOutages(b.dataset.rel));
}

/* values that should never blink in and out: keep the last good reading and smooth the traffic share */
const held = {};
function holdFor(name){ return held[name] ||= {delay:0, publicIP:'', ema:0, share:null, activeAt:0, peak:0}; }
function updateHeld(sn){
  const now = Date.now();
  sn.links.forEach(l => {
    const h = holdFor(l.name);
    if (l.delay) h.delay = l.delay; else if (l.healthy === false || !l.present) h.delay = 0;
    // follow NetMerge: it forgets the address the moment a connection changes network, and so do we
    h.publicIP = l.publicIP || '';
    if (l.present && Number.isFinite(l.down)) h.peak = Math.max(h.peak, l.down, ...(l.history || []));
    h.ema = h.ema*0.8 + (l.present && Number.isFinite(l.down) ? l.down : 0)*0.2;
    if (mbps(l.down) > 0.3 || mbps(l.up) > 0.3) h.activeAt = now;
  });
  const tot = sn.links.reduce((a,l) => a + holdFor(l.name).ema, 0);
  if (tot > 12500) sn.links.forEach(l => holdFor(l.name).share = Math.round(holdFor(l.name).ema/tot*100));
}
// how long a line has been down, from NetMerge's outage record ("" when it is not down)
function downFor(l){
  const since = l.outage && l.outage.downSince;
  return since && NM.fmtDown ? NM.fmtDown(Date.now()/1000 - since) : '';
}
function statusOf(l, run){
  if (!l.present) return [downFor(l) ? `Disconnected for ${downFor(l)}` : 'Disconnected', 'var(--warn)'];
  if (!l.enabled) return ['Off', 'var(--dim)'];
  if (!run) return ['Ready', 'var(--mute)'];
  if (l.quotaOut) return ['Allowance used up', 'var(--warn)'];
  if (l.standby) return ['Standing by', 'var(--info)'];
  if (l.slow) return ['Too slow to help: standing by', 'var(--info)'];
  if (l.portal) return ['Needs sign-in', 'var(--warn)'];
  if (l.healthy === false) return [downFor(l) ? `No internet for ${downFor(l)}` : 'No internet', 'var(--bad)'];
  if (l.healthy == null) return ['Checking health', 'var(--mute)'];
  if (Date.now() - holdFor(l.name).activeAt < 5000) return ['Active', 'var(--good)'];
  return ['Online · idle', 'var(--info)'];
}

function renderLinks(sn, act, P){
  const box = $('#links'), run = sn.running;
  $('#connectionsEmpty').hidden=sn.links.length>0;
  const keys = sn.links.map(l=>l.name).join('|');
  if (box.dataset.keys !== keys){
    box.dataset.keys = keys;
    const existing=new Map([...box.children].map(card=>[card.dataset.n,card]));
    const focused=document.activeElement,selection=focused?.tagName==='INPUT'?[focused.selectionStart,focused.selectionEnd]:null;
    const next=document.createElement('div');
    // One card per connection, on Overview: live figures on top, its switch in the header, its settings folded away.
    next.innerHTML = sn.links.map((l,i) => `
      <article class="lk ov-link" data-n="${esc(l.name)}">
        <header class="lk-h">
          <span class="ov-link-icon">${ICONS[l.kind]||ICONS.ethernet}</span>
          <span class="ov-link-name">
            <input class="lbl" value="${esc(l.label)}" spellcheck="false" aria-label="Name for ${esc(l.name)}" title="Click to rename">
            <small class="desc" data-f="desc"></small>
          </span>
          <span class="chip" data-f="status"></span>
          <button class="tog" data-f="tog" role="switch" aria-label="Use ${esc(l.label || l.name)}"></button>
        </header>
        <div class="ov-link-speed"><span class="ov-down"><svg class="mini-gauge" viewBox="0 0 64 38" aria-hidden="true" focusable="false"><path class="mg-track" d="M7 33 A25 25 0 0 1 57 33"/><path class="mg-val" data-f="gauge" d="M7 33 A25 25 0 0 1 57 33" pathLength="100" stroke-dasharray="0 100"/><line class="mg-needle" data-f="gneedle" x1="32" y1="33" x2="32" y2="14" style="transform:rotate(-90deg)"/><circle class="mg-hub" cx="32" cy="33" r="3"/></svg><b class="num" data-f="down">—</b><small>Mbps</small></span><span class="ov-up num">${NM.icon('arrow-up')}<span data-f="up">—</span> <small>Mbps</small></span></div>
        <div class="ov-spark-box"><span class="ov-spark-dot" data-f="sdot" hidden></span><svg class="ov-spark" viewBox="0 0 300 56" preserveAspectRatio="none" aria-hidden="true" focusable="false"><defs><linearGradient id="lkg${i}-${Date.now()%1e6}" x1="0" y1="0" x2="0" y2="1"><stop offset="0"/><stop offset="1"/></linearGradient></defs><line class="ov-spark-base" x1="0" x2="300" y1="55" y2="55"/><path class="ov-spark-area" data-f="area"/><path class="ov-spark-line" data-f="line" vector-effect="non-scaling-stroke"/></svg></div>
        <div class="ov-link-foot">
          <div class="ov-share"><span>Share of traffic <b class="num" data-f="tshare">—</b></span><span class="ov-bar" role="presentation"><i data-f="tbar"></i></span></div>
          <div class="ov-ping"><span>Response</span><b class="num" data-f="ping">—</b><small class="q" data-f="q" hidden></small></div>
        </div>
        <div data-f="missing"></div>
        <details class="role connection-detail lk-settings"><summary>${NM.icon('settings-2')}<span>Settings</span><small data-f="sumHint"></small>${NM.icon('chevron-down')}</summary>
          <div class="lk-settings-body">
            <div class="meta"><span data-f="tags" style="display:contents"></span></div>
            <div class="share">
              <div class="share-h"><span title="How many of the newly opened websites and downloads go to this line.">Share of new connections<b data-f="pct"></b></span>
                <div class="step" data-f="step"><button data-f="minus" aria-label="Give this connection a smaller share">−</button><b class="num" data-f="w"></b><button data-f="plus" aria-label="Give this connection a bigger share">+</button></div></div>
              <div class="share-bar"><div data-f="bar"></div></div>
            </div>
            <label>When to use this line<select class="sel" data-f="role" aria-label="When to use this connection"><option value="">Always</option><option value="busy">Only when the others are busy</option><option value="backup">Only if the others fail</option></select></label><div class="hint2" data-f="roleHint"></div><div class="hint2 slowHint" data-f="slowHint" hidden>This line is much slower or less steady than the others. <button class="btn" data-f="slowBtn" style="padding:2px 8px;font-size:12px">Use it only when the others are busy</button></div>
          </div>
        </details>
      </article>`).join('');
    let cursor=box.firstElementChild;
    for(const child of [...next.children]){const node=existing.get(child.dataset.n)||child;if(node!==cursor)box.insertBefore(node,cursor);cursor=node.nextElementSibling;}
    while(cursor){const nextNode=cursor.nextElementSibling;cursor.remove();cursor=nextNode;}
    if(focused?.isConnected&&box.contains(focused)&&document.activeElement!==focused){focused.focus({preventScroll:true});if(selection)focused.setSelectionRange(...selection);}
    box.querySelectorAll('.lk').forEach(card => {
      const name = card.dataset.n, L = () => local.links.find(x => x.name === name);
      const lbl = card.querySelector('.lbl');
      lbl.onchange = e => { L().label = e.target.value.trim() || name; saveSoon('Renamed'); };
      lbl.onkeydown = e => { if (e.key==='Enter') e.target.blur(); };
      card.querySelector('[data-f=tog]').onclick = () => {
        const l = L(); if (l.enabled && local.links.filter(x=>x.enabled).length===1) return toast('At least one connection must stay on', true);
        l.enabled = !l.enabled; saveSoon(l.enabled ? `${l.label} added to the merge` : `${l.label} left out of the merge; what was open on it reconnects on your other lines`, 0); render();
      };
      card.querySelector('[data-f=slowBtn]').onclick = () => { const l = L(); l.role = 'busy'; saveSoon(`${l.label} will join when the others are busy`); };
      card.querySelector('[data-f=role]').onchange = e => { const l = L(); l.role = e.target.value; saveSoon(l.role === 'backup' ? `${l.label} is now a backup line` : l.role === 'busy' ? `${l.label} will join when the others are busy` : `${l.label} is used all the time`); };
      card.querySelector('[data-f=minus]').onclick = () => { const l=L(); if (l.weight>1){ l.weight--; saveSoon('Share updated'); render(); } };
      card.querySelector('[data-f=plus]').onclick = () => { const l=L(); if (l.weight<5){ l.weight++; saveSoon('Share updated'); render(); } };
    });
  }
  const totalW = local.links.filter(l => l.enabled && sn.links.find(s=>s.name===l.name)?.present).reduce((a,l)=>a+l.weight,0) || 1;
  // a line without internet carries no internet traffic: what its adapter still counts is local (the router, the
  // health checks), so it gets no share and no response time
  const noNet = l => !l.present || l.healthy === false;
  const liveDown = sn.links.reduce((a,l)=>a+(l.present && l.enabled && !noNet(l) && Number.isFinite(l.down) ? l.down : 0),0);
  // one shared scale for every graph, so a taller line really means a faster connection
  const sparkMax = Math.max(125000, ...sn.links.flatMap(l => l.present ? (l.history||[]) : []));
  sn.links.forEach((l,i) => {
    const card = box.querySelector(`.lk[data-n="${CSS.escape(l.name)}"]`); if (!card) return;
    const ll = local.links.find(x=>x.name===l.name) || l, c = colorOf(l.name);
    card.style.setProperty('--c', c);
    card.classList.toggle('off', !ll.enabled || !l.present);
    card.classList.toggle('dim', !(run && l.present && ll.enabled && l.healthy === true && !l.standby && !l.slow && !l.portal && !l.quotaOut));
    // one word for the card's state (healthy, standing by, no internet…), and a short glow when a line comes back
    { const state = typeof flowState === 'function' ? flowState({...l, enabled: ll.enabled}, run) : '', was = card.dataset.state;
      if (was !== state) { card.dataset.state = state;
        if (['down', 'gone', 'checking'].includes(was) && ['moving', 'idle'].includes(state)) { card.classList.add('recovered'); clearTimeout(card._rec); card._rec = setTimeout(() => card.classList.remove('recovered'), 4000); } } }
    const f = n => card.querySelector(`[data-f=${n}]`);
    const [st, sc] = statusOf({...l, enabled: ll.enabled}, run);
    f('status').textContent = st; f('status').style.setProperty('--c', sc);
    f('tog').classList.toggle('on', ll.enabled); f('tog').setAttribute('aria-checked', ll.enabled);
    f('desc').textContent = l.present ? `${l.ssid ? l.ssid+' · ' : ''}${l.desc}${l.linkRate ? ' · '+l.linkRate : ''}` : 'Not connected';
    f('desc').title = l.ssid ? `Wi-Fi network: ${l.ssid}` : '';
    const h = holdFor(l.name), on = l.present && ll.enabled;
    // live figures
    f('down').textContent = l.present ? fmtM(l.down) : '—';
    f('up').textContent = l.present ? fmtM(l.up) : '—';
    { const scale = Math.max(5, niceMax(mbps(h.peak) * 1.15)), p = run && on ? Math.max(0, Math.min(1, (mbps(l.down) || 0) / scale)) : 0;
      f('gauge').setAttribute('stroke-dasharray', `${(p*100).toFixed(2)} 100`); f('gauge').style.stroke = speedColor(p);
      f('gneedle').style.transform = `rotate(${(-90 + 180*p).toFixed(1)}deg)`;
      f('gauge').closest('svg').setAttribute('data-tier', speedTier(p)); }
    const tshare = on && !noNet(l) && liveDown > 0 ? Math.round((l.down||0)/liveDown*100) : null;
    f('tshare').textContent = tshare == null ? '—' : tshare + '%';
    f('tbar').style.width = (tshare || 0) + '%';
    f('ping').textContent = !noNet(l) && h.delay ? h.delay + ' ms' : '—';
    { const q = f('q'), lab = !noNet(l) && h.delay && l.quality && l.quality.label ? l.quality.label : ''; q.hidden = !lab; q.textContent = lab; q.className = 'q ' + lab.toLowerCase(); }
    { const hist = l.present ? (l.history||[]).slice(-90) : [];
      if (hist.length > 1) { const n = 90, x = k => (k + n - hist.length)/(n-1)*300, y = v => 54 - v/sparkMax*50;
        // a smooth curve through the readings (midpoint quadratics), the same number of points every second once
        // the 90 seconds are full, so the line glides from one reading to the next instead of jumping
        const pts = hist.map((v,k) => [x(k), y(v)]);
        const line = pts.map(([px,py],k) => { if (!k) return `M${px.toFixed(1)} ${py.toFixed(1)}`; const [qx,qy] = pts[k-1]; return `Q${qx.toFixed(1)} ${qy.toFixed(1)} ${((qx+px)/2).toFixed(1)} ${((qy+py)/2).toFixed(1)}`; }).join(' ') + ` L${pts.at(-1)[0].toFixed(1)} ${pts.at(-1)[1].toFixed(1)}`;
        f('line').setAttribute('d', line); f('area').setAttribute('d', `${line} L300 56 L${x(0).toFixed(1)} 56 Z`);
        { const last = pts.at(-1), dot = f('sdot'); if (dot) { dot.style.left = (last[0] / 3) + '%'; dot.style.top = (last[1] / 56 * 100) + '%'; dot.hidden = !(run && on); } }
        const g = card.querySelector('linearGradient'); f('area').setAttribute('fill', `url(#${g.id})`);
      } else { f('line').removeAttribute('d'); f('area').removeAttribute('d'); } }
    card.setAttribute('aria-label', `${ll.label || l.label || l.name}: ${statusOf({...l, enabled: ll.enabled}, run)[0]}, ${l.present ? fmtM(l.down) : '—'} Mbps down`);
    const tag = (txt, title, dim) => `<span class="tag${dim ? ' dim' : ''}" title="${title}">${txt}</span>`;
    // Live figures (speed, response time, share of traffic) are on Overview; usage is on Usage. Here: who the line is.
    setHTML(f('tags'), [
      tag('Local ' + (l.present ? esc(l.ip) : '—'), 'Address on your network', !l.present),
      tag(h.publicIP ? 'Public ' + esc(h.publicIP) : 'Public address…', 'Internet address (what websites see)', !h.publicIP)
    ].join('') + (() => {
      // same public address as another line: say so on the card too, where it cannot be pushed aside
      const twins = (sn.sameIsp || []).filter(x => x !== l.label);
      return (sn.sameIsp || []).includes(l.label) && twins.length
        ? `<span class="tag warn" title="Both show the same public address, so merging them cannot add speed">Same provider as ${esc(twins.join(', '))}</span>` : '';
    })());
    f('missing').innerHTML = l.present ? '' : '<div class="warn-line">Not connected. It rejoins by itself when it is plugged in again. <button class="btn" style="margin-left:8px;padding:2px 10px" data-forget="' + esc(l.name) + '">Forget it</button></div>';
    f('w').textContent = '×'+ll.weight;
    { const r = f('role'); if (document.activeElement !== r) r.value = ll.role || ''; f('roleHint').textContent = ll.role === 'busy' ? (local.mode === 'fast' && !local.classicBalance ? 'Saves this line: it joins only when the other lines are nearly full.' : 'Works only with Smart balancing in “fastest” mode; for now this line is used like the others.') : ll.role === 'backup' ? 'Kept in reserve: it is used only if the other lines stop working.' : 'Used all the time, together with the other lines.'; }
    { const poor = run && on && !ll.role && (l.slow || (l.quality && l.quality.label === 'Poor')); f('slowHint').hidden = !poor; }
    f('minus').disabled = ll.weight <= 1; f('plus').disabled = ll.weight >= 5;
    const smart = !!sn.smart && !local.mode.startsWith('link:') && local.mode !== 'stable';
    f('step').style.display = smart ? 'none' : '';
    const single = local.mode.startsWith('link:'), pct = single ? (local.mode === 'link:'+l.name ? 100 : 0) : smart ? ((ll.enabled && l.present) ? Math.round((l.slots||0)/8*100) : 0) : ((ll.enabled && l.present) ? Math.round(ll.weight/totalW*100) : 0);
    card.querySelector('.share-h>span').title = single ? 'In one-line mode everything uses the chosen line.' : smart ? 'How many of the newly opened websites and downloads go to this line. NetMerge decides it by itself from the line\'s spare speed right now. (Share of traffic, above, is how much data the line actually carries.)' : 'Set with − and +: a bigger share sends more of the newly opened websites and downloads to this line.';
    f('pct').textContent = (ll.enabled && l.present) ? pct+'%' : '—';
    f('bar').style.width = pct+'%';
    f('sumHint').textContent = ll.role === 'busy' ? 'Only when busy' : ll.role === 'backup' ? 'Backup only' : '';
  });
}

function setupCanvas(c){
  const r = c.getBoundingClientRect(), d = devicePixelRatio || 1;
  if (c.width !== Math.round(r.width*d) || c.height !== Math.round(r.height*d)){ c.width = Math.round(r.width*d); c.height = Math.round(r.height*d); }
  const g = c.getContext('2d'); g.setTransform(d,0,0,d,0,0); g.clearRect(0,0,r.width,r.height);
  return [g, r.width, r.height];
}
/* plain-language times and days, used everywhere a time or a date is shown */
function agoText(t){
  if(!t) return 'never';
  const s = Math.max(0, Math.floor(Date.now()/1000 - t));
  if (s < 45) return 'just now';
  if (s < 3600) return Math.max(1, Math.round(s/60)) + ' min ago';
  if (s < 48*3600) { const h = Math.round(s/3600); return h + (h === 1 ? ' hour ago' : ' hours ago'); }
  const d = Math.round(s/86400); return d + (d === 1 ? ' day ago' : ' days ago');
}
function dayText(iso, withYear){
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso||''); if (!m) return iso || '';
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  const sameYear = d.getFullYear() === new Date().getFullYear();
  return d.toLocaleDateString(undefined, {day:'numeric', month:'short', ...(withYear || !sameYear ? {year:'numeric'} : {})});
}
function niceMax(v){ for (const s of [1,2,5,10,20,25,40,50,80,100,150,200,250,400,500,800,1000,2000]) if (v<=s) return s; return Math.ceil(v/1000)*1000; }

function drawChart(){
  if(chartPaused)return;
  const c = $('#chart'); const [g,w,h] = setupCanvas(c); if(w<10||h<10)return;
  const P = pal(), links = S.snap.links.filter(l => l.enabled && l.history && l.history.length);
  const n = 90, padT = 30, padB = 24, padL = 12, padR = 78;
  const len = Math.max(0, ...links.map(l => l.history.length));
  const stack = []; let acc = new Array(len).fill(0);
  links.forEach(l => { const off = len - l.history.length; const idx = S.snap.links.findIndex(s=>s.name===l.name);
    const top = acc.map((a,i) => a + (i>=off ? l.history[i-off] : 0)); stack.push({l, col:colorOf(l.name), base:acc, top}); acc = top; });
  const maxM = niceMax(mbps(Math.max(...acc, 125000)) * 1.12);
  const X = i => padL + (i + n - len)/(n-1) * (w-padL-padR), Y = b => h - padB - (mbps(b)/maxM) * (h-padT-padB);
  g.font = '11px ' + css('--mono'); g.textAlign = 'left';
  for (let k=0;k<=4;k++){ const v = maxM*k/4, yy = Math.round(h - padB - (k/4)*(h-padT-padB)) + .5;
    g.strokeStyle = css('--line'); g.lineWidth = 1; g.beginPath(); g.moveTo(padL, yy); g.lineTo(w-padR, yy); g.stroke();
    g.fillStyle = css('--dim'); g.fillText(fmt(v)+' Mbps', w-padR+8, yy+4); }
  chartGeo = {len, X, Y, w, h, padL, padR, stack, acc, n};
  if (!len) return;
  // smooth curves through the samples (midpoint quadratics: they pass near every reading and never overshoot much)
  const curve = (vals, back) => { const pts = vals.map((v,i)=>[X(i),Y(v)]); if (back) pts.reverse();
    pts.forEach(([x,y],i)=>{ if(!i){ back ? g.lineTo(x,y) : g.moveTo(x,y); return; } const [px,py]=pts[i-1]; g.quadraticCurveTo(px,py,(px+x)/2,(py+y)/2); if(i===pts.length-1)g.lineTo(x,y); }); };
  const dark = document.documentElement.dataset.theme === 'dark';
  stack.forEach(({col,base,top}) => {
    g.beginPath(); curve(top); curve(base, true);
    g.closePath(); const gr = g.createLinearGradient(0,padT,0,h); gr.addColorStop(0,col+(dark?'66':'55')); gr.addColorStop(1,col+'0a'); g.fillStyle = gr; g.fill();
    g.save(); if (dark) { g.shadowColor = col; g.shadowBlur = 10; }
    g.beginPath(); curve(top); g.strokeStyle = col; g.lineWidth = 2; g.lineJoin='round'; g.stroke(); g.restore();
  });
  const i = hover >= 0 ? Math.min(hover, len-1) : len-1;
  g.fillStyle = css('--text'); g.beginPath(); g.arc(X(i), Y(acc[i]||0), 3.4, 0, 7); g.fill();
  if (hover >= 0){ g.strokeStyle = css('--line2'); g.setLineDash([4,4]); g.beginPath(); g.moveTo(X(i)+.5, padT-6); g.lineTo(X(i)+.5, h-padB); g.stroke(); g.setLineDash([]); }
}
const cv = $('#chart');
cv.addEventListener('mousemove', e => {
  if (!chartGeo || !chartGeo.len) return;
  const r = cv.getBoundingClientRect(), x = e.clientX - r.left, G = chartGeo;
  const idx = Math.round((x - G.padL)/(G.w-G.padL-G.padR)*(G.n-1)) - (G.n - G.len);
  if (idx < 0 || idx >= G.len) { hover = -1; $('#tip').hidden = true; drawChart(); return; }
  hover = idx; drawChart();
  const tip = $('#tip');
  tip.innerHTML = G.stack.map(s => `<div><span><i style="background:${s.col}"></i>${esc(s.l.label)}</span><b class="num">${fmtM(s.l.history[idx-(G.len-s.l.history.length)]||0)}</b></div>`).join('') + `<div class="t"><span>Total</span><b class="num">${fmtM(G.acc[idx])} Mbps</b></div>`;
  tip.hidden = false;
  const tw = tip.offsetWidth; tip.style.left = Math.min(Math.max(8, G.X(idx) - tw/2), G.w - tw - 8) + 'px'; tip.style.top = '34px';
});
cv.addEventListener('mouseleave', () => { hover = -1; $('#tip').hidden = true; if (S) drawChart(); });


let chartPaused=false;
$('#chartPause').onclick=()=>{
  chartPaused=!chartPaused;$('#chartPause').setAttribute('aria-pressed',chartPaused);$('#chartPause').setAttribute('aria-label',chartPaused?'Resume chart updates':'Pause chart updates');$('#chartPause').innerHTML=NM.icon(chartPaused?'play':'pause');
  $('.live-label').innerHTML=chartPaused?'Paused · 90 seconds':'<i></i> Live · 90 seconds';if(!chartPaused&&S)drawChart();
};
cv.addEventListener('keydown',e=>{
  if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key)||!chartGeo?.len)return;
  e.preventDefault();
  hover=e.key==='Home'?0:e.key==='End'?chartGeo.len-1:Math.max(0,Math.min(chartGeo.len-1,(hover<0?chartGeo.len-1:hover)+(e.key==='ArrowLeft'?-1:1)));
  const readout=$('#chartReadout');readout.setAttribute('aria-live','polite');readout.textContent=`${chartGeo.len-1-hover} seconds ago: ${fmtM(chartGeo.acc[hover])} Mbps combined download`;
  if(!chartPaused)drawChart();
});
