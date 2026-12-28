'use strict';
const $ = id => document.getElementById(id);
const field = (form, key) => $(form).elements.namedItem(key);
const date = n => n ? new Date(n*1000).toLocaleString('pl-PL') : '—';
let code='', selected;
async function api(action, body='') {
  const res = await fetch('/'+action, {method:'POST', headers:{Authorization:'Bearer '+code}, body});
  if (res.status===413) throw Error('Formularz przekracza dozwolony rozmiar. Skróć pola.');
  if (res.status===403) throw Error('Sprawdź kod sesji w terminalu.');
  const result = await res.json();
  if (!res.ok && result.error==='API HTTP 404' && /^(manual|history)/.test(action))
    throw Error('Ta funkcja wymaga aktualizacji VPS. Zablokuj bazę, otwórz Aktualizacja WP Fleet na VPS i sprawdź wersję.');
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
document.querySelectorAll('nav button').forEach(b=>on(b,async()=>{tab(b.dataset.tab);if(b.dataset.tab==='history')await historyPage();}));
function table(id, titles, data) {
  const out=$(id).querySelector('div');
  out.replaceChildren();
  if (!data.length) {out.textContent=id==='sites'?'Brak witryn. Dodaj serwer i odśwież po zakończeniu skanu.':id==='queue'?'Nie ma jeszcze zadań. Skanowanie zobaczysz w Historii. W Witrynach wybierz Plan i operacje, aby uruchomić kopię lub włączyć harmonogram.':'Brak wpisów.';return;}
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
  for(const [title,fn] of [['Szczegóły',details],['Plan i operacje',plan]]) {
    const b=document.createElement('button');
    b.textContent=title;
    on(b,()=>fn(site));
    box.append(b);
  }
  return box;
}
let feedTimer, feedSerial=0;
async function feedStatus(){
  clearTimeout(feedTimer);
  const serial=++feedSerial;
  const wf=await api('wordfence');
  if(serial!==feedSerial||$('workspace').hidden)return;
  const result=wf.result;
  const messages={
    pending:'Klucz zapisany. Połączenie nie zostało jeszcze sprawdzone.',
    ok:'Połączenie udane. Pobrano indeks Wordfence.',
    http_429:'Limit zapytań Wordfence (429). Poczekaj na odnowienie limitu. Brak automatycznych prób.',
    http_401:'Wordfence odrzucił klucz (401). Sprawdź klucz API.',
    http_403:'Wordfence odmówił dostępu (403). Sprawdź uprawnienia klucza.',
    network:'Nie udało się połączyć z Wordfence. Sprawdź sieć VPS.',
    invalid_feed:'Odpowiedź Wordfence nie zawiera poprawnego indeksu.'
  };
  $('syncFeed').disabled=!wf.manual_only||!result||wf.running;
  $('saveToken').disabled=!wf.manual_only||wf.running;
  $('forget').disabled=!result;
  $('feedMode').textContent=wf.manual_only?'Tylko ręcznie. Zapis klucza i odświeżanie panelu nie wysyłają zapytań do Wordfence.':'Uwaga! Starsza wersja VPS pobiera dane automatycznie. Zaktualizuj serwer. Aby zatrzymać pobieranie wcześniej, usuń klucz lub zablokuj bazę.';
  $('feed').textContent=wf.running?'Pobieranie danych z Wordfence…':!result?'Brak zapisanego klucza.':
    (messages[result]||'Wynik pobrania · '+result)+(wf.checked?' · '+date(wf.checked):'');
  $('feedData').textContent=!wf.running&&result==='ok'?'Wydania z poprawkami w całym indeksie Wordfence · '+wf.count.toLocaleString('pl-PL')+
    (wf.valid_until?' · Indeks aktywny do '+date(wf.valid_until):' · Indeks nieaktywny. Widoczny jest ostatni wynik.'):'';
  if(wf.valid_until&&!wf.running)feedTimer=setTimeout(()=>feedStatus().catch(()=>{}),Math.max(5000,Math.min(3901000,1000*(wf.valid_until+1)-Date.now())));
  if(wf.running)feedTimer=setTimeout(()=>feedStatus().catch(()=>{$('feed').textContent='Brak odpowiedzi VPS. Odśwież panel, aby sprawdzić wynik.';}),2500);
}
on($('syncFeed'),async()=>{
  if(!confirm('Pobrać indeks teraz? To zapytanie do Wordfence obciąża limit klucza.'))return;
  $('syncFeed').disabled=true;
  $('feed').textContent='Zlecam pobranie…';
  try {await api('sync-feed');}
  finally {await feedStatus();}
});
function updates(s){
  const list=s.runtime?.components;
  return Array.isArray(list)&&list.length?list.filter(c=>c.available&&c.available!==c.version):null;
}
function updateCount(s){
  const list=updates(s);
  if(!list)return 'Brak danych';
  const times=s.runtime.checked;
  const recent=s.state==='active'&&s.host_state==='verified'&&s.last_seen>Date.now()/1000-7200&&
    ['core','plugins','themes'].every(k=>times?.[k]>Date.now()/1000-86400);
  const button=document.createElement('button');
  button.textContent=(list.length?String(list.length):recent?'0':'Brak potw.')+(recent?'':' *');
  button.title='Pokaż wersje i daty sprawdzenia';
  on(button,()=>details(s));
  return button;
}
function updateText(s){
  const rows=updates(s), t=s.runtime?.checked;
  return ['Dostępne aktualizacje · skan '+date(s.last_seen),
    ...(!rows?['Brak danych o komponentach.']:rows.length?rows.map(c=>[c.type==='core'?'WordPress':c.type+':'+c.slug,c.version,'→',c.available].join('  ')):['WordPress nie zgłosił aktualizacji w tym odczycie.']),
    'Ostatnie sprawdzenie przez WordPress','Rdzeń · '+date(t?.core)+'   Wtyczki · '+date(t?.plugins)+'   Motywy · '+date(t?.themes)].join('\n');
}
let ageDefault='';
function displayAge(data){
  ageDefault=data.recipient||'';
  $('ageCreate').textContent='Wygeneruj domyślny klucz age';
  $('ageCreate').hidden=!!ageDefault;
  $('ageUse').hidden=!ageDefault;
  $('ageState').textContent=ageDefault?'Domyślny klucz profilu · '+ageDefault+'\nKopia z kluczem prywatnym · operator-backups/'+data.snapshot+'\nZachowaj ten plik poza komputerem.':'Wygeneruj klucz raz dla wszystkich witryn. Prywatna część zostanie zaszyfrowana w profilu i jego kopii. Możesz też wkleić własny klucz publiczny.';
  if(!field('policy','recipient').value)field('policy','recipient').value=ageDefault;
}
on($('ageCreate'),async()=>{
  const site=selected;
  $('ageCreate').disabled=true;
  $('ageState').textContent='Zapisuję i sprawdzam zaszyfrowaną kopię profilu…';
  try{
    const data=await api('age-create');
    if(selected===site)displayAge(data);
  }catch(err){
    $('ageState').textContent=err.message;
    throw err;
  }finally{$('ageCreate').disabled=false;}
});
on($('ageUse'),()=>{
  if(field('policy','recipient').value!==ageDefault&&confirm('Wstawić domyślny klucz do formularza? Starsze kopie nadal wymagają poprzedniego klucza.')){
    field('policy','recipient').value=ageDefault;
    changed('policy');
  }
});
async function refresh() {
  const session=await api('session');
  $('signin').hidden=true;
  $('maintenance').hidden=false;
  $('upgrade').hidden=true;
  $('refresh').hidden=false;
  $('lock').hidden=$('workspace').hidden=session.locked;
  $('locked').hidden=!session.locked;
  $('status').textContent=session.locked?'Baza zablokowana':'Sesja do '+new Date(session.expires).toLocaleString('pl-PL');
  if (session.locked) {
    document.querySelectorAll('form').forEach(f=>f.reset());
    document.querySelectorAll('pre,section>div,#feed,#site,#suggestion').forEach(e=>e.replaceChildren());
    $('fingerprint').textContent='';
    $('verifyHost').hidden=true;
    clearTrust();
    knownSites=[];
    clearTimeout(feedTimer);
    feedSerial++;
    ageDefault='';
    $('ageState').textContent=$('feedData').textContent='';
    events=[];
    $('receipt').textContent='';
    for(const kind of ['host','policy']) resetDraft(kind);
    selected=null;
    tab('sites');
    return;
  }
  const sites=await api('sites');
  knownSites=sites;
  await listDrafts();
  table('sites',['Witryna','WP','PHP WWW','PHP CLI','Kopia','Automat WP','Dostępne','Operacje'],sites.map(s=>[
    s.home||s.path,s.wp_version,s.runtime?.php_web?.version,s.runtime?.php_cli,s.backup?s.backup_hours+' h':'—',
    s.layout==='bedrock'?'Bedrock':s.update?'Tak':'—',updateCount(s),actions(s)]));
  table('hosts',['Adres','Login','Stan','Skan','Sprawdzono','Katalogi'],(await api('hosts')).map(h=>[
    h.address+':'+h.port,h.login,h.state,h.result,date(h.checked_at),h.roots.join(', ')]));
  if(!$('history').hidden)await historyPage();
  table('queue',['ID','Źródło','Ścieżka','Operacja','Stan','Termin','Wynik','Archiwum'],(await api('queue')).map(j=>[
    j.id,originLabel(j.actor),j.path,j.action,j.status,date(j.due),j.code,j.object]));
  await feedStatus();
}
on($('signin'),async()=>{code=field('signin','code').value.trim();$('signin').reset();await refresh();},'submit');
on($('refresh'),refresh);
for(const id of ['unlock','lock']) on($(id),async()=>{if(id==='lock'){try{await flushDrafts();}catch{if(!confirm('Nie udało się zapisać szkicu. Zablokować mimo to?'))return;}}await api(id);await refresh();});
on($('token'),async()=>{
  const token=field('token','token').value.trim();
  if(!token)throw Error('Podaj klucz API.');
  await api('set-key',token);
  $('token').reset();
  $('feed').textContent='Zapisano klucz. Połączenie nie zostało jeszcze sprawdzone.';
  await feedStatus();
},'submit');
on($('forget'),async()=>{if(confirm('Usunąć klucz Wordfence?')){await api('forget');await refresh();}});
on($('hint'),async()=>{
  const data=await api('suggest',field('host','address').value);
  field('host','port').value=data.port;
  keyBox.dispatchEvent(new Event('input'));
  field('host','argv').value=(data.argv||['wp']).join(' ');
  $('suggestion').textContent=data.scan?.length?'Przykładowy układ: '+data.scan.join(' · ')+' — w polu katalogów wpisz pełną ścieżkę z pwd -P.':'';
  changed('host');
});
on($('gen'),async()=>{
  const data=await api('generate');
  field('host','identity').value=data.ref;
  $('install').textContent='Na koncie hostingu wykonaj poniższą komendę.\n'+data.install;
  changed('host');
});
on($('host'),async()=>{
  const data=Object.fromEntries(new FormData($('host')));
  data.roots=[...new Set(data.roots.split('|').map(v=>v.trim().replace(/\/+$/,'')))];
  if(data.roots.length>12||data.roots.some(path=>!path.startsWith('/')||path.includes('//')||
      path.split('/').some(part=>part==='.'||part==='..')||/[*?\[\]]/.test(path)||new TextEncoder().encode(path).length>=1024))
    throw Error('Podaj od 1 do 12 pełnych ścieżek oddzielonych |. Wklej wynik pwd -P z hostingu, bez ~ i gwiazdek.');
  data.host_key=await keyFor(data);
  if(!data.host_key)return;
  data.port=Number(data.port);
  data.argv=data.argv.trim().split(/\s+/);
  data.read_metadata=!!data.read_metadata;
  try { await api('add',JSON.stringify(data)); }
  catch(err) {
    if(err.message==='API HTTP 409') throw Error('Konflikt zapisu. Sprawdź zapisany klucz hosta, konto i tożsamość SSH. Istniejącego klucza nie zmieniono.');
    throw err;
  }
  await finishDraft('host');
  $('host').reset();
  clearTrust();
  $('verifyHost').hidden=true;
  $('fingerprint').textContent='';
  $('install').textContent=$('suggestion').textContent='';
  tab('hosts');
  await refresh();
},'submit');
let events=[];
const originLabel=a=>({operator:'Operator',scheduler:'Harmonogram'})[a]||a;
async function historyPage(before=0) {
  const page=await api('history?before='+before);
  if($('workspace').hidden)return;
  events=before?events.concat(page):page;
  $('older').hidden=page.length<100;
  table('history',['Czas','Zadanie','Źródło','Serwer / witryna','Etap','Wynik','Szczegóły'],events.map(e=>[
    date(e.at),e.job?'#'+e.job+' '+e.action:'—',originLabel(e.actor),[e.host,e.path].filter(Boolean).join(' ')||'—',
    ({discover:'Skan',queued:'Zlecenie',finish:'Koniec',backup:'Kopia',connect:'Połączenie',automation:'Plan'})[e.step]||e.step,
    e.result,[e.code,e.changes,e.bytes?e.bytes.toLocaleString('pl-PL')+' B':''].filter(Boolean).join(' · ')
  ]));
}
on($('older'),async()=>{
  $('older').disabled=true;
  try {await historyPage(events.at(-1).id);}finally{$('older').disabled=false;}
});
for(const action of ['backup','update']) {
  const button=$(action+'Now');
  on(button,async()=>{
    const f=k=>field('policy',k).value.trim();
    const update=action==='update';
    if(!/^age1[a-z0-9]{58}$/.test(f('recipient')))throw Error('Podaj publiczny klucz age do szyfrowania kopii (age1…).');
    const data={site_id:selected.id,version:selected.version,request_id:crypto.randomUUID(),action,profile:f('profile'),recipient:f('recipient')};
    if(update){
      data.health=f('health');
      data.marker=f('marker');
      data.approved=f('approved').split(',').map(s=>s.trim()).filter(Boolean);
      if(!data.health.startsWith('https://')||!data.marker||!data.approved.some(c=>c!=='translations'))
        throw Error('Podaj adres HTTPS, fragment strony i komponent, np. core lub plugin:akismet.');
    }
    const task=update?'Aktualizacja dostępnych wydań ('+data.approved.join(', ')+') z pełną kopią przed zmianą':'Kopia ('+data.profile+')';
    if(!confirm(task+' dla '+selected.host+' '+selected.path+'? Kopia obejmuje wszystkie tabele bazy. To rzeczywista operacja.'))return;
    button.disabled=true;
    try {
      const job=await api('manual',JSON.stringify(data));
      $('receipt').textContent='Przyjęto zadanie #'+job.id+'.';
      tab('queue');
      await refresh();
    }catch(err){
      if(err.message==='API HTTP 409')throw Error('Sprawdź kolejkę, profil i wynik skanu z metadanymi z ostatnich 2 godzin. Odśwież witryny przed ponowieniem.');
      if(err.message==='API HTTP 400')throw Error('Sprawdź publiczny klucz age, adres HTTPS i listę komponentów.');
      throw err;
    }finally{button.disabled=false;}
  });
}
async function details(s) {
  const d=await api('details?id='+s.id);
  $('details').querySelector('pre').textContent=[d.title,d.home,s.host,s.path,d.admin_email,'',updateText(s),'','Administratorzy',
    ...(d.admins||[]).map(u=>u.user_login+'   '+u.user_email),'','Komponenty',
    ...(d.runtime?.components||[]).map(c=>[c.type,c.slug,c.version,c.available].join('   '))].join('\n');
  tab('details');
}
async function plan(s) {
  await flushDrafts();
  resetDraft('policy');
  const prev=await api('execution?id='+s.id);
  const profiles=await api('profiles');
  const f=k=>field('policy',k);
  f('profile').replaceChildren(...['auto',...profiles.filter(p=>p.layout===s.layout).map(p=>p.name)].map(n=>new Option(n,n)));
  f('profile').value=s.profile||'auto';
  f('backup_hours').value=s.backup_hours||24;
  $('updateNow').hidden=$('updateHelp').hidden=s.layout!=='classic';
  f('update').disabled=s.layout!=='classic';
  f('update').checked=s.layout==='classic'&&s.update;
  f('backup').checked=s.backup;
  f('night').checked=!!prev.night;
  for(const key of ['recipient','health','marker']) f(key).value=prev[key]||'';
  f('approved').value=(prev.approved||[]).join(', ');
  selected=s;
  $('site').textContent=(s.home||s.path)+' · '+s.layout;
  $('available').textContent=updateText(s);
  $('ageCreate').hidden=$('ageUse').hidden=true;
  $('ageState').textContent='Sprawdzam lokalny profil…';
  ageDefault='';
  tab('plan');
  try{
    const data=await api('age-status');
    if(selected===s)displayAge(data);
  }catch(err){
    $('ageState').textContent=err.message;
    $('ageCreate').hidden=false;
    $('ageCreate').textContent='Ponów zapis klucza';
  }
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
  await finishDraft('policy');
  tab('sites');
  await refresh();
},'submit');

