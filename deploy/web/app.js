'use strict';
const $ = id => document.getElementById(id);
const field = (form, key) => $(form).elements.namedItem(key);
const date = n => n ? new Date(n*1000).toLocaleString('pl-PL') : '—';
let code='', selected;
async function api(action, body='') {
  const res = await fetch('/'+action, {method:'POST', headers:{Authorization:'Bearer '+code}, body});
  if (res.status===403) throw Error('Sprawdź kod sesji w terminalu.');
  const result = await res.json();
  if (!res.ok) throw Error(result.error);
  return result;
}
function on(el, fn, event='click') {
  el.addEventListener(event, async e=>{
    e.preventDefault();
    $('error').hidden=true;
    try { await fn(); }
    catch(err) {
      $('error').textContent=err.message;
      $('error').hidden=false;
      window.scrollTo(0,0);
    }
  });
}
function tab(id) {
  document.querySelectorAll('#workspace section').forEach(s=>s.hidden=s.id!==id);
  document.querySelectorAll('nav button').forEach(b=>b.classList.toggle('active',b.dataset.tab===id));
}
document.querySelectorAll('nav button').forEach(b=>on(b,()=>tab(b.dataset.tab)));
function table(id, titles, data) {
  const out=$(id).querySelector('div');
  out.replaceChildren();
  if (!data.length) {out.textContent=id==='sites'?'Brak witryn. Dodaj serwer i odśwież po zakończeniu skanu.':'Brak wpisów.';return;}
  const t=document.createElement('table');
  for(const row of [titles,...data]) {
    const tr=t.insertRow();
    for(const value of row) {
      const cell=document.createElement(row===titles?'th':'td');
      cell.append(value??'—');
      tr.append(cell);
    }
  }
  out.append(t);
}
function actions(site) {
  const box=document.createElement('span');
  for(const [title,fn] of [['Szczegóły',details],['Plan',plan]]) {
    const b=document.createElement('button');
    b.textContent=title;
    on(b,()=>fn(site));
    box.append(b);
  }
  return box;
}
async function refresh() {
  const session=await api('session');
  $('signin').hidden=true;
  $('refresh').hidden=false;
  $('lock').hidden=$('workspace').hidden=session.locked;
  $('locked').hidden=!session.locked;
  $('status').textContent=session.locked?'Baza zablokowana':'Sesja do '+new Date(session.expires).toLocaleString('pl-PL');
  if (session.locked) {
    document.querySelectorAll('form').forEach(f=>f.reset());
    document.querySelectorAll('pre,section>div,#feed,#site,#suggestion').forEach(e=>e.replaceChildren());
    selected=null;
    tab('sites');
    return;
  }
  const sites=await api('sites');
  table('sites',['Witryna','WP','PHP WWW','PHP CLI','Kopia','Aktualizacje','Operacje'],sites.map(s=>[
    s.home||s.path,s.wp_version,s.runtime?.php_web?.version,s.runtime?.php_cli,s.backup?s.backup_hours+' h':'—',
    s.layout==='bedrock'?'Bedrock':s.update?'Tak':'—',actions(s)]));
  table('hosts',['Adres','Login','Stan','Skan','Sprawdzono','Katalogi'],(await api('hosts')).map(h=>[
    h.address+':'+h.port,h.login,h.state,h.result,date(h.checked_at),h.roots.join(', ')]));
  table('queue',['ID','Ścieżka','Operacja','Stan','Termin','Wynik','Archiwum'],(await api('queue')).map(j=>[
    j.id,j.path,j.action,j.status,date(j.due),j.code,j.object]));
  const wf=await api('wordfence');
  $('feed').textContent=(wf.result||'Brak klucza')+' · '+date(wf.checked)+' · Wydania '+(wf.count||0);
}
on($('signin'),async()=>{code=field('signin','code').value.trim();$('signin').reset();await refresh();},'submit');
on($('refresh'),refresh);
for(const id of ['unlock','lock']) on($(id),async()=>{await api(id);await refresh();});
on($('token'),async()=>{
  const token=field('token','token').value.trim();
  $('token').reset();
  await api('set-key',token);
  await refresh();
},'submit');
on($('forget'),async()=>{if(confirm('Usunąć klucz Wordfence?')){await api('forget');await refresh();}});
on($('hint'),async()=>{
  const data=await api('suggest',field('host','address').value);
  field('host','port').value=data.port;
  field('host','argv').value=(data.argv||['wp']).join(' ');
  $('suggestion').textContent=(data.scan||[]).join(' · ');
});
on($('gen'),async()=>{
  const data=await api('generate');
  field('host','identity').value=data.ref;
  $('install').textContent='Na koncie hostingu wykonaj poniższą komendę.\n'+data.install;
});
on($('host'),async()=>{
  const data=Object.fromEntries(new FormData($('host')));
  data.port=Number(data.port);
  data.roots=data.roots.split('|').map(v=>v.trim());
  data.argv=data.argv.trim().split(/\s+/);
  data.read_metadata=!!data.read_metadata;
  await api('add',JSON.stringify(data));
  $('host').reset();
  $('install').textContent=$('suggestion').textContent='';
  tab('hosts');
  await refresh();
},'submit');
async function details(s) {
  const d=await api('details?id='+s.id);
  $('details').querySelector('pre').textContent=[d.title,d.home,s.host,s.path,d.admin_email,'','Administratorzy',
    ...(d.admins||[]).map(u=>u.user_login+'   '+u.user_email),'','Komponenty',
    ...(d.runtime?.components||[]).map(c=>[c.type,c.slug,c.version,c.available].join('   '))].join('\n');
  tab('details');
}
async function plan(s) {
  const prev=await api('execution?id='+s.id);
  const profiles=await api('profiles');
  const f=k=>field('policy',k);
  f('profile').replaceChildren(...['auto',...profiles.filter(p=>p.layout===s.layout).map(p=>p.name)].map(n=>new Option(n,n)));
  f('profile').value=s.profile||'auto';
  f('backup_hours').value=s.backup_hours||24;
  f('update').disabled=s.layout!=='classic';
  f('update').checked=s.layout==='classic'&&s.update;
  f('backup').checked=s.backup;
  f('night').checked=!!prev.night;
  for(const key of ['recipient','health','marker']) f(key).value=prev[key]||'';
  f('approved').value=(prev.approved||[]).join(', ');
  selected=s;
  $('site').textContent=(s.home||s.path)+' · '+s.layout;
  tab('plan');
}
on($('policy'),async()=>{
  const data=Object.fromEntries(new FormData($('policy')));
  for(const k of ['night','backup','update']) data[k]=!!data[k];
  data.approved=data.approved.split(',').map(s=>s.trim()).filter(Boolean);
  data.backup_hours=Number(data.backup_hours);
  data.site_id=selected.id;
  data.version=selected.version;
  if((data.backup||data.update)&&!confirm('Zadania mogą ruszyć od razu. Kopia zawiera wszystkie tabele bazy. Potwierdzasz zakres i klucz age?'))return;
  await api('automation',JSON.stringify(data));
  tab('sites');
  await refresh();
},'submit');
