"""Use a synthetic release channel and a temporary volume without network access."""
from pathlib import Path
import json
import sys
import tempfile

sys.path.insert(0,str(Path(__file__).resolve().parents[1]/"deploy"))
import launcher as app

with tempfile.TemporaryDirectory() as temp:
    app.CACHE=Path(temp)
    current=app.validate(app.BUNDLE)
    def unexpected(_):
        raise AssertionError("unexpected prompt")
    def local(name):
        return (app.BUNDLE/name).read_bytes()
    app.check(local,unexpected)
    files={p:local(p) for p in app.FILES}
    files["client.py"]+=b"\n# test release\n"
    doc=dict(version=current+1,runtime=app.RUNTIME,files={n:app.digest(v) for n,v in files.items()})
    def fetch(name):
        return json.dumps(doc).encode() if name==app.MANIFEST else files[name]
    def yes(_):
        return "tak"
    app.check(fetch,lambda _:"")
    assert app.installed()==(current,app.BUNDLE)
    doc["files"]["../bad"]="0"*64
    app.check(fetch,unexpected)
    del doc["files"]["../bad"]
    doc["runtime"]+=1
    app.check(fetch,unexpected)
    doc["runtime"]-=1
    files["client.py"]+=b"x"
    app.check(fetch,yes)
    assert not list(app.CACHE.iterdir())
    files["client.py"]=files["client.py"][:-1]
    app.check(fetch,yes)
    version,path=app.installed()
    assert version==current+1 and path.parent==app.CACHE
    app.check(local,unexpected)
    def offline(_):
        raise OSError()
    app.check(offline,unexpected)
    assert app.installed()[0]==version
    (path/"client.py").write_bytes(b"corrupt")
    assert app.installed()[0]==current
    app.check(fetch,yes)
    assert app.installed()[0]==version
    print("PASS manifest, decline, integrity, activation, offline, rollback protection and recovery")