function publicKey(line) {
  const host=field('host','address').value.trim().toLowerCase();
  const port=Number(field('host','port').value);
  const mismatch=Error('Sprawdź adres i port SSH. Wpis dotyczy innego serwera.');
  const moba=/^ssh-ed25519@(\d+):([^=\s]+)=0x([a-f0-9]{1,64}),0x([a-f0-9]{1,64})$/i.exec(line.trim());
  if(moba){
    if(Number(moba[1])!==port||moba[2].toLowerCase()!==host) throw mismatch;
    // Convert cached public coordinates to the Ed25519 wire encoding used by OpenSSH.
    const wire=new Uint8Array(51);
    wire.set([0,0,0,11]);
    wire.set(new TextEncoder().encode('ssh-ed25519'),4);
    wire[18]=32;
    const y=moba[4].padStart(64,'0').match(/../g).reverse();
    wire.set(y.map(hex=>parseInt(hex,16)),19);
    if(wire[50]&128) throw Error('Niepoprawny wpis Ed25519.');
    wire[50]|=(parseInt(moba[3].slice(-1),16)&1)<<7;
    return {normalized:'ssh-ed25519 '+btoa(String.fromCharCode(...wire)),bytes:wire};
  }
  const parts=line.trim().split(/\s+/);
  const types=['ssh-ed25519','ssh-rsa','ecdsa-sha2-nistp256'];
  if(!types.includes(parts[0])&&types.includes(parts[1])){
    const names=parts.shift();
    const expected=port===22?host:'['+host+']:'+port;
    if(!names.startsWith('|1|')&&!names.toLowerCase().split(',').includes(expected)) throw mismatch;
  }
  const [type,encoded]=parts;
  const invalid=Error('Wklej klucz .pub, wpis known_hosts lub linię Ed25519 z MobaXterm.');
  if(!['ssh-ed25519','ssh-rsa','ecdsa-sha2-nistp256'].includes(type)||!encoded) throw invalid;
  let raw;
  try {raw=atob(encoded);} catch {throw invalid;}
  const bytes=Uint8Array.from(raw,c=>c.charCodeAt(0));
  if(bytes.length<4+type.length+4 || new DataView(bytes.buffer).getUint32(0)!==type.length ||
     raw.slice(4,4+type.length)!==type) throw invalid;
  if(type==='ssh-ed25519'&&(bytes.length!==51||new DataView(bytes.buffer).getUint32(15)!==32)) throw invalid;
  return {normalized:type+' '+btoa(raw),bytes};
}
const keyBox=field('host','host_key');
const isFingerprint=text=>/^sha256-ssh-ed25519@/i.test(text.trim());
let trusted=null;
const defaultTrust=$('trustState').textContent;
function clearTrust(){
  trusted=null;
  $('trustState').textContent=defaultTrust;
}
const endpoint=d=>d.address.trim().toLowerCase()+':'+Number(d.port);
async function firstContact(data){
  if(!data.address.trim()||!data.port) throw Error('Podaj adres i port SSH.');
  if(data.host_key.trim()) throw Error('Masz wpisany klucz. Zweryfikuj go albo wyczyść pole ręcznego klucza.');
  if($('firstContact').disabled)return null;
  clearTrust();
  $('firstContact').disabled=true;
  $('trustState').textContent='Pobieram publiczny klucz hosta…';
  try {
    const address=endpoint(data);
    const result=await api('first-contact',JSON.stringify({address:data.address,port:Number(data.port)}));
    const {bytes,normalized}=publicKey(result.key);
    const digest=new Uint8Array(await crypto.subtle.digest('SHA-256',bytes));
    const shown='SHA256:'+btoa(String.fromCharCode(...digest)).replace(/=+$/,'');
    if(address!==endpoint(Object.fromEntries(new FormData($('host'))))||keyBox.value.trim())return null;
    $('trustAddress').textContent=address;
    $('trustDigest').textContent=shown;
    const dialog=$('acceptHost');
    dialog.returnValue='reject';
    const ok=await new Promise(resolve=>{
      dialog.onclose=()=>resolve(dialog.returnValue==='approve');
      dialog.showModal();
    });
    if(!ok||address!==endpoint(Object.fromEntries(new FormData($('host')))))return null;
    trusted={address,key:normalized};
    $('trustState').textContent='Zaakceptowano dla '+address+' · '+shown;
    return normalized;
  } finally {
    $('firstContact').disabled=false;
    if(!trusted)clearTrust();
  }
}
on($('firstContact'),()=>firstContact(Object.fromEntries(new FormData($('host')))));
on($('rejectHost'),()=>$('acceptHost').close('reject'));
on($('approveHost'),()=>$('acceptHost').close('approve'));
async function keyFor(data){
  if(!data.host_key.trim())return trusted?.address===endpoint(data)?trusted.key:firstContact(data);
  if(!isFingerprint(data.host_key)) return publicKey(data.host_key).normalized;
  const result=await api('verify-host',JSON.stringify({entry:data.host_key,address:data.address,port:Number(data.port)}));
  return result.key;
}
on($('verifyHost'),async()=>{
  const data=Object.fromEntries(new FormData($('host')));
  $('verifyHost').disabled=true;
  $('fingerprint').textContent='Porównuję odcisk z kluczem serwera…';
  try {
    const key=await keyFor(data);
    if(data.host_key===keyBox.value && data.address===field('host','address').value && data.port===field('host','port').value){
      const {bytes}=publicKey(key);
      const digest=new Uint8Array(await crypto.subtle.digest('SHA-256',bytes));
      $('fingerprint').textContent='Odcisk zgodny · SHA256:'+btoa(String.fromCharCode(...digest)).replace(/=+$/,'');
    }
  } catch(err) { $('fingerprint').textContent=err.message; }
  finally { $('verifyHost').disabled=false; }
});
for(const k of ['address','port']) field('host',k).addEventListener('input',()=>keyBox.dispatchEvent(new Event('input')));
keyBox.addEventListener('input',async()=>{
  clearTrust();
  const text=keyBox.value;
  $('fingerprint').textContent='';
  $('verifyHost').hidden=!isFingerprint(text);
  if(isFingerprint(text)){
    $('fingerprint').textContent='Sprawdź odcisk przed zapisem. Przy zapisie panel powtórzy weryfikację.';
    return;
  }
  if(!text.trim())return;
  try {
    const {bytes}=publicKey(text);
    const digest=new Uint8Array(await crypto.subtle.digest('SHA-256',bytes));
    if(text===keyBox.value) $('fingerprint').textContent='Odcisk do porównania: SHA256:'+btoa(String.fromCharCode(...digest)).replace(/=+$/,'');
  } catch(err) { $('fingerprint').textContent=err.message; }
});
on($('copyCommand'),async()=>{
  await navigator.clipboard.writeText(document.querySelector('#keyHelp code').textContent);
  $('copyCommand').textContent='Skopiowano';
});
let candidate='';
function displayVersion(v){
  candidate=v.latest;
  const running=v.image==='unknown'?'bez oznaczenia':v.image.slice(0,10);
  const ready=v.image===v.latest;
  $('versions').textContent='Obraz: '+running+' · Repozytorium VPS: '+v.current.slice(0,10)+' · GitHub: '+candidate.slice(0,10)+
    (ready?' · Wersja aktualna.':v.image==='unknown'?' · Pierwsze wdrożenie oznaczy obraz wersją.':' · Dostępna aktualizacja.');
  $('upgrade').hidden=ready;
}
async function versionRequest(install){
  $('upgrade').hidden=true;
  $('checkVersion').disabled=$('unlock').disabled=$('refresh').disabled=true;
  $('versions').textContent=install?'Budowanie, kopia bazy i kontrola API. Może to potrwać kilka minut…':'Sprawdzam GitHub i VPS…';
  try {
    const data=await api(install?'upgrade':'version',install?candidate:'');
    if(install) await refresh();
    displayVersion(data);
    if(install) $('versions').textContent+=' Odblokuj bazę, aby wznowić zadania.';
  } catch(err) {
    $('versions').textContent=err.message;
  } finally {
    $('checkVersion').disabled=$('unlock').disabled=$('refresh').disabled=false;
  }
}
on($('checkVersion'),()=>versionRequest(false));
on($('upgrade'),async()=>{
  if($('locked').hidden) throw Error('Sprawdź kolejkę, poczekaj na koniec zadań i zablokuj bazę. Następnie sprawdź wersję ponownie.');
  if(confirm('Wdrożyć na VPS wersję '+candidate+'? Serwer na krótko się zatrzyma. Baza pozostanie zablokowana.')) await versionRequest(true);
});
let knownSites=[];
const edits={};
function resetDraft(kind){
  clearTimeout(edits[kind]?.timer);
  edits[kind]={id:crypto.randomUUID(),dirty:false,queue:Promise.resolve()};
  $(kind+'State').textContent='';
}
function valuesFor(kind){
  const values=Object.fromEntries(new FormData($(kind)));
  if(kind==='host')values.install=$('install').textContent;
  else Object.assign(values,{site:String(selected.id),version:String(selected.version),title:selected.home||selected.path});
  return values;
}
function changed(kind){
  const edit=edits[kind];
  edit.dirty=true;
  $(kind+'State').textContent='Niezapisane zmiany';
  clearTimeout(edit.timer);
  edit.timer=setTimeout(()=>saveDraft(kind).catch(()=>{}),750);
}
async function saveDraft(kind){
  const edit=edits[kind];
  clearTimeout(edit.timer);
  const values=valuesFor(kind);
  edit.dirty=false;
  $(kind+'State').textContent='Zapisywanie…';
  edit.queue=edit.queue.catch(()=>{}).then(async()=>{
    await api('save-draft',JSON.stringify({id:edit.id,kind,values}));
    if(edits[kind]===edit&&!edit.dirty)$(kind+'State').textContent='Szkic zapisany · bez aktywacji';
  }).catch(err=>{
    edit.dirty=true;
    $(kind+'State').textContent='Nie zapisano szkicu. '+err.message;
    throw err;
  });
  await edit.queue;
}
async function flushDrafts(){
  for(const kind of ['host','policy']){
    if(edits[kind].dirty)await saveDraft(kind);
    else await edits[kind].queue;
  }
}
async function finishDraft(kind){
  const edit=edits[kind];
  clearTimeout(edit.timer);
  await edit.queue.catch(()=>{});
  try {await api('delete-draft',JSON.stringify({id:edit.id}));}
  catch { $('error').textContent='Zapisano na VPS. Sprawdź, czy trzeba ręcznie usunąć lokalny szkic.';$('error').hidden=false; }
  resetDraft(kind);
}
async function openDraft(d){
  await flushDrafts();
  const kind=d.kind,v=d.values;
  if(kind==='policy'){
    const s=knownSites.find(s=>String(s.id)===v.site);
    if(!s)throw Error('Brak witryny. Odśwież listę witryn. Szkic został zachowany.');
    if(String(s.version)!==v.version&&!confirm('Plan zmienił się na VPS. Otworzyć szkic do porównania? Sprawdź wszystkie pola przed zapisem.'))return;
    await plan(s);
  }else{
    resetDraft(kind);
    $('host').reset();
    $('suggestion').textContent='';
    $('install').textContent=v.install||'';
    $('manualKey').open=!!v.host_key;
    tab('add');
  }
  edits[kind].id=d.id;
  for(const el of $(kind).elements){
    if(!el.name||el.disabled)continue;
    if(el.type==='checkbox') el.checked=v[el.name]==='on';
    else if(el.name!=='recipient'||v.recipient)el.value=v[el.name]??'';
  }
  if(kind==='host')keyBox.dispatchEvent(new Event('input'));
  $(kind+'State').textContent='Otwarty szkic · bez aktywacji';
}
async function listDrafts(){
  const rows=await api('drafts');
  $('draftNav').textContent='Szkice'+(rows.length?' ('+rows.length+')':'');
  table('draftList',['Rodzaj','Nazwa','Stan','Zapisano','Operacje'],rows.map(d=>{
    const v=d.values,buttons=document.createElement('span');
    const edit=document.createElement('button'),remove=document.createElement('button');
    edit.textContent='Dokończ';
    remove.textContent='Usuń';
    on(edit,()=>openDraft(d));
    on(remove,async()=>{
      if(!confirm('Usunąć ten szkic z profilu?'))return;
      await flushDrafts();
      await api('delete-draft',JSON.stringify({id:d.id}));
      if(edits[d.kind].id===d.id){
        resetDraft(d.kind);
        if(d.kind==='host')blankHost();
      }
      await listDrafts();
    });
    buttons.append(edit,remove);
    return [d.kind==='host'?'Serwer':'Plan',v.title||v.client||v.address||'Bez nazwy','Niekompletny',date(d.at),buttons];
  }));
}
function blankHost(){
  $('host').reset();
  $('install').textContent=$('suggestion').textContent='';
  $('manualKey').open=false;
  keyBox.dispatchEvent(new Event('input'));
}
for(const kind of ['host','policy']){
  resetDraft(kind);
  $(kind).addEventListener('input',()=>changed(kind));
}
on($('saveHost'),()=>saveDraft('host'));
on($('savePolicy'),()=>saveDraft('policy'));
on($('newHost'),async()=>{await flushDrafts(); resetDraft('host');blankHost();});
on($('draftNav'),async()=>{await flushDrafts();await listDrafts();});
window.addEventListener('beforeunload',event=>{
  if(Object.values(edits).some(edit=>edit.dirty)){
    event.preventDefault();
    event.returnValue=true;
  }
});
