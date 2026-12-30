"""Offline panel preview with synthetic data. Never calls a real service."""
from datetime import datetime,timezone

def demo(method,path,*args):
    if method!="GET":
        raise RuntimeError("Podgląd demonstracyjny nie zapisuje zmian.")
    now=int(datetime(2026,12,28,12,0,tzinfo=timezone.utc).timestamp())
    if path=="session":return {"locked":False,"expires":"2027-01-04T12:00:00Z"}
    if path=="wordfence":return {"result":"demo","checked":now,"count":3}
    if path=="hosts":return [dict(id=i,config_version=1,client="Demo",argv=["wp"],read_metadata=True,address=f"host{i}.example",login="demo",port=22,state="verified",result="ok",checked_at=now-i*60,next_check=now+3600,roots=["/srv/sites"]) for i in [1,2,3]]
    if path=="sites":
        return [dict(id=i,host_id=1+i%3,home=f"https://{name}.example",host=f"host{1+i%3}.example",layout="bedrock" if i==2 else "classic",path="/srv/sites/"+name,wp_version="7.2",backup=True,backup_hours=24 if i%2 else 48,profile="auto",update=i in (1,3),version=1,runtime={"php_cli":"8.3.38","php_web":{"version":"8.3.38" if i!=4 else "8.4"}},last_seen=now-300*i) for i,name in enumerate(["pracownia","galeria","magazyn","sklep","blog"],1)]
    if path=="queue":return [dict(id=4-i,path="/srv/sites/"+s,action=a,status=t,due=now-i*300,code=c,object=None) for i,(s,a,t,c) in enumerate([("pracownia","update","running","health"),("galeria","backup","ok","verified"),("magazyn","update","ok","updated_1")])]
    if path.startswith("details?"):return dict(home="https://demo.example",title="Demo",siteurl="https://demo.example",admin_email="admin@example.invalid",admins=[],runtime={})
    if path.startswith("execution?"):return {}
    if path=="profiles":return []
    if path.startswith("hosting?"):return {"port":22,"argv":["wp"]}
    raise ValueError("Demo")

if __name__=="__main__":
    from panel import show
    show(demo,None,None)
