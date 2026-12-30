"""Run in the disposable browser image on an isolated network."""
import base64
import os,hashlib,shutil,tempfile,tarfile
import json
import http.client
import json
from pathlib import Path
import subprocess
import sys
import threading
import time

sys.path.insert(0,"/src/deploy")
import client
from client import HTTPServer,handler,HOST
from demo import demo

manual=[]
feed=dict(manual_only=True,running=False,interval_minutes=0,next_check=0,retry_at=0)
edited=[]
sync=[]
local={}
def age(action):
    if action=="age-create":
        local.update(recipient="age1"+"x"*58,snapshot="demo.wpfleet")
    return local
store="/storage/wp-fleet"
file_name="backup-pracownia.example-2026-12-29_01-08Z-z42.tar.gz.age"
checksum="a"*64
queries=[]
flags={"severity":"critical","busy":True,"checks":0}
scans=[]
locked=True
def mock(method,path,*args):
    global locked
    if path.startswith("keys?"):return dict(ref="demo-ref",install="echo demo")
    if path=="scan":
        scans.append(json.loads(args[0]))
        return dict(id=1)
    if path=="hosts" and method=="PUT":
        edited.append(json.loads(args[0]))
        return dict(id=1,config_version=2)
    if path=="hosts":
        rows=demo(method,path,*args)
        rows[0].update(state="pending" if not scans else "verified",result="pending" if not scans else "partial",issues=[dict(path="/srv/sites",reason="cd")] if scans else [],client="Demo",argv=["wp"],identity="demo-ref",read_metadata=True)
        if len(scans)>1:rows[0]["roots"].append(scans[-1]["root"])
        if edited:rows[0].update(edited[-1],issues=[],result="ok")
        return rows
    if path.startswith("backups?"):
        return dict(folder=store,rows=[dict(id=i,job=i,home="https://pracownia.example",created=123456,bytes=1000000,object=name,profile="full",sha256=checksum) for i,name in enumerate([file_name,"b"*32+".tar.gz.age"],1)])
    if path=="wordfence":
        if method=="PUT":feed.update(result="pending")
        return feed
    if path=="wordfence/schedule":
        mins=json.loads(args[0])["minutes"]
        feed.update(interval_minutes=mins,manual_only=not mins,next_check=int(time.time())+mins*60)
        return {}
    if path=="wordfence/sync":
        sync.append(1)
        feed.update(result="http_429")
        return {}
    if path=="sites":
        rows=demo(method,path,*args)
        for i,row in enumerate(rows):
            now=int(time.time())
            row.update(last_seen=now,state="active",host_state="verified")
            row["runtime"].update(components=[dict(type="plugin",slug="fixture",version="1.0",available="1.1" if i%2==0 and flags["severity"]!="clean" else None,cvss=9.4 if i==0 and flags["severity"]=="critical" else None),dict(type="theme",slug="portfolio",version="2.1",available=None),dict(type="core",slug="wordpress",version="7.2",available=None)],checked=dict(core=now,plugins=now,themes=now))
        return rows
    if path=="lock-idle":
        if flags["busy"]:raise RuntimeError("API HTTP 409")
        locked=True
        return {}
    if path=="queue" and not flags["busy"] and not manual:return []
    if path=="queue" and manual and manual[-1]["action"]=="inventory":
        return [dict(id=25,status="ok",action="inventory",path="/demo")]
    if path=="session" and locked:return {"locked":True}
    if path=="challenge":return {"challenge":"example"}
    if path in ("lock","unlock"):
        locked=path=="lock"
        return {}
    if path.startswith("history-page?"):
        queries.append(path)
        first="before=0&" in path
        return dict(more=first,rows=[dict(id=i,job=i,log="GET HTTPS · HTTP 301 <test>" if i==60 else None,at=1798502400-i*600,actor="scheduler",step="discover",host="scan.example",result="ok",code="HOST_1_ok") for i in (range(60,30,-1) if first else [30])])
    if path=="manual" and method=="POST":
        manual.append(json.loads(args[0]))
        return {"id":25}
    return demo(method,path,*args)

