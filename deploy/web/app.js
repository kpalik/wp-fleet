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
  if (!res.ok && result.error==='API HTTP 404' && /^(manual|history|backups|scan|edit-host|feed-schedule)/.test(action))
    throw Error('Ta funkcja wymaga aktualizacji VPS. Zablokuj bazę, otwórz Aktualizacja WP Fleet na VPS i sprawdź wersję.');
  if(!res.ok&&result.error?.startsWith('manual_'))throw Error(blockText(result.error.slice(7)));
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
  clearTimeout(checkTimer);
  document.querySelectorAll('#workspace section').forEach(s=>s.hidden=s.id!==id);
  document.querySelectorAll('nav button').forEach(b=>b.classList.toggle('active',b.dataset.tab===id));
}
document.querySelectorAll('nav button').forEach(b=>on(b,async()=>{if(b.dataset.tab==='archives')return browseArchives();tab(b.dataset.tab);if(b.dataset.tab==='hosts')await loadHosts(true);if(b.dataset.tab==='wordfence')await feedStatus();if(b.dataset.tab==='history')await historyPage();if(['sites','queue'].includes(b.dataset.tab))await pollUpdates();}));
function table(id, titles, data) {
  const out=$(id).querySelector(':scope > div');
  out.replaceChildren();
  if (!data.length) {out.textContent=id==='sites'?'Brak witryn. Dodaj serwer i odśwież po zakończeniu skanu.':id==='queue'?'Nie ma jeszcze zadań. Skanowanie zobaczysz w Historii. W Witrynach wybierz Szczegóły, aby uruchomić kopię lub włączyć harmonogram.':'Brak wpisów.';return;}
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
  for(const [title,fn] of [['Szczegóły',details],['Edytuj plan',plan]]) {
    const b=document.createElement('button');
    b.textContent=title;
    on(b,()=>fn(site));
    box.append(b);
  }
  return box;
}
let previousIndex,feedTimer,feedSerial=0,scheduleDirty=false;
const feedAuto=field('feedSchedule','autoFeed'),minutesInput=field('feedSchedule','feedMinutes');
$('feedSchedule').addEventListener('input',()=>{
 scheduleDirty=true;
 minutesInput.disabled=!feedAuto.checked;
 $('scheduleNote').textContent='Niezapisane ustawienia';
});
on($('feedSchedule'),async()=>{
 const minutes=feedAuto.checked?Number(minutesInput.value):0;
 if(feedAuto.checked&&(!Number.isInteger(minutes)||minutes<1||minutes>525600))throw Error('Podaj pełne minuty od 1 do 525600.');
 if(minutes&&minutes<60&&!confirm('Tak częste pobieranie może wyczerpać limit Wordfence. Zapisać odstęp '+minutes+' min?'))return;
 $('saveFeedSchedule').disabled=true;
 try{
 await api('feed-schedule',JSON.stringify({minutes}));
 scheduleDirty=false;
 $('scheduleNote').textContent=minutes?'Harmonogram zapisany.':'Automatyczne pobieranie wyłączone.';
 await feedStatus();
 }finally{$('saveFeedSchedule').disabled=false;}
},'submit');
async function feedStatus(){
  clearTimeout(feedTimer);
  const serial=++feedSerial;
  const wf=await api('wordfence');
  if(serial!==feedSerial||$('workspace').hidden)return;
  const result=wf.result;
  const messages={
    pending:'Klucz zapisany. Połączenie nie zostało jeszcze sprawdzone.',
    ok:'Połączenie udane. Pobrano indeks Wordfence.',
    http_429:'Limit zapytań Wordfence (429). Ostatni poprawny indeks pozostaje dostępny.',
    http_401:'Wordfence odrzucił klucz (401). Sprawdź klucz API.',
    http_403:'Wordfence odmówił dostępu (403). Sprawdź uprawnienia klucza.',
    storage:'Nie udało się zapisać indeksu. Sprawdź miejsce na VPS.',
    network:'Nie udało się połączyć z Wordfence. Sprawdź sieć VPS.',
    invalid_feed:'Odpowiedź Wordfence nie zawiera poprawnego indeksu.'
  };
  const supported=Number.isInteger(wf.interval_minutes),cooldown=wf.retry_at>Date.now()/1000;
  $('syncFeed').disabled=(!supported&&!wf.manual_only)||!result||wf.running||cooldown;
  $('saveToken').disabled=(!supported&&!wf.manual_only)||wf.running;
  $('forget').disabled=!result;
  $('feedSchedule').hidden=!supported||!result;
  if(!scheduleDirty){
    feedAuto.checked=wf.interval_minutes>0;
    minutesInput.disabled=!feedAuto.checked;
    minutesInput.value=wf.interval_minutes||360;
  }
  if(!wf.running&&!$('workspace').hidden&&wf.index_at!==previousIndex){
    if(previousIndex!==undefined)await pollUpdates();
    previousIndex=wf.index_at;
  }
  $('feedMode').textContent=supported?(wf.interval_minutes?'Automatycznie co '+wf.interval_minutes+' min · Następna próba '+date(wf.next_check):'Tylko ręcznie. Harmonogram jest wyłączony.')+(cooldown?' Przerwa po przekroczeniu limitu do '+date(wf.retry_at)+'.':''):wf.manual_only?'Tylko ręcznie. Aby ustawić harmonogram, zaktualizuj VPS do 019.':'Zaktualizuj VPS, aby zarządzać pobieraniem danych.';
  $('feed').textContent=wf.running?'Pobieranie danych z Wordfence…':!result?'Brak zapisanego klucza.':
    (messages[result]||'Wynik pobrania · '+result)+(wf.checked?' · '+date(wf.checked):'');
  $('feedData').textContent=!wf.running&&result==='ok'?'Wydania z poprawkami w całym indeksie Wordfence · '+wf.count.toLocaleString('pl-PL')+
    (wf.valid_until?' · Indeks aktywny do '+date(wf.valid_until):' · Indeks nieaktywny. Widoczny jest ostatni wynik.'):'';
  if('index_at' in wf){
    const days=Math.max(0,Math.floor((Date.now()/1000-wf.index_at)/86400));
    $('feedData').textContent=wf.index_at?'Aktywny indeks · '+date(wf.index_at)+' · '+wf.index_count.toLocaleString('pl-PL')+' wydań · wiek w dniach '+days+'. '+(days>=1?'Uwaga, nowszych poprawek może brakować. ':'')+'Pozostaje aktywny do zastąpienia lub usunięcia.':'Brak zapisanego indeksu. Pobierz go raz po odnowieniu limitu, aby umożliwić automatyczne poprawki bezpieczeństwa.';
  }
  if(supported&&!wf.running&&(wf.interval_minutes||cooldown))feedTimer=setTimeout(()=>feedStatus().catch(()=>{}),30000);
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
function currentScan(s){
 const times=s.runtime?.checked;
 return (!s.readiness||s.readiness==='ready')&&!s.runtime?.refresh_failed&&s.state==='active'&&s.host_state==='verified'&&s.last_seen>Date.now()/1000-7200&&
   ['core','plugins','themes'].every(k=>times?.[k]>Date.now()/1000-86400);
}
const critical=c=>typeof c.cvss==='number'&&c.cvss>=9&&c.cvss<=10;
function siteState(s){
 const list=updates(s);
 return list?.some(critical)?'critical':list?.length?'pending':list&&currentScan(s)?'clean':'uncertain';
}
function updateCount(s){
 const list=updates(s),state=siteState(s);
 const button=document.createElement('button');
 button.className='severity '+state;
 button.textContent=({critical:'Krytyczne · '+(list?.filter(critical).length||0)+' z '+list?.length,pending:'Dostępne · '+list?.length,clean:'Aktualna',uncertain:'Brak potwierdzenia'})[state]+(list?.length&&!currentScan(s)?' *':'');
 button.title='Pokaż wersje i daty sprawdzenia';
 on(button,()=>details(s));
 return button;
}
function blockText(reason){
 return ({
   unknown:'Na koncie jest zadanie w stanie unknown. Sprawdź kolejkę i zweryfikuj wynik na hostingu.',
   blocked:'Konto SSH jest zablokowane.',
   metadata_off:'Odczyt WP-CLI jest wyłączony. Wybierz Szczegóły serwera → Edytuj serwer i włącz odczyt metadanych.',
   pending:'Oczekiwanie na wynik skanu. Sprawdź szczegóły serwera.',
   connection:'Nie udało się potwierdzić połączenia SSH. Sprawdź szczegóły serwera.',
   paused:'Obsługa witryny jest wstrzymana.',
   missing:'Witryny nie ma w bieżącym zakresie. Sprawdź jej katalog na serwerze.',
   layout:'Nie rozpoznano rodzaju instalacji. Sprawdź katalog witryny.',
   unconfirmed:'Ostatni skan nie potwierdził metadanych tej witryny. Sprawdź błędy w szczegółach serwera i wybierz Skanuj teraz.',
   stale:'Metadane tej witryny są starsze niż dwie godziny. W szczegółach serwera wybierz Skanuj teraz.',
   version:'Plan lub konfiguracja witryny uległy zmianie. Odśwież witryny i ponów operację.',
   duplicate:'Takie zadanie dla tej witryny już czeka w kolejce lub trwa. Sprawdź jego wynik w Kolejce.',
   profile:'Sprawdź profil kopii i rodzaj instalacji. Dla Bedrock dostępne są kopie i sprawdzanie wersji.'
 })[reason]||'Odśwież dane witryny i sprawdź stan serwera.';
}
on($('siteHost'),async()=>{
 const id=detailSite.host_id;
 await loadHosts(true);
 const h=hostRows.find(h=>h.id===id);
 if(!h)throw Error('Nie odnaleziono serwera.');
 hostID=id;$('rootForm').reset();$('scanNote').textContent='';tab('server');paintHost(h);window.scrollTo(0,0);
});
function renderComponents(s){
 $('siteBlock').textContent=s.readiness&&s.readiness!=='ready'?blockText(s.readiness):'';
 const items=Array.isArray(s.runtime?.components)?s.runtime.components:[];
 const rank=c=>c.available&&c.available!==c.version?(critical(c)?0:1):2;
 const sorted=[...items].sort((a,b)=>rank(a)-rank(b)||String(a.slug).localeCompare(String(b.slug),'pl'));
 const times=s.runtime?.checked;
 $('detailUpdates').textContent=(s.runtime?.refresh_failed?'Ostatnie sprawdzenie po aktualizacji nie powiodło się. Pokazano wcześniejsze dane. ':!currentScan(s)?'Dane niepełne lub starsze. ':'')+
   'Ostatnie sprawdzenie przez WordPress · rdzeń '+date(times?.core)+' · wtyczki '+date(times?.plugins)+' · motywy '+date(times?.themes);
 table('components',['Element','Rodzaj','Zainstalowana','Dostępna','Stan','Wordfence'],sorted.map(c=>{
   const level=rank(c),tag=document.createElement('span');
   const recent=currentScan(s);
   tag.className='severity '+(level===0?'critical':level===1?'pending':recent?'clean':'uncertain');
   tag.textContent=level===0?'Krytyczna':level===1?'Do aktualizacji':recent?'Bez zmian':'Brak potwierdzenia';
   return [c.type==='core'?'WordPress':c.slug,({core:'Rdzeń',plugin:'Wtyczka',theme:'Motyw'})[c.type]||c.type,c.version,level===2?'—':c.available,tag,
     level<2&&typeof c.cvss==='number'?['CVSS '+c.cvss.toFixed(1),c.cve].filter(Boolean).join(' · '):'—'];
 }));
 if(!items.length)$('components').querySelector('div').textContent='Brak danych. Wybierz Sprawdź aktualizacje.';
}
function paintSites(sites){
 knownSites=sites;
 const states=sites.map(siteState);
 const dot=$('updateDot'),critical=states.includes('critical');
 dot.hidden=!critical&&!states.includes('pending');
 dot.className=critical?'critical':'pending';
 dot.title=critical?'Są aktualizacje krytyczne':'Są dostępne aktualizacje';
 dot.setAttribute('aria-label',dot.title);
 table('sites',['Witryna','WP','PHP WWW','PHP CLI','Kopia','Automat WP','Aktualizacje','Operacje'],sites.map(s=>[
   s.home||s.path,s.wp_version,s.runtime?.php_web?.version,s.runtime?.php_cli,s.backup?s.backup_hours+' h':'—',
   s.layout==='bedrock'?'Bedrock':s.update?'Tak':'—',updateCount(s),actions(s)]));
 $('sites').querySelectorAll('tr:not(:first-child)').forEach((row,i)=>row.className=states[i]);
 if(!$('details').hidden&&detailSite&&!$('checkSite').disabled){
    const current=sites.find(s=>s.id===detailSite.id);
    if(current){detailSite=current;renderComponents(current);}
 }
}
function paintQueue(rows){
 table('queue',['ID','Źródło','Ścieżka','Operacja','Stan','Termin','Wynik','Archiwum'],rows.map(j=>[
   j.id,originLabel(j.actor),j.path,kindNames[j.action]||j.action,j.status,date(j.due),j.code?.endsWith('_refresh_failed')?j.code+' · Nie udało się odświeżyć wersji':j.code,j.object]));
}
let pollPending=false,siteRevision=0;
async function pollUpdates(){
 if(pollPending||document.hidden||$('workspace').hidden)return;
 const rev=siteRevision;
 pollPending=true;
 try{
   const sites=await api('sites');
   if(rev!==siteRevision||$('workspace').hidden)return;
   if(JSON.stringify(sites)!==JSON.stringify(knownSites))paintSites(sites);
   if(!$('queue').hidden){
     const rows=await api('queue');
     if(rev===siteRevision&&!$('workspace').hidden)paintQueue(rows);
   }
 }catch{/* Explicit refresh reports connection errors. */}
 finally{pollPending=false;}
}
setInterval(()=>{if(!$('queue').hidden)pollUpdates();},4000);
setInterval(pollUpdates,30000);
document.addEventListener('visibilitychange',pollUpdates);
function updateText(s){
  const rows=updates(s), t=s.runtime?.checked;
  return ['Dostępne aktualizacje · skan '+date(s.last_seen),
    ...(!rows?['Brak danych o komponentach.']:rows.length?rows.map(c=>[c.type==='core'?'WordPress':(c.type==='theme'?'Motyw ':'Wtyczka ')+c.slug,'· z wersji',c.version,'do',c.available].join(' ')):['WordPress nie zgłosił aktualizacji w tym odczycie.']),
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
  siteRevision++;
  const session=await api('session');
  $('signin').hidden=true;
  $('maintenance').hidden=false;
  $('upgrade').hidden=!candidate;
  $('upgrade').textContent=session.locked?'Zaktualizuj serwer':'Zablokuj i zaktualizuj';
  $('refresh').hidden=false;
  $('lock').hidden=$('workspace').hidden=session.locked;
  $('locked').hidden=!session.locked;
  $('status').textContent=session.locked?'Baza zablokowana':'Sesja do '+new Date(session.expires).toLocaleString('pl-PL');
  if (session.locked) {
    document.querySelectorAll('form').forEach(f=>f.reset());
    document.querySelectorAll('pre:not(#exportKey):not(#encryptKey),section>div:not(.tools),#siteBlock,#choices,#detailTitle,#detailPath,#checkResult,#feed,#site,#suggestion').forEach(e=>e.replaceChildren());
    $('fingerprint').textContent='';
    $('verifyHost').hidden=true;
    clearTrust();
    resetArchives();
    knownSites=[];hostRows=[];hostID=0;hostSeq++;resetConfig();
    for(const id of ['hostConfig','hostIssues','hostTitle','hostResult','scanNote'])$(id).replaceChildren();
    setInstall('');
    clearTimeout(feedTimer);
    feedSerial++;scheduleDirty=false;$('scheduleNote').textContent=$('feedMode').textContent='';
    ageDefault='';
    $('ageState').textContent=$('feedData').textContent='';
    historySerial++;appliedFilters=null;cursors=[0];nextCursor=0;
    $('components').querySelector('div').replaceChildren();
    previousIndex=undefined;
    $('updateDot').hidden=true;
    choicesFor('Host',[]);choicesFor('Site',[]);
    $('historyCount').textContent=$('pageNo').textContent='';
    $('receipt').textContent='';
    for(const kind of ['host','policy','config']) resetDraft(kind);
    selected=detailSite=null;
    tab('sites');
    return;
  }
  const sites=await api('sites');
  paintSites(sites);
  await listDrafts();
  await loadHosts();
  if(!$('history').hidden)await historyPage('current');
  if(!$('archives').hidden)await archivePage();
  paintQueue(await api('queue'));
  await feedStatus();
}
let hostID=0,hostRows=[],hostSeq=0;
function issueText({path,reason}){
 const hints={cd:'Nie można wejść do katalogu. Sprawdź ścieżkę i uprawnienia konta SSH.',physical:'Ścieżka prowadzi przez dowiązanie. Wklej wynik pwd -P.',find:'Nie udało się przeszukać katalogu. Sprawdź dostęp do podkatalogów, polecenie find i rozmiar drzewa.',ssh:'Nie udało się wykonać polecenia przez SSH. Sprawdź port, login i klucze.',connection:'Nie udało się przygotować połączenia. Sprawdź adres DNS i dostępność hosta.',wp_missing:'Nie znaleziono WP-CLI. Sprawdź polecenie i ścieżkę w sesji SSH.',php_missing:'Nie znaleziono PHP CLI. Sprawdź ścieżkę do PHP.',limit:'Osiągnięto limit 250 witryn.',more:'Pokazano pierwszych 12 problemów.',save:'Nie udało się zapisać inwentaryzacji w bazie.',metadata:'Błąd odczytu danych witryny.','bad launcher':'Nieobsługiwane polecenie PHP lub WP-CLI. Użyj pełnych ścieżek.','profile required':'Sprawdź rodzaj instalacji oraz ustawienia WP-CLI.','version unavailable':'WP-CLI nie zwróciło wersji rdzenia.'};
 const fieldName={home:'adres witryny (home)',siteurl:'adres WordPressa (siteurl)',blogname:'nazwa strony',admin_email:'e-mail administracyjny',admins:'lista administratorów'}[reason.replace(/^(wp|json)_/,'')];
 return [path,hints[reason]||(fieldName?(reason.startsWith('json_')?'WP-CLI zwróciło niepoprawny JSON':'Błąd wykonania WP-CLI')+' · '+fieldName+'. Sprawdź PHP i dostęp WordPressa do bazy.':reason)].filter(Boolean).join(' — ');
}
function issueList(issues,partial){
 const box=document.createElement('ul');
 for(const item of issues||[]){const li=document.createElement('li');li.textContent=issueText(item);box.append(li);}
 if(!box.children.length&&partial)box.textContent='Brak szczegółów starszego skanu. Uruchom skan ponownie.';
 return box;
}
function historyInfo(e){
 const box=document.createElement('span');
 box.textContent=[e.code,e.changes,e.bytes?e.bytes.toLocaleString('pl-PL')+' B':''].filter(Boolean).join(' · ');
 if(e.code==='precheck_failed')box.append(document.createElement('br'),'Test HTTPS przed kopią nie powiódł się. Nie rozpoczęto zmian.'+(e.log?'':' Starsza wersja nie zapisała przyczyny. Sprawdź przekierowania, certyfikat i tekst w źródle strony.'));
 if(e.log){
 const details=document.createElement('details'),summary=document.createElement('summary'),pre=document.createElement('pre');
 summary.textContent='Dziennik zadania #'+e.job;
 pre.className='jobLog';pre.textContent=e.log;
 details.append(summary,pre);box.append(details);
 }
 if(e.issues?.length||e.code?.endsWith('_partial'))box.append(issueList(e.issues,true));
 return box;
}
const scanLabel=h=>h.scanning?'Skan trwa':({pending:'Oczekuje',ok:'Zakończony',partial:'Częściowy',error:'Błąd'})[h.result]||'—';
function paintHost(h){
 $('editHost').disabled=h.state==='blocked';
 $('hostTitle').textContent=h.login+'@'+h.address+':'+h.port;
 $('hostResult').textContent=scanLabel(h)+' · Ostatnie sprawdzenie '+date(h.checked_at)+(h.result==='pending'||h.scanning?' · Wynik pojawi się automatycznie.':' · Kolejny skan '+date(h.next_check));
 $('hostIssues').replaceChildren(issueList(h.result==='pending'?[]:h.issues,['partial','error'].includes(h.result)));
 $('hostConfig').replaceChildren();
 for(const [key,value] of [['Klient',h.client],['Stan konta',h.state],['Tożsamość SSH',h.identity],['Klucz hosta',h.host_key],['PHP i WP-CLI',h.argv?.join(' ')],['Odczyt metadanych',h.read_metadata?'Tak':'Nie'],['Katalogi skanowania',h.roots.join('\n')]]){
 const term=document.createElement('dt'),desc=document.createElement('dd');term.textContent=key;desc.textContent=value||'—';$('hostConfig').append(term,desc);
 }
 $('scanNow').disabled=$('addRoot').disabled=!!h.scanning||h.state==='blocked';
 const sites=knownSites.filter(s=>s.host_id===h.id);
 table('server',['Witryna','Katalog','Typ','Stan'],sites.map(s=>[s.home||'—',s.path,s.layout,s.state]));
}
async function loadHosts(withSites=false){
 const seq=++hostSeq;
 const hosts=await api('hosts');
 const sites=withSites?await api('sites'):null;
 if(seq!==hostSeq||$('workspace').hidden)return;
 if(sites)paintSites(sites);
 hostRows=hosts;
 choicesFor('Host',hosts.map(h=>[h.id,h.address+' · '+h.login]));
 siteOptions();
 table('hosts',['Serwer','Login','Stan konta','Skan','Sprawdzono',''],hosts.map(h=>{
 const b=document.createElement('button');b.textContent='Szczegóły';
 on(b,()=>{if(hostID!==h.id){$('rootForm').reset();$('scanNote').textContent='';}hostID=h.id;tab('server');paintHost(h);});
 return [h.address+':'+h.port,h.login,h.state,scanLabel(h),date(h.checked_at),b];
 }));
 if(hostRows.every(h=>!h.scanning&&h.result!=='pending'))$('scanNote').textContent='';
 const current=hosts.find(h=>h.id===hostID);
 if(current&&!$('server').hidden)paintHost(current);
}
on($('backHosts'),()=>{tab('hosts');return loadHosts();});
setInterval(()=>{
 if(document.hidden||$('workspace').hidden||$('server').hidden&&$('hosts').hidden)return;
 if(hostRows.some(h=>h.scanning||h.result==='pending'||h.next_check&&h.next_check<=Date.now()/1000))
 loadHosts(true).catch(()=>{$('scanNote').textContent='Nie udało się pobrać wyniku. Odśwież widok.';});
},4000);
async function requestScan(root){
 const id=hostID;
 $('scanNow').disabled=$('addRoot').disabled=true;
 try{
 await api('scan',JSON.stringify({id,root}));
 if(id!==hostID)return;
 if(root)$('rootForm').reset();
 $('scanNote').textContent=(root?'Zapisano katalog. ':'')+'Zlecono skan. Trwające zadania mogą opóźnić start.';
 await loadHosts(true);
 }catch(e){
 if(id===hostID)$('scanNow').disabled=$('addRoot').disabled=false;
 if(e.message==='API HTTP 400')throw Error('Podaj pełną ścieżkę z pwd -P, bez gwiazdek, ~ ani ..');
 if(e.message==='API HTTP 409')throw Error('Sprawdź, czy skan już trwa, stan hosta, zadania unknown i limit 12 katalogów.');
 throw e;
 }
}
on($('scanNow'),()=>requestScan(''));
on($('rootForm'),()=>{
 const root=field('rootForm','extraRoot').value.trim().replace(/\/+$/,'');
 if(!root.startsWith('/')||root.includes('|'))throw Error('Podaj jeden pełny katalog z pwd -P.');
 return requestScan(root);
},'submit');
let editingHost=null, directoryID=0;
function resetConfig(){
 editingHost=null;
 $('config').reset();
 $('directoryRows').replaceChildren();
 $('configAccount').textContent='';
}
function directoryValues(){
 return [...$('directoryRows').querySelectorAll('input')].map(el=>el.value);
}
function directoryButtons(){
 const rows=$('directoryRows').children;
 $('moreDirectory').disabled=rows.length>=12;
 for(const row of rows)row.querySelector('.removeDirectory').disabled=rows.length===1;
}
function addDirectory(value){
 const row=document.createElement('div'),label=document.createElement('label'),input=document.createElement('input'),remove=document.createElement('button');
 input.required=true;input.id='directory'+(++directoryID);input.value=value;
 input.placeholder='/home/login/public_html';input.spellcheck=false;
 label.append('Katalog',input);
 remove.type='button';remove.className='secondary removeDirectory';remove.textContent='Usuń';
 remove.addEventListener('click',()=>{row.remove();directoryButtons();changed('config');});
 row.append(label,remove);
 $('directoryRows').append(row);
 addTip(input,'Katalog skanowania','Wklej jedną ścieżkę z pwd -P. Dla Bedrock wskaż katalog projektu. Przycisk Usuń wyklucza ten wpis z przyszłych skanów po zapisaniu formularza.');
 const issue=editingHost.issues?.find(i=>i.path===value);
 if(issue){
 const note=document.createElement('p');note.textContent='Ostatni skan · '+issueText(issue);
 row.append(note);
 }
 directoryButtons();
 return input;
}
function returnToHost(){
 const h=hostRows.find(item=>item.id===hostID);
 tab(h?'server':'hosts');
 if(h)paintHost(h);
 window.scrollTo(0,0);
}
async function configureHost(h,v=null){
 if(!h)throw Error('Nie znaleziono konta. Odśwież listę serwerów.');
 if(!h.config_version)throw Error('Edycja wymaga aktualizacji WP Fleet na VPS do wersji 019.');
 await flushDrafts();
 resetDraft('config');resetConfig();
 editingHost=h;
 hostID=h.id;
 $('configAccount').textContent=h.login+'@'+h.address+':'+h.port+' · Adres, port, login i klucze SSH są przypisane do konta. Dla innego konta dodaj osobny serwer.';
 field('config','editClient').value=h.client;
 field('config','editArgv').value=h.argv.join(' ');
 field('config','editMetadata').checked=!!h.read_metadata;
 for(const dir of v?JSON.parse(v.directories):h.roots)addDirectory(dir);
 tab('editServer');window.scrollTo(0,0);
}
on($('editHost'),()=>configureHost(hostRows.find(h=>h.id===hostID)));
on($('cancelConfig'),async()=>{await flushDrafts();returnToHost();await loadHosts(true);});
on($('saveConfig'),()=>saveDraft('config'));
on($('moreDirectory'),()=>{addDirectory('').focus();changed('config');});
on($('config'),async()=>{
 const h=editingHost;
 if(!h)return;
 const roots=directoryValues().map(v=>v.trim().replace(/\/+$/,''));
 if(!roots.length||roots.length>12||new Set(roots).size!==roots.length||roots.some(p=>!p.startsWith('/')||p.includes('//')||p.split('/').some(v=>v==='.'||v==='..')||/[*?\[\]]/.test(p)||new TextEncoder().encode(p).length>=1024))
 throw Error('Podaj od 1 do 12 różnych pełnych ścieżek z pwd -P, każdą w oddzielnym polu.');
 const data={id:h.id,config_version:h.config_version,client:field('config','editClient').value.trim(),roots,argv:field('config','editArgv').value.trim().split(/\s+/),read_metadata:field('config','editMetadata').checked};
 const removed=h.roots.filter(p=>!roots.includes(p));
 const warnings=[];
 if(removed.length)warnings.push('Z listy katalogów znikną następujące wpisy\n'+removed.join('\n'));
 if(!data.read_metadata&&h.read_metadata)warnings.push('Zadania kopii i aktualizacji zostaną wstrzymane.');
 if(data.read_metadata&&(!h.read_metadata||roots.some(p=>!h.roots.includes(p))||data.argv.join(' ')!==h.argv.join(' ')))warnings.push('WP-CLI może uruchomić kod instalacji we wszystkich wskazanych katalogach. Potwierdź, że im ufasz.');
 if(warnings.length&&!confirm(warnings.join('\n\n')+'\n\nZapisać ustawienia i przeskanować konto '+h.login+'@'+h.address+'?'))return;
 $('submitConfig').disabled=true;
 try{
 await saveDraft('config');
 if(editingHost!==h)return;
 const controls=[...$('config').elements].filter(el=>!el.disabled);
 controls.forEach(el=>el.disabled=true);
 try{await api('edit-host',JSON.stringify(data));}
 catch(e){
 if(e.message==='API HTTP 400')throw Error('Sprawdź etykietę klienta (do 100 bajtów) i polecenie WP-CLI. Podaj wp lub pełną ścieżkę, opcjonalnie po ścieżce do PHP.');
 if(e.message==='API HTTP 409')throw Error('Zachowano szkic. Konfiguracja zmieniła się, trwa skan lub zadanie albo konto jest zablokowane. Wróć do szczegółów i sprawdź stan.');
 throw e;
 }finally{controls.forEach(el=>el.disabled=false);}
 if(editingHost!==h)return;
 await finishDraft('config');
 resetConfig();
 $('rootForm').reset();
 tab('server');
 $('scanNote').textContent='Zapisano ustawienia. Zlecono ponowny skan.';
 await loadHosts(true);await listDrafts();window.scrollTo(0,0);
 }finally{$('submitConfig').disabled=false;}
},'submit');
on($('signin'),async()=>{code=field('signin','code').value.trim();$('signin').reset();await refresh();},'submit');
on($('refresh'),async()=>{
  await refresh();
  if(!$('details').hidden&&!$('checkSite').disabled){
    const current=knownSites.find(s=>s.id===detailSite?.id);
    if(current)await details(current);
  }
});
for(const id of ['unlock','lock']) on($(id),async()=>{if(id==='lock'){try{await flushDrafts();}catch{if(!confirm('Nie udało się zapisać szkicu. Zablokować mimo to?'))return;}}await api(id);await refresh();});
on($('token'),async()=>{
  const token=field('token','token').value.trim();
  if(!token)throw Error('Podaj klucz API.');
  await api('set-key',token);
  $('token').reset();scheduleDirty=false;$('scheduleNote').textContent='';
  $('feed').textContent='Zapisano klucz. Połączenie nie zostało jeszcze sprawdzone.';
  await feedStatus();
},'submit');
on($('forget'),async()=>{if(confirm('Usunąć klucz i zapisany indeks Wordfence? Automatyczne poprawki wymagające indeksu zostaną wstrzymane.')){await api('forget');scheduleDirty=false;$('scheduleNote').textContent='';await refresh();}});
on($('hint'),async()=>{
  const data=await api('suggest',field('host','address').value);
  field('host','port').value=data.port;
  keyBox.dispatchEvent(new Event('input'));
  field('host','argv').value=(data.argv||['wp']).join(' ');
  $('suggestion').textContent=data.scan?.length?'Przykładowy układ: '+data.scan.join(' · ')+' — w polu katalogów wpisz pełną ścieżkę z pwd -P.':'';
  changed('host');
});
function setInstall(command,done=false){
 $('install').textContent=command.replace(/^Na koncie hostingu wykonaj poniższą komendę\.\n/,'');
 $('keyStep').hidden=!command;
 $('installed').disabled=done;
 $('keyNote').textContent=done?'Potwierdzono wykonanie. Dokończ dodawanie serwera.':'';
}
field('host','identity').addEventListener('input',()=>setInstall(''));
for(const k of ['address','port','login'])field('host',k).addEventListener('input',()=>{
 if($('installed').disabled)setInstall($('install').textContent);
});
on($('gen'),async()=>{
 if(field('host','identity').value&&!confirm('Zastąpić tożsamość w tym formularzu nowym kluczem? Będzie trzeba wykonać nową komendę.'))return;
 const edit=edits.host;
 $('gen').disabled=true;
 try{
 const data=await api('generate');
 if(edit!==edits.host)return;
 field('host','identity').value=data.ref;
 setInstall(data.install);
 await saveDraft('host');
 }finally{$('gen').disabled=false;}
});
on($('copyInstall'),async()=>{
 try{await navigator.clipboard.writeText($('install').textContent);$('keyNote').textContent='Skopiowano komendę do schowka.';}
 catch{window.getSelection().selectAllChildren($('install'));$('keyNote').textContent='Schowek niedostępny. Naciśnij Ctrl+C lub ⌘C.';}
});
on($('installed'),async()=>{
 $('installed').disabled=true;
 try{await saveDraft('host');}
 catch(e){$('installed').disabled=false;throw e;}
 $('keyNote').textContent='Zapisano potwierdzenie i dane w Szkicach. Możesz wrócić przez Szkice → Dokończ. Test SSH nastąpi po dodaniu serwera.';
 await listDrafts();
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
    if(err.message==='API HTTP 409') throw Error('Konflikt zapisu. Jeśli konto już istnieje, wybierz Serwery → Szczegóły → Edytuj serwer. Sprawdź też tożsamość SSH.');
    throw err;
  }
  await finishDraft('host');
  $('host').reset();
  clearTrust();
  $('verifyHost').hidden=true;
  $('fingerprint').textContent='';
  setInstall('');$('suggestion').textContent='';
  tab('hosts');
  await refresh();
},'submit');
let cursors=[0],appliedFilters=null,historySerial=0;
const originLabel=a=>({operator:'Operator',scheduler:'Harmonogram'})[a]||a;
const kindNames={backup:'Kopia',update:'Aktualizacja',inventory:'Sprawdzenie wersji',discover:'Skan',monitor:'Dodanie serwera',edit_host:'Edycja serwera',wordfence:'Wordfence',feed_schedule:'Harmonogram Wordfence',automation:'Plan',ssh_identity:'Klucz SSH',connect:'Połączenie',restore:'Odtworzenie',verify:'Weryfikacja'};
const stepNames={...kindNames,queued:'Zlecenie',finish:'Koniec',expire:'Wygaśnięcie',schema:'Schemat bazy',translations:'Tłumaczenia',policy:'Zmiana zasad',profile:'Zmiana profilu',interval:'Zmiana odstępu'};
const filterEl=k=>field('filters','hist'+k);
function choicesFor(name,options){
 const input=filterEl(name),previous=input.value;
 input.replaceChildren(new Option('Wszystkie',''),...options.map(([id,text])=>new Option(text,id)));
 if([...input.options].some(o=>o.value===previous))input.value=previous;
}
function siteOptions(){
 const id=Number(filterEl('Host').value);
 choicesFor('Site',knownSites.filter(s=>!id||s.host_id===id).map(s=>[s.id,s.home||s.host+' '+s.path]));
}
function filterValues(){
 const a=filterEl('From').value,b=filterEl('Until').value;
 if(a&&b&&b<a)throw Error('Data końcowa musi przypadać w dniu rozpoczęcia lub później.');
 const seconds=(value,offset)=>{if(!value)return 0;const [y,m,d]=value.split('-').map(Number);return Math.max(0,Math.floor(new Date(y,m-1,d+offset).getTime()/1000));};
 return {from:seconds(a,0),until:seconds(b,1),host:filterEl('Host').value||0,site:filterEl('Site').value||0,kind:filterEl('Kind').value,step:filterEl('Step').value};
}
let nextCursor=0;
async function historyPage(move='first'){
 const filters=move==='first'||!appliedFilters?filterValues():appliedFilters;
 const stack=move==='first'?[0]:move==='next'?[...cursors,nextCursor]:move==='prev'?cursors.slice(0,-1):cursors;
 if(!stack.length||move==='next'&&!nextCursor)return;
 const seq=++historySerial;
 const query=new URLSearchParams({before:stack.at(-1),...filters});
 const page=await api('history-page?'+query);
 if(seq!==historySerial||$('workspace').hidden)return;
 const rows=page.rows;
 if(move==='next'||move==='prev')$('history').scrollIntoView();
 appliedFilters=filters;cursors=stack;
 nextCursor=page.more?rows.at(-1).id:0;
 $('older').disabled=!nextCursor;
 $('newer').disabled=cursors.length===1;
 $('pageNo').textContent='Strona '+cursors.length;
 const first=(cursors.length-1)*30+1;
 $('historyCount').textContent=rows.length?'Zdarzenia '+first+'–'+(first+rows.length-1):'Brak zdarzeń dla wybranych filtrów.';
 table('history',['Czas','Zdarzenie','Źródło','Serwer / witryna','Etap','Wynik','Szczegóły'],rows.map(e=>[
   date(e.at),(e.job?'#'+e.job+' ':'')+(kindNames[e.action||e.step]||e.action||e.step),originLabel(e.actor),[e.host,e.home||e.path].filter(Boolean).join(' · ')||'—',
   stepNames[e.step]||e.step,e.result,historyInfo(e)
 ]));
}
choicesFor('Kind',Object.entries(kindNames));
choicesFor('Step',Object.entries(stepNames));
filterEl('Host').addEventListener('change',siteOptions);
on($('filters'),()=>historyPage(),'submit');
on($('clearFilters'),async()=>{$('filters').reset();siteOptions();await historyPage();});
on($('older'),()=>historyPage('next'));
on($('newer'),()=>historyPage('prev'));
function validateSettings(data,update){
  if(!/^age1[a-z0-9]{58}$/.test(data.recipient))throw Error('Wygeneruj klucz do kopii lub wklej klucz publiczny age1… Możesz zachować niekompletny formularz jako szkic.');
  if(!update)return;
  let url;
  try{url=new URL(data.health);}catch{}
  if(!url||url.protocol!=='https:'||url.port||url.username||url.password)throw Error('Wklej pełny adres publicznej strony, np. https://sklep.example/ bez loginu i numeru portu.');
  if(!data.marker.trim())throw Error('Wpisz tekst obecny na działającej stronie. Skopiuj np. stały fragment jej stopki z kodu HTML.');
  if(data.selection!=='exclude'&&!data.approved.length)throw Error('Zaznacz przynajmniej jeden element do aktualizacji.');
  if(data.approved.length>100)throw Error('Wybierz maksymalnie 100 elementów.');
  if(data.approved.some(c=>!/^(core|translations|(plugin|theme):[a-z0-9][a-z0-9_-]{0,99})$/.test(c)))throw Error('Sprawdź ręcznie wpisane identyfikatory w części „Co wolno aktualizować?”. Możesz skorzystać z pól wyboru.');
}
for(const action of ['backup','update']) {
  const button=$(action+'Now');
  on(button,async()=>{
    const f=k=>field('policy',k).value.trim();
    const update=action==='update';
    const data={site_id:selected.id,version:selected.version,request_id:crypto.randomUUID(),action,profile:f('profile'),recipient:f('recipient')};
    if(update){
      data.selection=f('selection');
      data.health=f('health');
      data.marker=f('marker');
      data.approved=f('approved').split(',').map(s=>s.trim()).filter(Boolean);
    }
    validateSettings(data,update);
    const task=update?scopeSummary(data)+' z pełną kopią przed zmianą':'Kopia ('+data.profile+')';
    encodeScope(data);
    if(!confirm(task+' dla '+selected.host+' '+selected.path+'? Kopia obejmuje wszystkie tabele bazy. To rzeczywista operacja.'))return;
    button.disabled=true;
    try {
      const job=await api('manual',JSON.stringify(data));
      $('receipt').textContent='Przyjęto zadanie #'+job.id+'.';
      tab('queue');
      await refresh();
    }catch(err){
      if(err.message==='API HTTP 409')throw Error('VPS nie podał powodu odmowy. Zaktualizuj serwer do 019 i ponów skan.');
      if(err.message==='API HTTP 400')throw Error('Sprawdź publiczny klucz age, adres HTTPS i listę komponentów.');
      throw err;
    }finally{button.disabled=false;}
  });
}
let detailSite,checkTimer;
const profileLabels={auto:'Automatycznie według rodzaju witryny',full:'Wszystkie pliki i baza',content:'Katalog wp-content i baza',uploads:'Przesłane media i baza','media-themes':'Media, motywy i baza',bedrock:'Bedrock · media i baza'};
function scopeSummary(data){
 return data.selection==='exclude'?'Wszystkie obecne i przyszłe elementy'+(data.approved.length?' poza '+data.approved.join(', '):' bez wyjątków'):'Tylko '+data.approved.join(', ');
}
function encodeScope(data){
 if(data.selection==='exclude'){data.excluded=data.approved;data.approved=[];}
}
let currentMode,lists;
field('policy','selection').addEventListener('input',()=>{
 const f=field('policy','approved');
 lists[currentMode]=f.value;
 currentMode=field('policy','selection').value;
 f.value=lists[currentMode]||'';
 syncChoices();
});
function syncChoices(){
 const exclude=currentMode==='exclude';
 $('scopeHint').className=exclude?'exceptions':'';
 $('scopeHint').textContent=exclude?'Zaznaczone elementy pomijamy razem z ich tłumaczeniami. Pusta lista oznacza aktualizację wszystkiego, także nowo dodanych wtyczek i motywów.':'Aktualizujemy tylko zaznaczone elementy. Nowe wtyczki i motywy wymagają dopisania. Opcja tłumaczeń obejmuje wszystkie pakiety językowe.';
 $('bulkLabel').textContent=exclude?'Pomiń wszystkie widoczne':'Zaznacz wszystkie widoczne';
 $('listLabel').textContent=(exclude?'Wyjątki':'Dozwolone elementy')+' oddzielone przecinkiem';
 const approved=field('policy','approved').value.split(',').map(v=>v.trim()).filter(Boolean);
 const inputs=[...$('choices').querySelectorAll('input')];
 for(const input of inputs)input.checked=approved.includes(input.dataset.component);
 const n=inputs.filter(el=>el.checked).length;
 $('selectAll').checked=n>0&&n===inputs.length;
 $('selectAll').indeterminate=n>0&&n<inputs.length;
 $('selectedCount').textContent=n+' / '+inputs.length;
 if(approved.some(name=>!inputs.some(el=>el.dataset.component===name)))$('manualComponents').open=true;
}
$('selectAll').addEventListener('input',()=>{
 const f=field('policy','approved'),ids=new Set(f.value.split(',').map(s=>s.trim()).filter(Boolean));
 for(const el of $('choices').querySelectorAll('input')){
 if($('selectAll').checked)ids.add(el.dataset.component);else ids.delete(el.dataset.component);
 }
 f.value=[...ids].join(', ');
 syncChoices();
});
field('policy','approved').addEventListener('input',syncChoices);
function componentChoices(s){
 currentMode=field('policy','selection').value;lists={};
 const items=new Map([['core','WordPress · rdzeń i schemat bazy']]);
 for(const c of s.runtime?.components||[]){
   const id=c.type+':'+c.slug;
   if(/^(plugin|theme):[a-z0-9][a-z0-9_-]{0,99}$/.test(id))
     items.set(id,(c.type==='plugin'?'Wtyczka':'Motyw')+' · '+c.slug+' '+c.version+(c.available&&c.available!==c.version?' · dostępna '+c.available:''));
 }
 items.set('translations','Tłumaczenia');
 $('choices').replaceChildren();
 $('manualComponents').open=false;
 for(const [id,title] of items){
   const label=document.createElement('label'),input=document.createElement('input');
   input.type='checkbox';input.dataset.component=id;
   input.addEventListener('input',()=>{
     const f=field('policy','approved');
     const selected=new Set(f.value.split(',').map(v=>v.trim()).filter(Boolean));
     if(input.checked)selected.add(id);else selected.delete(id);
     f.value=[...selected].join(', ');syncChoices();
   });
   label.append(input,' '+title);
   $('choices').append(label);
   addTip(input,title,id==='translations'?guides.approved[1]:'W trybie wyjątków zaznaczenie blokuje ten element, w trybie „Tylko zaznaczone” zezwala na jego aktualizację ('+id+'). Samo zaznaczenie niczego nie instaluje.');
 }
 syncChoices();
}
async function details(s){
 let d;
 try{d=await api('details?id='+s.id);}
 catch(e){if(e.message==='API HTTP 409'||e.message==='API HTTP 404')throw Error('Brak metadanych. Sprawdź zgodę na WP-CLI i wynik skanu w zakładce Serwery.');throw e;}
 detailSite=s;
 $('detailTitle').textContent=d.title||s.home||s.path;
 $('detailPath').textContent=[s.home,s.host,s.path,s.layout].filter(Boolean).join(' · ');
 $('detailUpdate').hidden=s.layout!=='classic';
 $('detailInfo').textContent=[d.admin_email,'','Administratorzy',
   ...(d.admins||[]).map(u=>u.user_login+'   '+u.user_email)].join('\n');
 renderComponents(s);
 $('checkResult').textContent='';
 $('checkSite').disabled=false;
 tab('details');
 window.scrollTo(0,0);
}
on($('backSites'),async()=>{tab('sites');await pollUpdates();});
on($('backPlan'),()=>details(selected));
on($('detailPlan'),()=>plan(detailSite));
on($('detailBackup'),()=>plan(detailSite,'backup'));
on($('detailUpdate'),()=>plan(detailSite,'update'));
on($('checkSite'),async()=>{
 const site=detailSite;
 $('checkSite').disabled=true;
 try{
   const job=await api('manual',JSON.stringify({site_id:site.id,version:site.version,request_id:crypto.randomUUID(),action:'inventory'}));
   if(site!==detailSite||$('details').hidden)return;
   $('checkResult').textContent='Zadanie #'+job.id+' · sprawdzam w WordPressie. Bez instalacji i bez Wordfence.';
   async function poll(){
     if(site!==detailSite||$('details').hidden)return;
     try{
       const row=(await api('queue')).find(j=>j.id===job.id);
       if(site!==detailSite||$('details').hidden)return;
       if(row&&['queued','running'].includes(row.status)){checkTimer=setTimeout(poll,3000);return;}
       if(row?.status==='ok'){
         await refresh();
         const current=knownSites.find(s=>s.id===site.id);
         if(!current||site!==detailSite||$('details').hidden)return;
         await details(current);
         $('checkResult').textContent='Sprawdzono aktualizacje. Nie instalowano zmian.';
       }else{
         $('checkResult').textContent='Sprawdź zadanie #'+job.id+' w kolejce. Pokazujemy poprzednie dane.';
       }
     }catch{$('checkResult').textContent='Sprawdź wynik zadania #'+job.id+' w kolejce.';}
     $('checkSite').disabled=false;
   }
   checkTimer=setTimeout(poll,1500);
 }catch(e){
   $('checkSite').disabled=false;
   if(e.message==='API HTTP 400')throw Error('Sprawdzanie wymaga aktualizacji VPS do 015.');
   if(e.message==='API HTTP 409')throw Error('VPS nie podał powodu odmowy. Zaktualizuj serwer do 019 i ponów skan.');
   throw e;
 }
});
async function plan(s,mode='plan') {
  await flushDrafts();
  resetDraft('policy');
  const prev=await api('execution?id='+s.id);
  const profiles=await api('profiles');
  const f=k=>field('policy',k);
  f('profile').replaceChildren(...['auto',...profiles.filter(p=>p.layout===s.layout).map(p=>p.name)].map(n=>new Option(profileLabels[n]||n,n)));
  f('profile').value=s.profile||'auto';
  f('backup_hours').value=s.backup_hours||24;
  $('plan').dataset.mode=mode;
  $('planTitle').textContent={backup:'Wykonaj kopię teraz',update:'Aktualizuj teraz',plan:'Edytuj plan'}[mode];
  $('manual').hidden=mode==='plan';
  $('updateNow').hidden=$('updateHelp').hidden=mode!=='update';
  $('backupNow').hidden=mode!=='backup';
  $('plan').querySelector('.updateFields').hidden=s.layout!=='classic'||mode==='backup';
  f('update').disabled=s.layout!=='classic';
  f('update').checked=s.layout==='classic'&&s.update;
  f('backup').checked=s.backup;
  f('night').checked=!!prev.night;
  for(const key of ['recipient','health','marker']) f(key).value=prev[key]||'';
  if(!f('health').value&&/^https:\/\//.test(s.home||''))f('health').value=s.home;
  f('selection').value=prev.selection==='exclude'||!prev.approved?.length?'exclude':'include';
  f('approved').value=((f('selection').value==='exclude'?prev.excluded:prev.approved)||[]).join(', ');
  componentChoices(s);
  selected=s;
  $('site').textContent=(s.home||s.path)+' · '+s.layout;
  $('available').textContent=updateText(s);
  $('ageCreate').hidden=$('ageUse').hidden=true;
  $('ageState').textContent='Sprawdzam lokalny profil…';
  ageDefault='';
  tab('plan');
  window.scrollTo(0,0);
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
  if($('plan').dataset.mode!=='plan')return;
  const data=Object.fromEntries(new FormData($('policy')));
  for(const k of ['night','backup','update']) data[k]=!!data[k];
  data.approved=data.approved.split(',').map(s=>s.trim()).filter(Boolean);
  data.backup_hours=Number(data.backup_hours);
  data.site_id=selected.id;
  data.version=selected.version;
  for(const key of ['recipient','health','marker'])data[key]=data[key].trim();
  if(data.backup||data.update)validateSettings(data,data.update);
  if((data.backup||data.update)&&!confirm((data.update?scopeSummary(data)+'. ':'')+'Zadania mogą ruszyć od razu. Kopia zawiera wszystkie tabele bazy. Potwierdzasz zakres i klucz age?'))return;
  encodeScope(data);
  try{await api('automation',JSON.stringify(data));}
  catch(e){
    if(e.message==='API HTTP 409')throw Error('Witryna lub jej plan zmieniły się. Zapisz szkic i odśwież listę witryn przed ponownym otwarciem.');
    if(e.message==='API HTTP 400')throw Error('Nie udało się zapisać ustawień. Sprawdź adres, klucz kopii i listę elementów. Formularz możesz zachować jako szkic.');
    throw e;
  }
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
  if(ready)candidate='';
  $('upgrade').hidden=ready;
  $('upgrade').textContent=$('locked').hidden?'Zablokuj i zaktualizuj':'Zaktualizuj serwer';
}
async function versionRequest(install){
  const target=candidate;
  candidate='';
  $('upgrade').hidden=true;
  $('checkVersion').disabled=$('unlock').disabled=$('refresh').disabled=true;
  $('versions').textContent=install?'Budowanie, kopia bazy i kontrola API. Może to potrwać kilka minut…':'Sprawdzam GitHub i VPS…';
  try {
    const data=await api(install?'upgrade':'version',install?target:'');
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
  if(!candidate||!confirm(($('locked').hidden?'Zablokować bazę i wdrożyć':'Wdrożyć')+' na VPS wersję '+candidate+'? Serwer na krótko się zatrzyma. Po aktualizacji odblokuj bazę.'))return;
  $('upgrade').disabled=$('lock').disabled=$('checkVersion').disabled=$('refresh').disabled=true;
  try{
    if($('locked').hidden){
      await flushDrafts();
      $('versions').textContent='Sprawdzam zadania i blokuję bazę…';
      await api('lock-idle');
      await refresh();
      if($('locked').hidden)throw Error('Nie potwierdzono blokady bazy. Przerwano wdrożenie.');
    }
    await versionRequest(true);
  }catch(e){$('versions').textContent=e.message+' · Wybrana wersja '+candidate.slice(0,10);}
  finally{$('upgrade').disabled=$('lock').disabled=$('checkVersion').disabled=$('refresh').disabled=false;}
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
  if(kind==='config')Object.assign(values,{server:String(editingHost.id),version:String(editingHost.config_version),title:editingHost.login+'@'+editingHost.address+':'+editingHost.port,directories:JSON.stringify(directoryValues())});
  else if(kind==='host'){values.install=$('install').textContent;values.installed=$('installed').disabled?'yes':'';}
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
  for(const kind of ['host','policy','config']){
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
  if(kind==='config'){
    await loadHosts();
    const h=hostRows.find(h=>String(h.id)===v.server);
    if(!h||h.login+'@'+h.address+':'+h.port!==v.title)throw Error('Nie znaleziono konta SSH ze szkicu.');
    if(String(h.config_version)!==v.version&&!confirm('Serwer ma nowsze ustawienia. Aktualne katalogi na VPS\n'+h.roots.join('\n')+'\nPolecenie '+h.argv.join(' ')+'\nKlient '+h.client+'\nOdczyt metadanych '+(h.read_metadata?'tak':'nie')+'\nOtworzyć starszy szkic? Przed zapisem sprawdź wszystkie ustawienia.'))return;
    await configureHost(h,v);
  }else if(kind==='policy'){
    const s=knownSites.find(s=>String(s.id)===v.site);
    if(!s)throw Error('Brak witryny. Odśwież listę witryn. Szkic został zachowany.');
    if(String(s.version)!==v.version&&!confirm('Plan zmienił się na VPS. Otworzyć szkic do porównania? Sprawdź wszystkie pola przed zapisem.'))return;
    await plan(s);
  }else{
    resetDraft(kind);
    $('host').reset();
    $('suggestion').textContent='';
    setInstall(v.install||'',v.installed==='yes');
    $('manualKey').open=!!v.host_key;
    tab('add');
  }
  edits[kind].id=d.id;
  for(const el of $(kind).elements){
    if(!el.name||el.disabled)continue;
    if(el.type==='checkbox') el.checked=v[el.name]==='on';
    else if(el.name!=='recipient'||v.recipient)el.value=v[el.name]??'';
  }
  if(kind==='policy'){field('policy','selection').value=v.selection||'include';componentChoices(selected);}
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
        if(d.kind==='config')resetConfig();
      }
      await listDrafts();
    });
    buttons.append(edit,remove);
    return [d.kind==='config'?'Edycja serwera':d.kind==='host'?'Serwer':'Plan',v.title||v.client||v.address||'Bez nazwy',v.installed==='yes'?'Potwierdzono komendę SSH':'Niekompletny',date(d.at),buttons];
  }));
}
function blankHost(){
  $('host').reset();
  setInstall('');$('suggestion').textContent='';
  $('manualKey').open=false;
  keyBox.dispatchEvent(new Event('input'));
}
for(const kind of ['host','policy','config']){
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
const guides={
 code:['Kod sesji','Skopiuj jednorazowy kod z terminala uruchomionego klienta, widoczny obok adresu panelu. Nowe uruchomienie tworzy nowy kod.'],
 token:['Klucz API Wordfence','Wklej token z konta Wordfence Intelligence. Po zapisie pole się czyści. Dane pobierzesz ręcznie lub według osobnego harmonogramu. Zmiana klucza wyłącza harmonogram.'],
 client:['Klient','Wpisz nazwę klienta lub własną etykietę grupującą witryny, np. Pracownia.'],
 address:['Adres hostingu','Podaj nazwę serwera używaną do logowania przez SSH, np. ssh.example.org, bez https://, użytkownika, portu i katalogu.'],
 port:['Port SSH','Wpisz numer portu podany przez hosting. Standardowo jest to 22. Port może być inny niż przy łączeniu z VPS.'],
 login:['Login SSH','Nazwa konta na hostingu. Dla polecenia ssh anna@ssh.example.org wpisz anna. Konto musi mieć dostęp do plików witryny.'],
 host_key:['Zweryfikowany klucz hosta','Publiczny klucz identyfikujący serwer SSH. Możesz zostawić pole puste i wybrać Połącz i pokaż odcisk. Porównaj odcisk ze znanym przed akceptacją. Opcjonalnie wklej wpis Ed25519 lub wpis z MobaXterm.'],
 identity:['Tożsamość SSH','Klucz, którym VPS loguje się na hosting. Wybierz Generuj Ed25519 i wykonaj wyświetlone polecenie na koncie hostingu. Jeśli na VPS skonfigurowano klucz wspólny, wpisz default. Nie wklejaj prywatnego klucza.'],
 roots:['Katalogi do wyszukania WordPressa','Na hostingu przejdź do katalogu stron i wpisz pwd -P. Wklej wynik. Do 12 katalogów oddziel znakiem |, np. /home/anna/domains|/srv/www. Pomiń ~ i gwiazdki.'],
 argv:['PHP i WP-CLI','Polecenie uruchamiające narzędzie WordPress na hostingu. Zwykle wystarczy wp. Gdy potrzebujesz wskazać interpreter, użyj np. php83 /usr/local/bin/wp. Pomiń polecenia aktualizacji i opcje.'],
 read_metadata:['Zgoda na odczyt przez WP-CLI','Zaznacz, jeśli masz zgodę na uruchamianie kodu WordPressa i odczyt wersji, adresów oraz administratorów we wszystkich wskazanych katalogach. Bez zgody dostępne jest tylko wykrywanie plików.'],
 backup:['Regularne kopie','Zaznacz i zapisz plan, aby VPS cyklicznie pobierał zaszyfrowaną kopię. Pierwsze zadanie może ruszyć od razu.'],
 backup_hours:['Częstotliwość kopii','Wybierz odstęp 24 lub 48 godzin. Kopia przed zmianą kodu jest wykonywana niezależnie od tego odstępu.'],
 profile:['Zakres kopii','Każda kopia obejmuje wszystkie tabele bazy. Auto wybiera pełne pliki dla klasycznego WP lub przesłane media dla Bedrock. Węższy zakres wymaga osobnego źródła pozostałych plików przy odtwarzaniu.'],
 recipient:['Klucz publiczny age','Wybierz Wygeneruj domyślny klucz age albo wklej publiczny ciąg age1… Zachowaj kopię profilu z prywatnym kluczem poza komputerem. Dla własnego klucza zadbaj osobno o część prywatną.'],
 update:['Automatyczne aktualizacje','Zaznacz tylko dla klasycznego WordPressa. Po zapisie WP Fleet sprawdza poprawki bezpieczeństwa dla wybranych elementów. Wymaga klucza kopii i testu strony.'],
 health:['Adres strony do sprawdzenia','Końcowy adres HTTPS to adres widoczny po zakończeniu przekierowań. Skopiuj go z okna prywatnego, np. https://sklep.example/. Strona musi odpowiedzieć kodem 200 bez logowania i przekierowań.'],
 marker:['Tekst kontrolny strony','Dawniej „Oczekiwany fragment strony”. Podaj dosłowny, niezmienny tekst z kodu HTML, np. nazwę sklepu ze stopki. Wielkość liter ma znaczenie. Gdy go zabraknie przed aktualizacją, zmiany nie ruszą.'],
 selection:['Zakres aktualizacji','W trybie wyjątków pozostaw listę pustą, aby aktualizować wszystko. Zaznacz np. motyw, którego nie chcesz zmieniać. W drugim trybie zaznaczasz wyłącznie dozwolone elementy. Zapisujesz tylko aktywną listę.'],
 approved:['Lista elementów','Wpisz identyfikatory po przecinku, np. core, plugin:akismet, theme:twentytwentyfive, translations. W trybie wyjątków te elementy zostaną pominięte. Rdzeń obejmuje również schemat bazy. Tłumaczenia mogą być aktualizowane samodzielnie przy ręcznej lub nocnej aktualizacji.'],
 night:['Zwykłe wydania nocą','Zaznaczenie pozwala instalować także wydania bez potwierdzenia w indeksie Wordfence. Dotyczy wyłącznie dozwolonych elementów między północą a 05:00 czasu UTC.']
};
const glossary=[
 ['Od czego zacząć?', 'Dodaj serwer i zatwierdź jego odcisk. Po skanie otwórz Witryny → Szczegóły. Sprawdź aktualizacje, wygeneruj klucz kopii i wykonaj próbną kopię. Przed włączeniem planu sprawdź odtwarzanie.'],
 ['VPS, hosting i SSH','VPS to serwer z WP Fleet i magazynem kopii. Hosting przechowuje WordPressa. SSH szyfruje połączenia. Klucz operatora do VPS i klucz VPS do hostingu mają różne zastosowania. Odcisk identyfikuje serwer.'],
 ['WordPress, Bedrock, PHP i WP-CLI','Rdzeń to podstawowy kod WordPressa. Wtyczki dodają funkcje, motywy zmieniają wygląd. Bedrock to układ projektu zarządzany poza WP Fleet, dostępne są sprawdzanie i kopie. PHP WWW obsługuje stronę, PHP CLI działa w terminalu. WP-CLI służy do obsługi WordPressa przez SSH. Kreska oznacza brak danych lub wyłączoną opcję.'],
 ['Skan, Odśwież i Sprawdź aktualizacje','Skan co około godzinę odczytuje witryny i ich pamięć podręczną. Odśwież pobiera zapisany stan z VPS. Sprawdź aktualizacje zleca wybranej witrynie sprawdzenie źródeł WordPressa bez instalacji i bez Wordfence. Prywatne lub płatne dodatki mogą nie zgłaszać wydań.'],
 ['Wordfence, CVE i CVSS','Wordfence dostarcza indeks wydań z poprawkami. CVE identyfikuje podatność, CVSS ocenia jej dotkliwość. Automat porównuje dokładny identyfikator elementu i proponowaną wersję z indeksem, bez progu CVSS. Indeks jest przechowywany do udanego pobrania kolejnej wersji lub usunięcia. Stary indeks nie zna nowszych poprawek.'],
 ['Harmonogram i ręczna aktualizacja','Szkic przechowuje formularz lokalnie. Zapis planu zmienia harmonogram na VPS. Przy aktywnej sesji automat sprawdza poprawki co godzinę i wykonuje dodatkowy przegląd co 4 godziny. Ręczna aktualizacja obejmuje też zwykłe wydania o każdej porze. Rdzeń pozostaje w tej samej gałęzi wersji. Przed zmianami wymagane są test strony i pełna kopia. Po aktualizacji sprawdzane są wersje i strona. Brak automatycznego cofania zmian.'],
 ['Rozpakowanie kopii','W zakładce Kopie wybierz Jak rozpakować? Domyślna instrukcja dotyczy Ubuntu. Możesz też wyświetlić listę plików lub odszyfrować archiwum do pobrania przez SFTP na Windows. Suma SHA-256 pomaga wykryć uszkodzenia pobranego pliku.'],
 ['Kopie i profil operatora','Archiwum tar.gz.age zawiera pliki i bazę witryny. Plik .wpfleet w operator-backups to zaszyfrowana kopia dostępu operatora i wygenerowanego klucza age. Zachowaj ją poza komputerem. Zablokowanie bazy lub restart VPS wstrzymuje zadania do ponownego odblokowania.'],
 ['Kolejka i Historia','Kolejka pokazuje zadania. Historia obejmuje też skany i etapy wykonania. queued oznacza oczekiwanie, running pracę w toku, ok powodzenie, blocked blokadę warunków, cancelled anulowanie, failed błąd. Przy unknown sprawdź ręcznie stan hosta przed wznowieniem. Zadanie ręczne czeka maksymalnie 15 minut.'],
 ['Wyniki zadań','verified oznacza weryfikację zapisanego archiwum. no_approved_changes oznacza brak zmian w wybranym zakresie. inventory_refreshed oznacza odświeżenie wersji, inventory_failed błąd sprawdzenia. Przy precheck_failed sprawdź adres HTTPS i tekst kontrolny. Przy backup_failed sprawdź klucz, miejsce i uprawnienia.']
];
function addTip(input,title,text){
  const label=input.closest('label');
  const wrap=document.createElement('div'),button=document.createElement('button'),tip=document.createElement('span');
  wrap.className='fieldWrap';
  label.before(wrap);
  wrap.append(label,button,tip);
  button.type='button';
  button.className='question';
  button.textContent='?';
  button.setAttribute('aria-label','Pomoc · '+title);
  tip.className='tip';
  tip.setAttribute('role','tooltip');
  tip.id='tip-'+(input.name||input.dataset.component||input.id);
  tip.textContent=text;
  for(const el of [input,button])el.setAttribute('aria-describedby',((el.getAttribute('aria-describedby')||'')+' '+tip.id).trim());
  const close=()=>{wrap.classList.remove('show');button.setAttribute('aria-expanded','false');};
  button.addEventListener('click',()=>{if(wrap.classList.contains('show'))close();else{wrap.classList.add('show');button.setAttribute('aria-expanded','true');}});
  button.addEventListener('blur',close);
  button.addEventListener('keydown',e=>{if(e.key==='Escape'){close();input.focus();}});
}
const historyGuides={
 autoFeed:['Harmonogram Wordfence','Zaznacz i zapisz, aby VPS odświeżał indeks także po zamknięciu panelu. Odznacz i zapisz, aby wrócić do ręcznego pobierania. Bieżące pobranie może się dokończyć.'],
 feedMinutes:['Odstęp w minutach','Podaj liczbę całkowitą. 60 oznacza godzinę, 1440 dobę. Po błędzie 429 przerwa trwa przynajmniej godzinę i rośnie po kolejnych odmowach. Ręczne pobranie przesuwa kolejny termin.'],
 editClient:['Klient serwera','Etykieta grupująca witryny. Zmieniasz przypisanie wyłącznie tego konta SSH.'],
 editArgv:['Polecenie WP-CLI','Wpisz wp lub pełną ścieżkę, np. /usr/bin/php /usr/local/bin/wp. Bez dodatkowych parametrów.'],
 editMetadata:['Zgoda na WP-CLI','Po włączeniu zezwalasz na odczyt danych z WordPressów we wszystkich katalogach. Bez zgody skan wykrywa pliki, a zadania witryn są wstrzymane.'],
 extraRoot:['Dodatkowy katalog','Wklej jedną bezwzględną ścieżkę z pwd -P. Skan obejmie wszystkie zapisane katalogi serwera, maksymalnie 12.'],
 selectAll:['Zaznacz wszystkie','Zaznacza lub odznacza wszystkie widoczne komponenty, także tłumaczenia. Dodatkowe identyfikatory wpisane ręcznie pozostają bez zmian.'],
 histFrom:['Od dnia','Pokaż zdarzenia od północy wybranego dnia według lokalnego czasu. Puste pole znosi dolną granicę.'],
 histUntil:['Do dnia','Uwzględnij cały wybrany dzień. Puste pole znosi górną granicę.'],
 histHost:['Serwer','Wybierz konto SSH, aby ograniczyć listę witryn i zdarzeń do tego konta.'],
 histSite:['Witryna','Wybierz witrynę. Zdarzenia dotyczące całego serwera są widoczne po wybraniu wszystkich witryn.'],
 histKind:['Rodzaj zdarzenia','Wybierz np. aktualizację, aby zobaczyć wszystkie etapy jej zadań.'],
 histStep:['Etap','Wybierz np. Koniec, aby zobaczyć wyniki zakończonych zadań. Połącz z rodzajem i kliknij Zastosuj filtry.']
};
for(const input of document.querySelectorAll('input,select,textarea'))addTip(input,...(guides[input.name]||historyGuides[input.name||input.id]));
for(const [heading,items] of [['Jak działa WP Fleet',glossary],['Logowanie i Wordfence',Object.values(guides).slice(0,2)],['Dodawanie serwera',Object.values(guides).slice(2,11)],['Kopie i aktualizacje',Object.values(guides).slice(11)],['Harmonogram, serwery, plany i historia',Object.values(historyGuides)]]){
 const h=document.createElement('h2');
 h.textContent=heading;
 $('guide').append(h);
 for(const [title,text] of items){
   const item=document.createElement('details'),summary=document.createElement('summary'),p=document.createElement('p');
   summary.textContent=title;p.textContent=text;
   item.append(summary,p);$('guide').append(item);
 }
}
let archives=[],storagePath='',archiveSite=0;
function resetArchives(){
  archives=[];storagePath='';archiveSite=0;
  $('restoreGuide').hidden=true;
  $('restoreName').textContent=$('archiveScope').textContent=$('restorePath').textContent='';
  $('archiveOlder').hidden=true;
}
async function archivePage(before=0){
  const site=archiveSite;
  const data=await api('backups?before='+before+'&site='+site);
  if($('workspace').hidden||site!==archiveSite)return;
  storagePath=data.folder;
  archives=before?archives.concat(data.rows):data.rows;
  $('archiveOlder').hidden=data.rows.length<100;
  const current=knownSites.find(s=>s.id===site);
  $('archiveScope').textContent=site?'Kopie witryny '+(current?.home||current?.path||site):'Wszystkie witryny';
  $('archiveBack').hidden=!site;
  table('archives',['Data lokalna','Witryna','Zakres','Rozmiar','Archiwum',''],archives.map(b=>{
    const button=document.createElement('button');
    button.textContent='Jak rozpakować?';
    on(button,()=>restoreGuide(b));
    const name=profileLabels[b.profile]||b.profile;
    return [date(b.created),b.home||b.path,b.action==='update'?'Przed aktualizacją · pełna':b.profile==='auto'?(b.scope==='full'?'Pełna':'Media i baza'):name,
      (b.bytes/1048576).toLocaleString('pl-PL',{maximumFractionDigits:2})+' MiB',b.object,button];
  }));
}
async function browseArchives(site=0){
  resetArchives();archiveSite=site;
  tab('archives');
  $('archives').querySelector('div').textContent='Pobieranie listy…';
  try{await archivePage();}catch(e){$('archives').querySelector('div').textContent='Nie udało się pobrać listy.';throw e;}
}
on($('archiveBack'),()=>details(knownSites.find(s=>s.id===archiveSite)));
on($('detailArchives'),()=>browseArchives(detailSite.id));
on($('archiveOlder'),async()=>{
  $('archiveOlder').disabled=true;
  try{await archivePage(archives.at(-1).id);}finally{$('archiveOlder').disabled=false;}
});
on($('closeGuide'),()=>{$('restoreGuide').hidden=true;$('archiveScope').scrollIntoView();});
function restoreGuide(b){
  const file=b.object;
  if(!/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,220}\.tar\.gz\.age$/.test(file)||!/^[a-f0-9]{64}$/.test(b.sha256))
    throw Error('Nie można bezpiecznie przygotować poleceń dla tego archiwum.');
  const folder=/^\/[a-zA-Z0-9_/. +@-]+$/.test(storagePath)?storagePath:'';
  const plain=file.slice(0,-4);
  $('restoreName').textContent=file;
  $('restorePath').textContent=folder?'Katalog na VPS · '+folder:'Przed wykonaniem poleceń otwórz katalog z tym archiwum na VPS.';
  const start=['(','set -euo pipefail','umask 077',...(folder?["cd -- '"+folder+"'"]:[]),
    "archive='"+file+"'",
    'key="$HOME/fleet-restore.key.age"',
    "printf '%s  %s\\n' '"+b.sha256+"' \"$archive\" | sha256sum -c -"];
  const dest='out=$(mktemp -d "$PWD/odczyt.XXXXXXXX")';
  const decrypt='age -d -i "$key" "$archive"';
  const script=lines=>[...start,...lines,')'].join('\n');
  $('linuxExtract').textContent=script([dest,decrypt+' | tar --extract --gzip --file=- --no-same-owner --no-same-permissions --directory="$out"',
    'printf "Rozpakowano do %s\\n" "$out"','ls -la -- "$out"']);
  $('linuxList').textContent=script([decrypt+' | tar -tzf -']);
  $('linuxDecrypt').textContent=script([dest,'target="$out/'+plain+'"',decrypt+' > "$target.partial"',
    'gzip -t -- "$target.partial"','mv -- "$target.partial" "$target"','printf "Pobierz przez SFTP %s\\n" "$target"']);
  $('winExtract').textContent=["$file = '"+plain+"'","$out = New-Item -ItemType Directory -Name ('odczyt-' + [guid]::NewGuid()) -ErrorAction Stop",'tar.exe -xzf $file -C $out.FullName'].join('\n');
  $('winDecrypt').textContent=["$sealed = '"+file+"'","if ((Get-FileHash -LiteralPath $sealed -Algorithm SHA256).Hash -ne '"+b.sha256+"') { throw 'Błędna suma SHA-256' }",
    "if (Test-Path -LiteralPath '"+plain+"') { throw 'Plik docelowy już istnieje' }",
    "age -d -i .\\fleet-restore.key -o '"+plain+"' $sealed"].join('\n');
  for(const d of $('restoreGuide').querySelectorAll('details'))d.open=false;
  $('restoreGuide').hidden=false;
  $('restoreGuide').scrollIntoView();
}
for(const button of document.querySelectorAll('[data-copy]')){
  on(button,async()=>{
    await navigator.clipboard.writeText($(button.dataset.copy).textContent);
    button.textContent='Skopiowano';
    setTimeout(()=>button.textContent='Kopiuj polecenia',1800);
  });
}
