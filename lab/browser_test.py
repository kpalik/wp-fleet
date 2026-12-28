"""Run in the disposable browser image on an isolated network."""
import base64
import http.client
import json
from pathlib import Path
import subprocess
import sys
import threading
import time

sys.path.insert(0,"/src/deploy")
from client import HTTPServer,handler,HOST
from demo import demo

locked=True
def mock(method,path,*args):
    global locked
    if path=="session" and locked:return {"locked":True}
    if path=="challenge":return {"challenge":"example"}
    if path in ("lock","unlock"):
        locked=path=="lock"
        return {}
    return demo(method,path,*args)

def request(method,path,data=None):
    c=http.client.HTTPConnection("127.0.0.1",9515,timeout=20)
    c.request(method,path,json.dumps(data) if data is not None else None,{"Content-Type":"application/json"})
    response=c.getresponse()
    result=json.loads(response.read())["value"]
    assert response.status==200,result
    return result

server=HTTPServer(("127.0.0.1",18765),handler(mock,lambda:b"test","sample"))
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
        click("#signin button")
        click("#unlock")
        assert "pracownia.example" in js("return document.body.innerText")
        Path("/src/preview/browser.png").write_bytes(base64.b64decode(request("GET",path+"/screenshot")))
        click("#sites tr:nth-child(3) button:last-child")
        assert js("return document.querySelector('[name=update]').disabled")
        click("[data-tab=queue]")
        click("[data-tab=wordfence]")
        click("#lock")
        assert js("return document.querySelector('#workspace').hidden")
        request("DELETE",path)
        print("PASS Chromium: origin, code, unlock, sites, Bedrock, queue, Wordfence, lock")
    finally:
        proc.terminate()