def request(method,path,data=None):
    c=http.client.HTTPConnection("127.0.0.1",9515,timeout=20)
    c.request(method,path,json.dumps(data) if data is not None else None,{"Content-Type":"application/json"})
    response=c.getresponse()
    result=json.loads(response.read())["value"]
    assert response.status==200,result
    return result

def update(action,body):
    if action=="version":flags["checks"]+=1
    else:assert locked and body==b"b"*40
    return {"current":"a"*40,"latest":"b"*40,"image":"unknown" if action=="version" else "b"*40}
saved={}
def drafts(action,body):
    if action=='drafts':return list(saved.values())
    item=json.loads(body)
    if action=='save-draft':saved[item['id']]=item
    else:saved.pop(item['id'],None)
    return {}
server=HTTPServer(("127.0.0.1",18765),handler(mock,lambda:b"test","sample",update,drafts,age))
threading.Thread(target=server.serve_forever,daemon=True).start()
for origin,code in [("https://example.invalid","sample"),("http://"+HOST,"wrong")]:
    c=http.client.HTTPConnection(HOST)
    c.request("POST","/session",b"",{"Origin":origin,"Authorization":"Bearer "+code})
    assert c.getresponse().status==403
with subprocess.Popen(["chromedriver","--port=9515"],stdout=subprocess.DEVNULL) as proc:
    try:
        time.sleep(2)
        options={"args":["--headless","--disable-dev-shm-usage","--no-sandbox","--window-size=1440,900"]}
        sid=request("POST","/session",{"capabilities":{"alwaysMatch":{"goog:chromeOptions":options}}})["sessionId"]
        path="/session/"+sid
        request("POST",path+"/url",{"url":"http://"+HOST})
        def js(script):
            return request("POST",path+"/execute/sync",{"script":script,"args":[]})
        def click(selector):
            js(f'document.querySelector("{selector}").click()')
            time.sleep(.4)
            assert js("return document.getElementById('error').hidden"),js("return document.body.innerText")
        js("document.querySelector('input').value='sample'")
        click("#signin button:not(.question)")
        click("#maintenance summary")
        click("#checkVersion")
        assert js("return !document.querySelector('#upgrade').hidden")
        js("window.confirm=()=>true")
        click("#upgrade")
        assert js("return document.querySelector('#versions').textContent.includes('Wersja aktualna')")
        click("#maintenance summary")
        click("#unlock")
        click("#maintenance summary")
        click("#checkVersion")
        assert "Zablokuj i zaktualizuj" in js("return $('upgrade').textContent")
        click("#upgrade")
        assert not locked and "Trwa zadanie" in js("return $('versions').textContent")
        flags["busy"]=False
        click("#upgrade")
        assert locked and flags["checks"]==2 and "Wersja aktualna" in js("return $('versions').textContent")
        click("#maintenance summary")
        click("#unlock")
        print("PASS one check then lock and apply, retry after busy")
        expected=json.loads(Path("/src/deploy/client-release.json").read_bytes())["version"]
        assert js("return $('clientVersion').innerText")==f"Klient {expected:03}"
        print("PASS running client version badge")
        assert "pracownia.example" in js("return document.body.innerText")
        Path("/src/preview/browser.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#sites tr:nth-child(2) td:nth-child(7) button")
        assert js("return document.querySelectorAll('#components tr').length===4 && $('components').innerText.includes('CVSS 9.4')")
        assert js("return $('updateDot').className==='critical' && document.querySelectorAll('#sites tr.pending').length===2 && document.querySelectorAll('#sites tr.clean').length===2")
        click("#checkSite")
        time.sleep(2)
        assert manual[-1]["action"]=="inventory" and "Sprawdzono aktualizacje" in js("return document.body.innerText")
        js("$('backSites').scrollIntoView()")
        Path("/src/preview/details.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#detailArchives")
        click("#archives tr:nth-child(2) button")
        assert "/storage/wp-fleet" in js("return $('linuxExtract').textContent")
        Path("/src/preview/archives.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#archives tr:nth-child(3) button")
        assert "b"*32 in js("return $('linuxList').textContent")
        click("#archiveBack")
        click("#backSites")
        if shutil.which("age-keygen"):
            with tempfile.TemporaryDirectory() as folder:
                root=Path(folder)
                store=folder
                identity=root/"fleet-restore.key.age"
                subprocess.run(["age-keygen","-o",identity],check=True,capture_output=True)
                recipient=subprocess.check_output(["age-keygen","-y",identity]).strip()
                (root/"dump.sql").write_bytes(b"fixture")
                with tarfile.open(root/"source.tar.gz","w:gz") as archive:
                    archive.add(root/"dump.sql",arcname="database/dump.sql")
                subprocess.run(["age","-r",recipient,"-o",root/file_name,root/"source.tar.gz"],check=True)
                checksum=hashlib.sha256((root/file_name).read_bytes()).hexdigest()
                click("[data-tab=archives]")
                click("#archives tr:nth-child(2) button")
                def linux(block):
                    return subprocess.run(["sh","-c",js(f"return $('{block}').textContent")],env=dict(os.environ,HOME=folder),capture_output=True,check=True)
                assert b"database/dump.sql" in linux("linuxList").stdout
                linux("linuxExtract")
                assert next(root.glob("odczyt.*/database/dump.sql")).read_bytes()==b"fixture"
                linux("linuxDecrypt")
                assert next(root.glob("odczyt.*/*.tar.gz")).read_bytes()==(root/"source.tar.gz").read_bytes()
                (root/file_name).write_bytes(b"damaged")
                try:linux("linuxExtract")
                except subprocess.CalledProcessError:pass
                else:raise AssertionError("digest verification")
                print("PASS Linux list, extract, decrypt and checksum rejection")
        click("[data-tab=help]")
        assert "Harmonogram" in js("return document.body.innerText")
        click("[data-tab=wordfence]")
        js("field('token','token').value='fixture-only'")
        click("#saveToken")
        assert not sync and "Klucz zapisany" in js("return document.body.innerText")
        click("[name=autoFeed]")
        js("minutesInput.value=60")
        click("#saveFeedSchedule")
        assert feed["interval_minutes"]==60 and not sync
        assert "co 60 min" in js("return $('feedMode').textContent")
        js("$('wordfence').scrollIntoView()")
        Path("/src/preview/wordfence.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#syncFeed")
        assert len(sync)==1 and "429" in js("return document.body.innerText")
        click("[name=autoFeed]")
        click("#saveFeedSchedule")
        assert feed["manual_only"] and not feed["interval_minutes"]
        feed.update(result="ok",checked=123456,count=50,index_at=123456,index_count=50)
        click("#refresh")
        assert len(sync)==1 and "Połączenie udane" in js("return document.body.innerText")
        print("PASS available updates and manual feed with explicit confirmation, 429 and success")
        click("[data-tab=history]")
        click("#history details summary")
        assert "HTTP 301 <test>" in js("return document.querySelector('#history pre').textContent")
        assert "scan.example" in js("return document.body.innerText")
        click("#older")
        assert js("return document.querySelectorAll('#history tr').length")==2 and "before=31&" in queries[-1]
        click("#newer")
        assert js("return document.querySelectorAll('#history tr').length")==31
        js("filterEl('From').value='2026-12-01';filterEl('Until').value='2026-12-29';filterEl('Host').value='2';siteOptions();filterEl('Site').value='1';filterEl('Kind').value='update';filterEl('Step').value='finish'")
        click("#filters button[type=submit]")
        assert "&host=2&site=1&kind=update&step=finish" in queries[-1] and "from=0" not in queries[-1],queries[-1]
        click("#clearFilters")
        assert "from=0&until=0&host=0&site=0&kind=&step=" in queries[-1]
        js("$('history').scrollIntoView()")
        Path("/src/preview/history.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        for action in ["backup","update"]:
            click("[data-tab=sites]")
            click("#sites tr:nth-child(2) td:last-child button:first-child")
            click("#detail"+action.capitalize())
            assert js("return [...document.querySelectorAll('input,select')].every(i=>i.closest('.fieldWrap')?.querySelector('.question'))")
            if action=="update":
                assert js("return field('policy','health').value")=="https://pracownia.example"
                click("#choices .fieldWrap:nth-child(2) input")
                assert js("return field('policy','selection').value")=="exclude"
                for mode,expected in [('include',''),('exclude','plugin:fixture')]:
                    js("const f=field('policy','selection');f.value='"+mode+"';f.dispatchEvent(new Event('input',{bubbles:true}))")
                    assert js("return field('policy','approved').value")==expected
                assert js("return $('selectAll').indeterminate")
                click("#selectAll")
                assert js("return document.querySelectorAll('#choices input:checked').length")==4
                click("#selectAll")
                assert js("return field('policy','approved').value")==""
                click("#choices .fieldWrap:nth-child(2) input")
                click("#choices .question")
                assert js("return document.querySelector('#choices .tip').offsetHeight>0")
                js("field('policy','selection').closest('.fieldWrap').scrollIntoView()")
                Path("/src/preview/plan.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
            if action=="backup":
                click("#ageCreate")
            assert "demo.wpfleet" in js("return document.body.innerText")
            assert js("return field('policy','recipient').value")==local["recipient"]
            js("field('policy','health').value='https://demo.example';field('policy','marker').value='test';field('policy','approved').value='core'")
            click("#"+action+"Now")
            if action=="update":assert manual[-1]["excluded"]==["core"] and manual[-1]["approved"]==[]
            assert manual[-1]["action"]==action and "#25" in js("return document.body.innerText")
        flags["severity"]="pending"
        time.sleep(4.5)
        assert js("return $('updateDot').className==='pending' && !$('updateDot').hidden")
        flags["severity"]="clean"
        time.sleep(4.5)
        assert js("return $('updateDot').hidden && document.querySelectorAll('#sites tr.clean').length===5")
        print("PASS component table, refresh after updates, severity, pagination, filters, backup and update")
        click("[data-tab=sites]")
        click("#sites tr:nth-child(3) td:last-child button:last-child")
        assert js("return document.querySelector('[name=update]').disabled && document.querySelector('#updateNow').hidden")
        js("field('policy','marker').value='partial plan'")
        click("#savePolicy")
        click("[data-tab=queue]")
        click("[data-tab=wordfence]")
        click("[data-tab=add]")
        js("field('host','client').value='incomplete';field('host','client').dispatchEvent(new Event('input',{bubbles:true}))")
        time.sleep(1)
        assert len(saved)==3
        click("#gen")
        js("Object.defineProperty(navigator,'clipboard',{value:{writeText:async text=>window.copied=text}})")
        click("#copyInstall")
        assert js("return window.copied")=="echo demo"
        click("#installed")
        click("#newHost")
        click("#draftNav")
        click("#draftList tr:nth-child(4) button")
        assert js("return field('host','client').value")=="incomplete"
        assert js("return field('host','identity').value==='demo-ref'&&$('installed').disabled&&$('install').textContent==='echo demo'")
        click("#draftNav")
        click("#draftList tr:nth-child(3) button")
        assert js("return field('policy','marker').value")=="partial plan"
        print("PASS draft autosave, incomplete hosting, policy restoration")
        click("[data-tab=add]")
        js("field('host','address').value='demo.example'")
        # Public Ed25519 generator encoded per RFC 8032.
        sample="ssh-ed25519@22:demo.example=0x216936d3cd6e53fec0a4e231fdd6dc5c692cc7609525a7b2c9562d608f25d51a,0x"+"66"*31+"58"
        wire=bytes.fromhex("0000000b")+b"ssh-ed25519"+bytes.fromhex("0000002058"+"66"*31)
        normalized="ssh-ed25519 "+base64.b64encode(wire).decode()
        client.read_host_key=lambda host,port: {"key":normalized}
        click("#firstContact")
        assert js("return document.getElementById('acceptHost').open")
        Path("/src/preview/host-key.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#rejectHost")
        assert js("return trusted===null")
        click("#firstContact")
        click("#approveHost")
        assert js("return trusted.key")==normalized
        js("field('host','port').value=2222;field('host','port').dispatchEvent(new Event('input'))")
        assert js("return trusted===null")
        js("field('host','port').value=22")
        click("#manualKey summary")
        print("PASS first connection, reject, accept, invalidate on port change")
        for value in (sample,normalized+" test", "demo.example "+normalized):
            assert js("return publicKey("+json.dumps(value)+").normalized")==normalized
        assert js("try {publicKey('other.example "+normalized+"');return false} catch {return true}")
        js("keyBox.value="+json.dumps(sample)+";keyBox.dispatchEvent(new Event('input'))")
        time.sleep(.2)
        assert js("return document.getElementById('fingerprint').textContent.includes('SHA256:')")
        js("keyBox.value='sha256-ssh-ed25519@22:demo.example='+'00:'.repeat(31)+'00';keyBox.dispatchEvent(new Event('input'))")
        assert js("return !document.getElementById('verifyHost').hidden")
        print("PASS UI version check, upgrade, host key paste and fingerprint")
        click("[data-tab=hosts]")
        click("#hosts tr:nth-child(2) button")
        click("#scanNow")
        assert scans==[dict(id=1,root="")]
        assert "Nie można wejść" in js("return $('hostIssues').textContent")
        js("field('rootForm','extraRoot').value='/custom/wp/';$('server').scrollIntoView()")
        click("#addRoot")
        assert scans[-1]==dict(id=1,root="/custom/wp")
        assert "/custom/wp" in js("return $('hostConfig').textContent")
        Path("/src/preview/server.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#editHost")
        assert js("return directoryValues()")==["/srv/sites","/custom/wp"]
        js("$('editServer').scrollIntoView()")
        Path("/src/preview/edit-server.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#directoryRows .removeDirectory")
        click("#moreDirectory")
        click("#saveConfig")
        click("#draftNav")
        js("Array.from($('draftList').querySelectorAll('tr')).find(el=>el.textContent.includes('Edycja serwera')).querySelector('button').click()")
        time.sleep(.8)
        assert js("return directoryValues()")==["/custom/wp",""]
        js("document.querySelector('#directoryRows>div:last-child input').value='/fixed';field('config','editClient').value='Edited'")
        click("#submitConfig")
        assert len(edited)==1 and edited[0]["roots"]==["/custom/wp","/fixed"] and edited[0]["client"]=="Edited"
        assert not any(d["kind"]=="config" for d in saved.values())
        assert "/srv/sites" not in js("return $('hostConfig').textContent")
        print("PASS server edit, draft restore, path removal, Wordfence schedule on/off")
        print("PASS SSH command, resume, select all, pending scan, diagnostic and extra path")
        click("#lock")
        assert js("return document.querySelector('#workspace').hidden")
        click("#unlock")
        click("#sites tr:nth-child(2) td:last-child button:first-child")
        assert "Sprawdź aktualizacje" in js("return document.body.innerText")
        request("DELETE",path)
        print("PASS Chromium: origin, code, unlock, sites, Bedrock, queue, Wordfence, lock")
    finally:
        proc.terminate()
